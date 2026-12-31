package reconciliation

// The AbacatePay connector.
//
// It exists because a client should not have to describe someone else's API in
// order to use this module. A generic http source asks for a URL, a records path,
// a field map, an amount format and a sign convention; getting any of those
// wrong produces a reconciliation that is quietly wrong. A provider connector
// knows all of it, so the client supplies one thing: a token.
//
// Everything below is taken from AbacatePay's published documentation for
// GET /v2/bank-statement/list. Three properties of that API are the reason a
// field map cannot express it, and each one is a way to lose money:
//
//   - The amount is an integer in centavos, not a decimal string. Feeding "10000"
//     through the generic parser at precision 100 yields 1,000,000 minor units:
//     a factor-of-a-hundred error in the one number that decides whether the
//     books agree.
//   - The sign is not in the amount. It is in balanceEffect, whose values are
//     "credit" and "debit". A connector that ignores it books every fee as a
//     deposit.
//   - A transaction carries a list of movements: the payment and the platform
//     fee arrive as separate lines that move the balance in opposite directions.
//     Collapsing them into a net amount destroys the ability to match the gross
//     and the fee against separate ledger entries, which is exactly what a
//     ledger normally books.
//
// The statement window is sent as YYYY-MM-DD and interpreted by AbacatePay in
// America/Sao_Paulo. Sending a UTC date would shift the period for every
// transaction that happened between 21:00 and 00:00 local time.

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// abacatePayHost is the production host. The generic source requires
	// allowed_hosts because an operator types the URL; here the URL is ours, so the
	// allowlist is a constant and cannot be misconfigured.
	abacatePayHost = "api.abacatepay.com"
	// abacatePayDefaultBase is the endpoint used when nothing overrides it.
	abacatePayDefaultBase = "https://" + abacatePayHost
	// abacatePayStatementPath is the balance statement: the transactions that
	// moved the account, with their movements.
	abacatePayStatementPath = "/v2/bank-statement/list"
	// abacatePayPageLimit is the maximum the API accepts. Fewer pages is fewer
	// chances to lose one.
	abacatePayPageLimit = 100
	// abacatePayMaxPages bounds one ingest. A connector that loops forever on a
	// broken cursor is worse than one that stops and says so.
	abacatePayMaxPages = 200
	// abacatePayPrecision is centavos, which is what the API counts in.
	abacatePayPrecision = 100
)

// abacatePayZone is America/Sao_Paulo.
//
// A fixed offset rather than a location lookup: Brazil abolished daylight saving
// in 2019, so the offset has been -03:00 year round since then, and
// time.LoadLocation would make every ingest depend on tzdata being present on the
// host — a dependency that fails at the worst moment, on a machine that happens
// to lack it.
var abacatePayZone = time.FixedZone("BRT", -3*60*60)

// abacatePayStatement is the response envelope.
type abacatePayStatement struct {
	Data []struct {
		ID         string `json:"id"`
		Currency   string `json:"currency"`
		CreatedAt  string `json:"createdAt"`
		CheckoutID string `json:"checkoutId"`
		IntentID   string `json:"paymentIntentId"`
		Reference  string `json:"referenceId"`
		Movements  []struct {
			Amount        json.Number `json:"amount"`
			Kind          string      `json:"kind"`
			Method        string      `json:"method"`
			Description   string      `json:"description"`
			Category      string      `json:"category"`
			BalanceEffect string      `json:"balanceEffect"`
		} `json:"movements"`
		Customer struct {
			Name  string `json:"name"`
			Email string `json:"email"`
		} `json:"customer"`
	} `json:"data"`
	Success    bool   `json:"success"`
	Error      string `json:"error"`
	Pagination struct {
		HasMore bool   `json:"hasMore"`
		Next    string `json:"next"`
	} `json:"pagination"`
}

// AbacatePayStatementURL builds one page request for a window.
//
// from and to are inclusive days. They are converted to the provider's own zone
// before being formatted, because the API interprets them there: a window built
// in UTC would ask for a different set of transactions than the operator meant.
func AbacatePayStatementURL(from, to time.Time, cursor string) string {
	return AbacatePayStatementURLAt(abacatePayDefaultBase, from, to, cursor)
}

// AbacatePayStatementURLAt builds one page request against a given endpoint.
//
// The endpoint is a parameter so a test can point the connector at a stub that
// replays the documented responses, and so a deployment can point it at a sandbox.
// It is not reachable from a source: only the operator sets it, which is the same
// trust level as the database URL. A URL a client could choose would be an SSRF
// hole; an endpoint an operator configures at start-up is not.
func AbacatePayStatementURLAt(base string, from, to time.Time, cursor string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = abacatePayDefaultBase
	}
	q := url.Values{}
	q.Set("limit", fmt.Sprint(abacatePayPageLimit))
	if !from.IsZero() {
		q.Set("startDate", from.In(abacatePayZone).Format("2006-01-02"))
	}
	if !to.IsZero() {
		q.Set("endDate", to.In(abacatePayZone).Format("2006-01-02"))
	}
	if cursor != "" {
		q.Set("after", cursor)
	}
	return base + abacatePayStatementPath + "?" + q.Encode()
}

