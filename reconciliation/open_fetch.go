package reconciliation

// How each provider is asked for its open charges. Paths, filters and statuses are from
// their published documentation; a status that is not here is not open.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	asaasPaymentsPath     = "/v3/payments"
	pagarMeChargesPath    = "/core/v5/charges"
	stripeIntentsPath     = "/v1/payment_intents"
	abacatePayCheckouts   = "/v2/checkouts/list"
	abacatePayTransparent = "/v2/transparents/list"
	// pagarMeChargesSize is small because the documentation gives no maximum.
	pagarMeChargesSize = 30
)

func hasOpenPayments(kind string) bool {
	switch kind {
	case KindAsaas, KindPagarMe, KindMercadoPago, KindStripe, KindAbacatePay:
		return true
	}
	return false
}

// FetchOpenPayments returns the charges of a source that moved no money yet, up to
// MaxOpenPayments of them.
func (p *HTTPProvider) FetchOpenPayments(ctx context.Context, src *Source, now time.Time) ([]*OpenPayment, error) {
	f := &openFetcher{provider: p, client: p.providerClient(src), src: src, now: now, precision: precisionOf(src),
		currency: strings.ToUpper(strings.TrimSpace(src.Currency))}
	var err error
	switch src.Kind {
	case KindAsaas:
		err = f.asaas(ctx)
	case KindMercadoPago:
		err = f.mercadoPago(ctx)
	case KindPagarMe:
		err = f.pagarMe(ctx)
	case KindStripe:
		err = f.stripe(ctx)
	case KindAbacatePay:
		err = f.abacatePay(ctx)
	}
	if err != nil {
		return nil, err
	}
	return f.found, nil
}

type openFetcher struct {
	provider  *HTTPProvider
	client    *http.Client
	src       *Source
	now       time.Time
	currency  string
	precision int
	found     []*OpenPayment
}

func (f *openFetcher) full() bool { return len(f.found) >= MaxOpenPayments }

// get reads one page into out.
func (f *openFetcher) get(ctx context.Context, target string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	applyProviderHeaders(req, f.src)
	req.Header.Set("User-Agent", "Tract/1.0")
	resp, err := f.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: fetch %s: %w", ErrProviderUnreachable, req.URL.Host, err)
	}
	if err := checkProviderStatus(resp); err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := readProviderBody(req.URL.Host, resp.Body)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(out); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: decode open payments: %v", ErrNotANumber, err)
	}
	return nil
}

// add keeps a charge whose amount and date can be read. The others are left out: this is
// a list to look at, not the statement.
func (f *openFetcher) add(o OpenPayment, amount *big.Int, amountErr error, created, due string) {
	at, err := ParseTime(created)
	if err != nil || amountErr != nil {
		return
	}
	o.Amount, o.CreatedAt, o.Precision, o.Currency = amount, at.UTC(), f.precision, f.currency
	// The day as the provider wrote it: 23:59 of a day there is the next one in UTC.
	if len(due) >= len("2006-01-02") {
		if day, err := time.Parse("2006-01-02", due[:len("2006-01-02")]); err == nil {
			o.DueAt = day
		}
	}
	f.found = append(f.found, &o)
}

func (f *openFetcher) decimal(raw providerScalar) (*big.Int, error) {
	return ParseAmount(raw.String(), f.precision, FormatPlain)
}

func (f *openFetcher) minor(raw providerScalar) (*big.Int, error) {
	return providerIntegerMinorAmount(raw.String(), 100, f.precision)
}