// ParseAbacatePayStatement turns a statement response into records.
//
// One record per movement, not per transaction. The bank statement itself lists
// the payment and the fee as two lines that move the balance in opposite
// directions, and a ledger books them as two entries; collapsing them would make
// every transaction with a fee an amount mismatch against a ledger that is
// actually correct.
func ParseAbacatePayStatement(body io.Reader, opts ParseOptions) ([]*Record, []error, string, error) {
	var payload abacatePayStatement
	dec := json.NewDecoder(body)
	dec.UseNumber()
	if err := dec.Decode(&payload); err != nil {
		return nil, nil, "", fmt.Errorf("%w: %v", ErrNotANumber, err)
	}
	// The API answers 200 with success:false and an error string for some
	// failures. Treating that as an empty statement would report "no movement
	// today" for an expired token.
	if !payload.Success && strings.TrimSpace(payload.Error) != "" {
		return nil, nil, "", fmt.Errorf("abacatepay: %s", payload.Error)
	}

	precision := opts.Precision
	if precision <= 0 {
		precision = abacatePayPrecision
	}

	var (
		records []*Record
		rowErrs []error
	)
	for _, txn := range payload.Data {
		occurredAt, err := time.Parse(time.RFC3339, txn.CreatedAt)
		if err != nil {
			// Without a date the record cannot be matched inside a window, and
			// guessing "now" would put last month's money in this month.
			rowErrs = append(rowErrs, fmt.Errorf("transaction %s: unparseable createdAt %q",
				txn.ID, txn.CreatedAt))
			continue
		}

		currency := txn.Currency
		if currency == "" {
			currency = opts.Currency
		}

		paymentID := cmp.Or(txn.IntentID, txn.CheckoutID)
		for i, mv := range txn.Movements {
			// An approved card sale is listed before its money exists. The settlement comes
			// later, as a transaction of its own.
			if strings.EqualFold(strings.TrimSpace(mv.BalanceEffect), "none") {
				continue
			}
			movement := abacatePayMovement(mv.Category, mv.Kind)
			if paymentID == "" && movement == MovementPayment {
				paymentID = txn.ID
			}
			amount, err := abacatePaySignedAmount(mv.Amount.String(), mv.BalanceEffect, precision)
			if err != nil {
				rowErrs = append(rowErrs, fmt.Errorf("transaction %s movement %d: %w", txn.ID, i, err))
				continue
			}

			reference := txn.Reference
			if reference == "" {
				reference = txn.CheckoutID
			}

			records = append(records, &Record{
				IngestID: opts.IngestID,
				SourceID: opts.SourceID,
				// The transaction id alone is not unique here: one transaction
				// carries several movements. The index makes the identity stable
				// across re-ingests of the same payload, which is what keeps the
				// append idempotent.
				ExternalID:  fmt.Sprintf("%s#%d", txn.ID, i),
				Reference:   reference,
				Amount:      amount,
				Precision:   precision,
				Currency:    currency,
				Description: abacatePayDescription(mv.Description, mv.Kind, mv.Method),
				OccurredAt:  occurredAt.UTC(),
				PaymentID:   paymentID,
				Movement:    movement,
				Method:      abacatePayMethod(mv.Method),
			})
		}
	}

	return records, rowErrs, payload.Pagination.Next, nil
}

// abacatePayMethod leaves out INTERNAL, which is how AbacatePay moves its own fees.
func abacatePayMethod(method string) string {
	if strings.EqualFold(strings.TrimSpace(method), "internal") {
		return ""
	}
	return paymentMethod(method)
}

// abacatePaySignedAmount converts one movement into signed minor units.
//
// The API sends an unsigned integer in centavos and a separate balanceEffect. The
// direction is not decoration: reading a fee as a deposit turns a 2.00 cost into a
// 2.00 income, and the reconciliation would then be wrong in both directions at
// once.
func abacatePaySignedAmount(raw, balanceEffect string, precision int) (*big.Int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrEmptyValue
	}

	// An integer in centavos. Parsing it as a decimal string would multiply it by
	// the precision a second time.
	cents, ok := new(big.Int).SetString(raw, 10)
	if !ok {
		return nil, fmt.Errorf("%w: %q is not an integer number of cents", ErrNotANumber, raw)
	}
	// The magnitude is what the provider sends; the direction comes from
	// balanceEffect. A negative raw would therefore be negated twice on a debit —
	// -100 with "debit" would come out as +100, turning money out into money in.
	// Refusing is the only safe reading: it is not clear which of the two the
	// provider meant.
	if cents.Sign() < 0 {
		return nil, fmt.Errorf("%w: %q is negative, but the direction belongs in balanceEffect", ErrAmountSign, raw)
	}

	normalized, ok := NormalizeMinor(cents, abacatePayPrecision, precision)
	if !ok {
		// The source is configured at a precision that cannot represent centavos
		// exactly. Rounding here would invent a value the provider never sent.
		return nil, fmt.Errorf("%w: %s cents cannot be expressed at precision %d",
			ErrAmountPrecision, raw, precision)
	}
	// The storage column is BIGINT, so a value beyond that would either overflow
	// or wrap at insert time. Refusing here keeps the failure next to the row
	// that caused it instead of at a database error nobody can trace.
	if new(big.Int).Abs(normalized).Cmp(MaxMinorAmount) > 0 {
		return nil, fmt.Errorf("%w: %q", ErrAmountRange, raw)
	}

	switch strings.ToLower(strings.TrimSpace(balanceEffect)) {
	case "credit":
		return normalized, nil
	case "debit":
		return new(big.Int).Neg(normalized), nil
	default:
		// No default direction. Guessing the sign of money is the failure this
		// whole module exists to prevent, so an unknown effect is a rejected row
		// and the operator sees it in ingest.error.
		return nil, fmt.Errorf("%w: unknown balanceEffect %q", ErrAmountSign, balanceEffect)
	}
}

// abacatePayDescription keeps the movement readable in the finding's explanation.
func abacatePayDescription(description, kind, method string) string {
	parts := make([]string, 0, 3)
	if d := strings.TrimSpace(description); d != "" {
		parts = append(parts, d)
	}
	if k := strings.TrimSpace(kind); k != "" {
		parts = append(parts, k)
	}
	if m := strings.TrimSpace(method); m != "" {
		parts = append(parts, m)
	}
	if len(parts) == 0 {
		return "AbacatePay"
	}
	return strings.Join(parts, " · ")
}

// fetchAbacatePay walks the statement pages for a window and returns every record.
//
// Pagination is not optional. The API returns at most 100 transactions per page,
// so a connector that fetches one page silently drops the rest of a busy day — and
// "the statement had 40 lines" is indistinguishable from "the statement had 100
// and 60 were lost", which is the worst shape a reconciliation bug can take.
func (p *HTTPProvider) fetchAbacatePay(ctx context.Context, src *Source, from, to time.Time) ([]*Record, []error, error) {
	client := p.Client
	if client == nil {
		timeout := time.Duration(src.Config.TimeoutSec) * time.Second
		if timeout <= 0 {
			timeout = 30 * time.Second
		}
		client = &http.Client{
			Timeout: timeout,
			// The API answers this endpoint directly; a redirect is never part of
			// the contract. Following one would take the request wherever the
			// response said — including an internal address — with the operator's
			// credential attached.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return fmt.Errorf("%w: the provider redirected the statement request", ErrProviderUnreachable)
			},
		}
	}

	base, err := providerBaseURL("abacatepay", p.AbacatePayBaseURL, abacatePayDefaultBase)
	if err != nil {
		return nil, nil, err
	}

	opts := ParseOptions{
		SourceID:  src.ID,
		Currency:  src.Currency,
		Precision: src.Precision,
	}

	var (
		all     []*Record
		rowErrs []error
		cursor  string
	)

	for page := 0; page < abacatePayMaxPages; page++ {
		target := AbacatePayStatementURLAt(base, from, to, cursor)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return nil, nil, fmt.Errorf("build request: %w", err)
		}
		req.Header.Set("Accept", "application/json")
		for k, v := range src.Config.Headers {
			req.Header.Set(k, v)
		}

		resp, err := client.Do(req)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: fetch %s: %w", ErrProviderUnreachable, abacatePayHost, err)
		}

		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			// A credential problem reported as "unexpected status 401" sends an
			// operator looking at the network instead of at the token.
			_, _ = io.CopyN(io.Discard, resp.Body, 4096)
			_ = resp.Body.Close()
			return nil, nil, fmt.Errorf("%w (status %d)", ErrProviderRejected, resp.StatusCode)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_, _ = io.CopyN(io.Discard, resp.Body, 4096)
			_ = resp.Body.Close()
			// A 5xx is the provider being unavailable, not the client's key. The two
			// send them to different places.
			return nil, nil, fmt.Errorf("%w: unexpected status %d", ErrProviderUnreachable, resp.StatusCode)
		}

		data, rerr := readProviderBody(abacatePayHost, resp.Body)
		_ = resp.Body.Close()
		if rerr != nil {
			return nil, nil, rerr
		}
		records, errs, next, perr := ParseAbacatePayStatement(bytes.NewReader(data), opts)
		if perr != nil {
			return nil, nil, perr
		}

		all = append(all, records...)
		rowErrs = append(rowErrs, errs...)

		if next == "" || next == cursor {
			// An empty or repeating cursor is the end, or a provider bug that
			// would otherwise spin forever.
			return all, rowErrs, nil
		}
		cursor = next
	}

	return nil, nil, fmt.Errorf("%w: abacatepay statement did not finish after %d pages",
		ErrTooManyRecords, abacatePayMaxPages)
}