func firstText(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

// --- Asaas -------------------------------------------------------------------

var asaasOpen = []struct{ theirs, ours string }{
	{"OVERDUE", PaymentOverdue}, {"DUNNING_REQUESTED", PaymentOverdue},
	{"PENDING", PaymentPending}, {"AWAITING_RISK_ANALYSIS", PaymentPending},
	// Paid by card, and not in the account yet.
	{"CONFIRMED", PaymentReceivable},
}

func (f *openFetcher) asaas(ctx context.Context) error {
	base, err := providerBaseURL("asaas", f.provider.AsaasBaseURL, asaasDefaultBase)
	if err != nil {
		return err
	}
	for _, status := range asaasOpen {
		for offset := 0; !f.full(); offset += asaasPageLimit {
			var page struct {
				HasMore bool `json:"hasMore"`
				Data    []struct {
					ID          providerScalar `json:"id"`
					Status      string         `json:"status"`
					Value       providerScalar `json:"value"`
					BillingType string         `json:"billingType"`
					Description string         `json:"description"`
					Reference   providerScalar `json:"externalReference"`
					Created     string         `json:"dateCreated"`
					Due         string         `json:"dueDate"`
					Credit      string         `json:"estimatedCreditDate"`
				} `json:"data"`
			}
			query := url.Values{"status": {status.theirs}, "limit": {strconv.Itoa(asaasPageLimit)}, "offset": {strconv.Itoa(offset)}}
			if err := f.get(ctx, base+asaasPaymentsPath+"?"+query.Encode(), &page); err != nil {
				return err
			}
			for _, c := range page.Data {
				if c.Status != status.theirs {
					continue
				}
				due, method := c.Due, c.BillingType
				if status.ours == PaymentReceivable {
					due = c.Credit
				}
				if strings.EqualFold(method, "UNDEFINED") {
					method = "" // The customer chooses when paying.
				}
				amount, err := f.decimal(c.Value)
				f.add(OpenPayment{PaymentID: c.ID.String(), Status: status.ours, Reference: firstText(c.Reference.String(), c.ID.String()),
					Description: strings.TrimSpace(c.Description), Method: PaymentMethod(method)}, amount, err, c.Created, due)
			}
			if !page.HasMore || len(page.Data) == 0 {
				break
			}
		}
	}
	return nil
}

// --- Mercado Pago --------------------------------------------------------------

func (f *openFetcher) mercadoPago(ctx context.Context) error {
	base, err := providerBaseURL("mercadopago", f.provider.MercadoPagoBaseURL, mercadoPagoDefaultBase)
	if err != nil {
		return err
	}
	for _, status := range []struct {
		theirs, ours string
		days         int
	}{
		{"pending", PaymentPending, openPaymentDays}, {"in_process", PaymentPending, openPaymentDays},
		{"authorized", PaymentPending, openPaymentDays}, {"rejected", PaymentFailed, failedPaymentDays},
	} {
		for offset := 0; offset < mercadoPagoMaxOffset && !f.full(); offset += mercadoPagoPageLimit {
			var page struct {
				Results []struct {
					mercadoPagoPayment
					Expires string `json:"date_of_expiration"`
				} `json:"results"`
			}
			target := MercadoPagoPaymentsURLAt(base, f.now.AddDate(0, 0, -status.days), f.now, offset) + "&status=" + status.theirs
			if err := f.get(ctx, target, &page); err != nil {
				return err
			}
			for _, c := range page.Results {
				if !strings.EqualFold(strings.TrimSpace(c.Status), status.theirs) ||
					(c.CurrencyID != "" && !strings.EqualFold(c.CurrencyID, f.currency)) {
					continue
				}
				amount, err := f.decimal(c.TransactionAmount)
				f.add(OpenPayment{PaymentID: c.ID.String(), Status: status.ours, Reference: firstText(c.ExternalReference.String(), c.ID.String()),
					Description: strings.TrimSpace(c.Description), Method: PaymentMethod(c.PaymentMethodID, c.PaymentTypeID)}, amount, err, c.DateCreated, c.Expires)
			}
			if len(page.Results) < mercadoPagoPageLimit {
				break
			}
		}
	}
	return nil
}

// --- Pagar.me ------------------------------------------------------------------

func (f *openFetcher) pagarMe(ctx context.Context) error {
	base, err := providerBaseURL("pagarme", f.provider.PagarMeBaseURL, pagarMeDefaultBase)
	if err != nil {
		return err
	}
	for _, status := range []struct {
		theirs, ours string
		days         int
	}{
		{"pending", PaymentPending, openPaymentDays}, {"processing", PaymentPending, openPaymentDays}, {"failed", PaymentFailed, failedPaymentDays},
	} {
		for page := 1; !f.full(); page++ {
			var answer struct {
				Data []struct {
					ID      providerScalar `json:"id"`
					Code    providerScalar `json:"code"`
					Status  string         `json:"status"`
					Amount  providerScalar `json:"amount"`
					Method  string         `json:"payment_method"`
					Created string         `json:"created_at"`
				} `json:"data"`
			}
			query := url.Values{"status": {status.theirs}, "page": {strconv.Itoa(page)}, "size": {strconv.Itoa(pagarMeChargesSize)},
				"created_since": {f.now.AddDate(0, 0, -status.days).UTC().Format("2006-01-02")}}
			if err := f.get(ctx, base+pagarMeChargesPath+"?"+query.Encode(), &answer); err != nil {
				return err
			}
			for _, c := range answer.Data {
				if c.Status != status.theirs {
					continue
				}
				amount, err := f.minor(c.Amount)
				f.add(OpenPayment{PaymentID: c.ID.String(), Status: status.ours, Reference: firstText(c.Code.String(), c.ID.String()),
					Method: PaymentMethod(c.Method)}, amount, err, c.Created, "")
			}
			if len(answer.Data) < pagarMeChargesSize {
				break
			}
		}
	}
	return f.pagarMeReceivables(ctx, base)
}

// pagarMeReceivables adds the instalments still to be paid of each charge, with the day
// of the first one.
func (f *openFetcher) pagarMeReceivables(ctx context.Context, base string) error {
	charges := map[string]*OpenPayment{}
	var order []string
	cursor := ""
	for range pagarMeMaxPages {
		var raw json.RawMessage
		if err := f.get(ctx, PagarMePayablesURLAt(base, "waiting_funds", time.Time{}, time.Time{}, cursor), &raw); err != nil {
			return err
		}
		payables, next, err := decodePagarMePayables(bytes.NewReader(raw))
		if err != nil {
			return err
		}
		for _, p := range payables {
			id := pagarMePaymentID(p, pagarMeMovement(p.Type, p.OriginatorModel), p.ID.String())
			amount, err := f.minor(p.Amount)
			if err != nil || id == "" || !strings.EqualFold(strings.TrimSpace(p.Status), "waiting_funds") {
				continue
			}
			due, _ := ParseTime(p.PaymentDate)
			o := charges[id]
			if o == nil {
				created, err := ParseTime(firstText(p.CreatedAt, p.DateCreated, p.AccrualAt))
				if err != nil {
					created = f.now
				}
				o = &OpenPayment{PaymentID: id, Status: PaymentReceivable, Reference: id, Method: PaymentMethod(p.PaymentMethod),
					Currency: f.currency, Precision: f.precision, Amount: new(big.Int), CreatedAt: created.UTC(), DueAt: due.UTC()}
				charges[id], order = o, append(order, id)
			}
			o.Amount.Add(o.Amount, amount)
			if !due.IsZero() && (o.DueAt.IsZero() || due.Before(o.DueAt)) {
				o.DueAt = due.UTC()
			}
		}
		if next == "" || next == cursor || len(payables) == 0 {
			break
		}
		cursor = next
	}
	for _, id := range order {
		f.found = append(f.found, charges[id])
	}
	return nil
}

// --- Stripe --------------------------------------------------------------------

func (f *openFetcher) stripe(ctx context.Context) error {
	base, err := providerBaseURL("stripe", f.provider.StripeBaseURL, stripeDefaultBase)
	if err != nil {
		return err
	}
	cursor := ""
	for range stripeMaxPages {
		var page struct {
			HasMore bool `json:"has_more"`
			Data    []struct {
				ID          string          `json:"id"`
				Status      string          `json:"status"`
				Amount      providerScalar  `json:"amount"`
				Currency    string          `json:"currency"`
				Created     json.Number     `json:"created"`
				Description string          `json:"description"`
				Methods     []string        `json:"payment_method_types"`
				LastError   json.RawMessage `json:"last_payment_error"`
			} `json:"data"`
		}
		query := url.Values{"limit": {strconv.Itoa(stripePageLimit)}, "created[gte]": {strconv.FormatInt(f.now.AddDate(0, 0, -openPaymentDays).Unix(), 10)}}
		if cursor != "" {
			query.Set("starting_after", cursor)
		}
		if err := f.get(ctx, base+stripeIntentsPath+"?"+query.Encode(), &page); err != nil {
			return err
		}
		for _, c := range page.Data {
			cursor = c.ID
			created, err := stripeUnixSeconds(c.Created)
			if err != nil || !strings.EqualFold(c.Currency, f.currency) {
				continue
			}
			at := time.Unix(created, 0).UTC()
			status := ""
			switch c.Status {
			case "requires_action", "processing", "requires_capture":
				status = PaymentPending
			case "requires_payment_method":
				// Without a refused attempt this is somebody who opened the checkout and left.
				if refused := len(c.LastError) > 0 && !bytes.Equal(c.LastError, []byte("null")); refused && at.After(f.now.AddDate(0, 0, -failedPaymentDays)) {
					status = PaymentFailed
				}
			}
			if status == "" {
				continue
			}
			method := ""
			if len(c.Methods) == 1 {
				method = PaymentMethod(c.Methods[0])
			}
			amount, err := providerIntegerMinorAmount(c.Amount.String(), stripeCurrencyPrecision(c.Currency), f.precision)
			f.add(OpenPayment{PaymentID: c.ID, Status: status, Reference: firstText(c.Description, c.ID), Description: strings.TrimSpace(c.Description),
				Method: method}, amount, err, at.Format(time.RFC3339), "")
		}
		if !page.HasMore || len(page.Data) == 0 || f.full() {
			return nil
		}
	}
	return nil
}

// --- AbacatePay ----------------------------------------------------------------

// abacatePay reads both kinds of checkout. A key may be allowed to read only one.
func (f *openFetcher) abacatePay(ctx context.Context) error {
	base, err := providerBaseURL("abacatepay", f.provider.AbacatePayBaseURL, abacatePayDefaultBase)
	if err != nil {
		return err
	}
	var refused []error
	paths := []string{abacatePayCheckouts, abacatePayTransparent}
	for _, path := range paths {
		if err := f.abacatePayList(ctx, base+path); errors.Is(err, ErrProviderRejected) {
			refused = append(refused, err)
		} else if err != nil {
			return err
		}
	}
	if len(refused) == len(paths) {
		return refused[0]
	}
	return nil
}

func (f *openFetcher) abacatePayList(ctx context.Context, list string) error {
	cursors := []string{""}
	for range abacatePayMaxPages {
		var page struct {
			Data []struct {
				ID        string         `json:"id"`
				Reference providerScalar `json:"externalId"`
				Status    string         `json:"status"`
				Amount    providerScalar `json:"amount"`
				Created   string         `json:"createdAt"`
				Due       string         `json:"dueDate"`
				Expires   string         `json:"expiresAt"`
				Pix       string         `json:"brCode"`
			} `json:"data"`
			Success    *bool          `json:"success"`
			Error      providerScalar `json:"error"`
			Pagination struct {
				Next providerScalar `json:"next"`
			} `json:"pagination"`
		}
		query := url.Values{"status": {"PENDING"}, "limit": {strconv.Itoa(abacatePayPageLimit)}}
		if cursor := cursors[len(cursors)-1]; cursor != "" {
			query.Set("after", cursor)
		}
		if err := f.get(ctx, list+"?"+query.Encode(), &page); err != nil {
			return err
		}
		if page.Success != nil && !*page.Success {
			return fmt.Errorf("%w: abacatepay: %s", ErrProviderUnreachable, page.Error.String())
		}
		for _, c := range page.Data {
			if c.Status != "PENDING" {
				continue
			}
			method := ""
			if c.Pix != "" {
				method = MethodPix
			}
			amount, err := f.minor(c.Amount)
			f.add(OpenPayment{PaymentID: c.ID, Status: PaymentPending, Reference: firstText(c.Reference.String(), c.ID), Method: method},
				amount, err, c.Created, firstText(c.Due, c.Expires))
		}
		next := page.Pagination.Next.String()
		if next == "" || slices.Contains(cursors, next) || f.full() {
			return nil
		}
		cursors = append(cursors, next)
	}
	return nil
}
