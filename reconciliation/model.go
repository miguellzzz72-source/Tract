// Package reconciliation is the automatic reconciliation layer: it ingests
// records from payment providers and banks, matches them against the ledger,
// reports only the divergences that need a human, and closes the day.
//
// It is additive. The reconciliation that already ships with Tract keeps
// working exactly as it does today — this package owns its own tables, its own
// store, and its own routes under /reconciliation, and never mutates the
// existing upload/start pipeline.
//
// Two rules shape every type here:
//
//   - Money is never a float. Amounts are signed integers in minor units with
//     an explicit precision, because "the totals do not match" must be a fact
//     and not a rounding artifact.
//   - Ingesting the same provider transaction twice is not an error. Providers
//     retry, webhooks duplicate, and a file gets uploaded again. Identity is
//     (source, external id), and a repeat is skipped and counted.
package reconciliation

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
	"unicode"

	"github.com/shopspring/decimal"
)

// Source kinds. A source is one configured origin of external records.
const (
	// KindFile is an upload: the caller sends the bytes, Tract parses them.
	KindFile = "file"
	// KindHTTP is a pull: Tract fetches a URL on demand.
	KindHTTP = "http"
	// KindPush is a webhook: the provider posts records to Tract.
	KindPush = "push"
	// KindAbacatePay is a provider connector: Tract knows the endpoint, the
	// authentication, the pagination and the shape of the payload, so the client
	// supplies a token and nothing else. A field map cannot express that API — its
	// amounts are integer cents, its sign lives in a separate field, and one
	// transaction carries several movements.
	KindAbacatePay = "abacatepay"
	// KindStripe pulls Stripe balance transactions. Amounts are already signed
	// and gross, with the processor fee in a separate field; the connector books
	// the gross and the fee as two records so the ledger's separate entries match.
	KindStripe = "stripe"
	// KindMercadoPago pulls Mercado Pago payments and books their gross amount,
	// seller-absorbed fees and refunds as separate records.
	KindMercadoPago = "mercadopago"
	// KindPagarMe pulls Pagar.me paid payables and successful transfers,
	// booking each signed gross amount and its fee as separate records.
	KindPagarMe = "pagarme"
	// KindAsaas pulls Asaas financial transactions (the account statement), one
	// record per signed entry including fees, authenticated with access_token.
	KindAsaas = "asaas"
)

// Adding a kind here is not enough.
//
// reconciliation_sources.kind has a CHECK constraint, and a new value that exists
// in this file but not in the database fails at insert with a 500 — after every
// unit test has passed, because the tests use the in-memory store, which has no
// constraints. That is exactly how abacatepay shipped broken: the Go validation
// accepted it, the table did not. The constraint lives in sql/1794300000.sql and is
// widened by sql/1795200000.sql, sql/1795900000.sql and sql/1796100000.sql.

// Ingest statuses.
const (
	IngestPending   = "pending"
	IngestRunning   = "running"
	IngestCompleted = "completed"
	IngestFailed    = "failed"
)

// Amount formats. The separator convention has to be declared, never guessed:
// "1.500" is fifteen hundred in Brazil and one and a half in the United States,
// and a reconciler that guesses will happily report a thousand-fold divergence.
const (
	FormatPlain = "plain"
	FormatBR    = "br"
	FormatUS    = "us"
	// FormatMinor is an integer in the smallest unit, as most payment APIs write it: 1050 is
	// 10.50. Nothing in the number says so, which is why it has to be declared.
	FormatMinor = "minor"
)

// Errors that callers branch on.
var (
	ErrNoSource = errors.New("reconciliation: source not found")
	ErrNoIngest = errors.New("reconciliation: ingest not found")
	ErrNoRecord = errors.New("reconciliation: record not found")
	ErrNoRun    = errors.New("reconciliation: matching run not found")
	ErrNoPair   = errors.New("reconciliation: match not found")
	// ErrPairReviewed reports a pair that already carries a human decision.
	// Re-deciding would erase who approved what.
	ErrPairReviewed = errors.New("reconciliation: match has already been reviewed")
	// ErrInvalidDecision reports a review status that is not a verdict.
	ErrInvalidDecision = errors.New("reconciliation: decision must be confirmed or rejected")
	// ErrAlreadyExists reports a duplicate identifier on insert.
	ErrAlreadyExists = errors.New("reconciliation: already exists")
	// ErrTooManyRecords reports a selection larger than one pass may handle.
	ErrTooManyRecords = errors.New("reconciliation: selection is too large for one pass")
	ErrNoException    = errors.New("reconciliation: exception not found")
	// ErrExceptionClosed reports an exception that already carries a decision.
	ErrExceptionClosed = errors.New("reconciliation: exception has already been closed")
	// ErrNoRule reports that no adjustment rule covers a finding. It is a
	// deliberate dead end: this module never invents an account to book to.
	ErrNoRule = errors.New("reconciliation: adjustment rule not found")
	// ErrInvalidRule reports a rule that cannot be used safely.
	ErrInvalidRule = errors.New("reconciliation: invalid adjustment rule")
	// ErrRuleInactive reports a rule that has been switched off.
	ErrRuleInactive = errors.New("reconciliation: adjustment rule is inactive")
	// ErrRuleMismatch reports a rule that books a different kind, or another
	// source's findings, than the one it was asked to prepare.
	ErrRuleMismatch = errors.New("reconciliation: adjustment rule does not cover this finding")
	// ErrRuleAmbiguous reports several rules covering the same finding. Picking
	// one would be a guess about which account money lands in.
	ErrRuleAmbiguous = errors.New("reconciliation: more than one adjustment rule covers this finding")
	// ErrNotAdjustable reports a finding that is not a money difference. An
	// ambiguity or a late settlement cannot be booked away.
	ErrNotAdjustable = errors.New("reconciliation: this finding is not a money difference")
	// ErrNothingToAdjust reports a finding with no amount at stake.
	ErrNothingToAdjust = errors.New("reconciliation: nothing to adjust")
	// ErrAdjustmentTooLarge reports a draft above the rule's ceiling.
	ErrAdjustmentTooLarge = errors.New("reconciliation: adjustment exceeds the rule's ceiling")
	// ErrNoAdjustment reports a draft that does not exist.
	ErrNoAdjustment = errors.New("reconciliation: adjustment not found")
	// ErrAdjustmentExists reports a second live draft for the same finding.
	// Two approved entries against one finding would book the same difference
	// twice, which is the one mistake a reconciler must not make.
	ErrAdjustmentExists = errors.New("reconciliation: this finding already has an adjustment")
	// ErrAdjustmentDecided reports a draft that already carries a decision.
	ErrAdjustmentDecided = errors.New("reconciliation: adjustment has already been decided")
	// ErrNotAuthorized reports an approver the rule does not name. Approval is
	// authorised by the rule, not by whoever calls the endpoint.
	ErrNotAuthorized = errors.New("reconciliation: approver is not authorised by the rule")
	// ErrNoClose reports a run that has not been closed.
	ErrNoClose = errors.New("reconciliation: close not found")
	// ErrAlreadyClosed reports a second close of the same run. A close is a
	// signed statement about a moment; signing it again would erase the first.
	ErrAlreadyClosed = errors.New("reconciliation: run has already been closed")
	// ErrCloseBlocked reports a run with something still open: a high-severity
	// finding nobody explained, or a pair nobody judged.
	ErrCloseBlocked = errors.New("reconciliation: the run cannot be closed yet")
	// ErrCloseNeedsNote reports a close whose numbers do not add up and that
	// does not say why. Closing over an unexplained difference without a
	// sentence is how a reconciliation becomes a formality.
	ErrCloseNeedsNote = errors.New("reconciliation: closing with an unexplained difference needs a note")
	// ErrMissingActor reports a decision with no name attached.
	ErrMissingActor = errors.New("reconciliation: a decision must name who gave it")
	// ErrPrecisionMismatch reports data expressed at more than one precision.
	//
	// A record's amount is minor units *of that record's own precision*: 100
	// cents and 100 thousandths are both "100" and differ by a factor of ten.
	// Summing or comparing them without converting is the one arithmetic error
	// this module exists to prevent, and it is silent — the total looks like a
	// total.
	ErrPrecisionMismatch = errors.New("reconciliation: data is expressed at more than one precision")
	// ErrProviderRejected reports that a provider connector refused the
	// credential.
	//
	// It is separate from ErrNotAuthorized, which is about a person approving an
	// adjustment under a rule. Sharing one sentinel made the client read
	// "approver is not authorised by the rule" when their AbacatePay token was
	// wrong — a message that sends them looking in the wrong system.
	ErrProviderRejected = errors.New("reconciliation: the provider rejected the credential")
	// ErrProviderUnreachable reports that the provider could not be reached at all:
	// a bad host, a 5xx, a timeout. Not the client's key.
	ErrProviderUnreachable = errors.New("reconciliation: the provider could not be reached")
	// ErrSourcePrecisionLocked reports an attempt to change a source's precision
	// after records have been ingested under it. Changing it re-scales nothing:
	// stored rows keep the units they were parsed into, so the next sum would
	// add cents to thousandths.
	ErrSourcePrecisionLocked = errors.New("reconciliation: the source precision cannot change after records exist")
	// ErrEmptyValue reports a missing amount. It is deliberately distinct from
	// ErrNotANumber: "the cell was blank" and "the cell said abc" send an
	// operator to two different places in the source file.
	ErrEmptyValue = errors.New("reconciliation: empty amount")
	// ErrNotANumber reports a value that is present but not numeric.
	ErrNotANumber = errors.New("reconciliation: amount is not a number")
	// ErrAmountSign reports a value that carries its sign twice, e.g. "(-1,00)".
	// Reading it as positive or as negative would both be guesses, and the sign
	// is the direction the money moved.
	ErrAmountSign = errors.New("reconciliation: amount carries more than one sign")
	// ErrAmountPrecision reports a value with more decimals than the source
	// precision allows. Rounding it silently would create a divergence that no
	// later step could explain.
	ErrAmountPrecision = errors.New("reconciliation: amount has more decimals than the precision allows")
	ErrAmountRange     = errors.New("reconciliation: amount exceeds the representable range")
	ErrInvalidFormat   = errors.New("reconciliation: unknown amount format")
	ErrInvalidSource   = errors.New("reconciliation: invalid source")
	// ErrLedgerDebitCredit refuses a ledger file whose amounts are only told apart
	// by a debit and a credit column. In the books a debit to the bank account is
	// money in; on the bank's statement it is money out. Nothing in the file says
	// which one was meant, and the wrong one inverts every entry.
	ErrLedgerDebitCredit = errors.New("reconciliation: the ledger file has debit and credit columns, " +
		"which do not say whether money came in or went out; " +
		"send one signed amount column, or name it in field_map as amount")
	// ErrLedgerIndicator refuses a ledger file with one amount column whose direction
	// is a D or a C beside it, for the same reason as ErrLedgerDebitCredit.
	ErrLedgerIndicator = errors.New("reconciliation: the ledger file marks its amounts as debit or credit, " +
		"which does not say whether money came in or went out; " +
		"send one signed amount column without the indicator, or use Entrada and Saída as its values; " +
		"naming the indicator in field_map as direction reads debit as money out")
)

// MaxMinorAmount bounds a single amount to the int64 range, which is what the
// storage column holds. A reconciliation row is one transaction, not an
// aggregate, so this ceiling is far above anything real — and it is enforced
// loudly rather than wrapping around.
var MaxMinorAmount = new(big.Int).SetInt64(1<<62 - 1)

// SourceConfig is the connector configuration.
//
// One flat struct with omitempty fields rather than a union per kind: the
// validator rejects fields that would silently do nothing, and the JSON stays
// readable in the studio. A field that does not apply to the kind is a mistake
// worth reporting, not a detail to ignore.
type SourceConfig struct {
	// URL is the endpoint to pull from. Required for kind=http.
	URL string `json:"url,omitempty"`
	// Method defaults to GET.
	Method string `json:"method,omitempty"`
	// Headers are sent as-is on every pull, which means a provider's bearer
	// token usually lives in here. They are therefore treated as secret on the
	// way out: Redacted replaces the values before a source leaves the process,
	// and SecretMask is the value a client sends back to mean "keep the one you
	// already have".
	Headers map[string]string `json:"headers,omitempty"`
	// RecordsPath is the dot path to the array inside the response, e.g.
	// "data.items". Empty means the body is the array.
	RecordsPath string `json:"records_path,omitempty"`
	// FieldMap maps canonical field names to provider paths. Without it the
	// canonical names are used directly.
	FieldMap map[string]string `json:"field_map,omitempty"`
	// AmountFormat declares how amounts are written: plain, br, us, or minor for an integer
	// in cents.
	AmountFormat string `json:"amount_format,omitempty"`
	// Outgoing are the values of the direction field that mean money out, for a provider that
	// sends every amount positive and says "refund" or "withdrawal" beside it. Every other
	// value is then money in.
	Outgoing []string `json:"outgoing,omitempty"`
	// Pages says how to ask an http source for the rest of its records, and Period how to ask
	// for the days of a pull. Without them one answer is read, whatever it holds.
	Pages  *PageConfig   `json:"pages,omitempty"`
	Period *PeriodConfig `json:"period,omitempty"`
	// TimeoutSec bounds one fetch. Defaults to 30.
	TimeoutSec int `json:"timeout_sec,omitempty"`
	// WindowDays is how far back one pull reaches, in days. Defaults to 1:
	// yesterday and today, which is what a daily pull needs. It is stored on the
	// source because a backfill and a daily run want different answers, and the
	// difference should not be a code change.
	WindowDays int `json:"window_days,omitempty"`
	// AllowedHosts restricts where a fetch may go. Required for kind=http so a
	// misconfigured source cannot be pointed at internal infrastructure.
	AllowedHosts []string `json:"allowed_hosts,omitempty"`
	// LedgerID is the ledger this source reconciles against. Empty means the
	// seeded default ledger, so an existing source keeps its old behaviour
	// while new sources can be scoped explicitly. Without it a candidate from
	// another ledger with the same amount, currency and date could be paired
	// with this source's record and look like a clean match.
	LedgerID string `json:"ledger_id,omitempty"`
	// BalanceID is the balance of the ledger that is this account at the bank. The statement
	// is then compared with what entered and left it, and imported entries are not used.
	BalanceID string `json:"balance_id,omitempty"`
	// FeeContract is what was agreed with the provider, in the format
	// ParseContract reads. Runs of the source are checked against it.
	FeeContract json.RawMessage `json:"fee_contract,omitempty"`
}

// DefaultLedgerID matches the ledger seeded by the first migration. It is
// declared here so the matcher can scope old sources without importing the
// api package, which would be a cycle.
const DefaultLedgerID = "general_ledger_id"

// ScopedLedgerID returns the ledger a source reconciles against.
func (s Source) ScopedLedgerID() string {
	if id := strings.ToUpper(strings.TrimSpace(s.Config.LedgerID)); id != "" {
		return id
	}
	return DefaultLedgerID
}

// SecretMask is what a redacted header value is replaced with, and what a client
// sends back to mean "keep the value you already have".
//
// A single constant for both directions on purpose: if the marker a response
// emits were different from the marker an update recognises, a client doing
// read-modify-write would write the mask itself into the credential — a bug that
// looks like it works until the next pull returns 401.
const SecretMask = "********"

// Redacted returns a copy safe to hand to a caller.
//
// Header values are the one field here that routinely carries a provider
// credential, and a source's configuration was previously returned verbatim: a
// bearer token in the request path of a GET. The names stay, because an operator
// needs to see *that* an Authorization header is configured; the values do not.
//
// The copy matters: redacting in place would blank the stored source for
// whatever else is holding the same pointer.
func (c SourceConfig) Redacted() SourceConfig {
	out := c
	if len(c.Headers) > 0 {
		out.Headers = make(map[string]string, len(c.Headers))
		for k := range c.Headers {
			out.Headers[k] = SecretMask
		}
	}
	out.AllowedHosts = append([]string(nil), c.AllowedHosts...)
	return out
}

// IsMasked reports whether a submitted header value is the redaction marker
// rather than a new secret.
func IsMasked(value string) bool {
	return strings.TrimSpace(value) == SecretMask
}

// mergeSecrets fills in the header values a caller left masked, from the source
// that is already stored.
//
// This is the other half of redaction, and skipping it is how redaction turns
// into data loss: a client reads a source, changes its name, sends the whole
// object back, and the credential becomes the literal string "********". A
// masked value means "unchanged", never "set it to this". It does not look at where the
// secret goes: KeepSecrets does, and is the one to call.
func (c SourceConfig) mergeSecrets(stored SourceConfig) SourceConfig {
	out := c
	if len(c.Headers) == 0 {
		return out
	}
	out.Headers = make(map[string]string, len(c.Headers))
	for k, v := range c.Headers {
		if IsMasked(v) {
			// An unknown name has nothing to keep. Dropping it is right: writing
			// the mask as the value would produce a source that fails at pull
			// time with a credential that looks configured.
			if kept, ok := stored.Headers[k]; ok {
				out.Headers[k] = kept
			}
			continue
		}
		out.Headers[k] = v
	}
	return out
}

// Source is a configured origin of external records.
type Source struct {
	ID        string       `json:"source_id"`
	Name      string       `json:"name"`
	Kind      string       `json:"kind"`
	Config    SourceConfig `json:"config"`
	Currency  string       `json:"currency"`
	Precision int          `json:"precision"`
	Active    bool         `json:"active"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
}

// Validate reports whether the source can be used. It is deliberately strict:
// a source that half-works produces a reconciliation that half-matches, and
// that is worse than one that refuses to start.
func (s *Source) Validate() error {
	if strings.TrimSpace(s.Name) == "" {
		return fmt.Errorf("%w: name is required", ErrInvalidSource)
	}
	switch s.Kind {
	case KindFile, KindHTTP, KindPush, KindAbacatePay, KindStripe, KindMercadoPago, KindPagarMe, KindAsaas:
	default:
		return fmt.Errorf("%w: kind must be file, http, push, abacatepay, stripe, mercadopago, pagarme or asaas", ErrInvalidSource)
	}
	if strings.TrimSpace(s.Currency) == "" {
		return fmt.Errorf("%w: currency is required", ErrInvalidSource)
	}
	if !validPrecision(s.Precision) {
		return fmt.Errorf("%w: precision must be a power of ten (1, 100, 1000, ...)", ErrInvalidSource)
	}
	switch s.Config.AmountFormat {
	case "", FormatPlain, FormatBR, FormatUS, FormatMinor:
	default:
		return fmt.Errorf("%w: amount_format must be plain, br, us or minor", ErrInvalidSource)
	}
	if s.Kind == KindHTTP {
		if strings.TrimSpace(s.Config.URL) == "" {
			return fmt.Errorf("%w: http sources need a url", ErrInvalidSource)
		}
		if len(s.Config.AllowedHosts) == 0 {
			return fmt.Errorf("%w: http sources need allowed_hosts", ErrInvalidSource)
		}
		if err := s.Config.validatePull(); err != nil {
			return err
		}
	}
	// The provider connectors know the URL, the pagination and the payload. What
	// they cannot know is the credential, so that is the one thing required — and
	// the fields that would silently do nothing are refused rather than ignored.
	switch s.Kind {
	case KindAbacatePay, KindStripe, KindMercadoPago, KindPagarMe, KindAsaas:
		credential := "API key"
		switch s.Kind {
		case KindStripe, KindPagarMe:
			credential = "secret key"
		case KindMercadoPago:
			credential = "access token"
		}
		if s.Kind == KindAsaas {
			if !hasHeader(s.Config.Headers, "access_token") {
				return fmt.Errorf("%w: asaas sources need an access_token header with the API key",
					ErrInvalidSource)
			}
		} else if !hasCredential(s.Config.Headers) {
			return fmt.Errorf("%w: %s sources need an Authorization header with the %s",
				ErrInvalidSource, s.Kind, credential)
		}
		if strings.TrimSpace(s.Config.URL) != "" {
			return fmt.Errorf("%w: %s sources use the provider's endpoint; drop url",
				ErrInvalidSource, s.Kind)
		}
		if strings.TrimSpace(s.Config.RecordsPath) != "" || len(s.Config.FieldMap) > 0 {
			return fmt.Errorf("%w: %s sources parse the provider's own payload; "+
				"drop records_path and field_map", ErrInvalidSource, s.Kind)
		}
	}
	return nil
}

// hasHeader reports whether headers carry a non-empty value under name,
// case-insensitively.
func hasHeader(headers map[string]string, name string) bool {
	for key, value := range headers {
		if strings.EqualFold(strings.TrimSpace(key), name) && strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}

// hasCredential reports whether the headers carry something to authenticate with.
//
// The value is checked for presence, never for shape: the connector cannot know
// whether AbacatePay's keys are prefixed, and rejecting a valid key because it
// does not look like the documentation example is worse than letting the provider
// answer 401.
func hasCredential(headers map[string]string) bool {
	return hasHeader(headers, "authorization")
}

// Ingest is one fetch or upload: a batch of records that arrived together.
type Ingest struct {
	ID           string     `json:"ingest_id"`
	SourceID     string     `json:"source_id"`
	Status       string     `json:"status"`
	WindowStart  time.Time  `json:"window_start"`
	WindowEnd    time.Time  `json:"window_end"`
	RecordCount  int        `json:"record_count"`
	SkippedCount int        `json:"skipped_count"`
	Error        string     `json:"error,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
	// RejectedCount is how many rows could not be read. Rejected names the first of them.
	RejectedCount int            `json:"rejected_count"`
	Rejected      []RejectedLine `json:"rejected,omitempty"`
}

// Record is one normalized external transaction.
//
// Amount is signed and expressed in minor units: a debit from the account is
// negative, a credit is positive. Providers disagree about which field carries
// the sign, so normalization happens once, here, and everything downstream
// compares plain integers.
type Record struct {
	ID          string          `json:"record_id"`
	IngestID    string          `json:"ingest_id"`
	SourceID    string          `json:"source_id"`
	ExternalID  string          `json:"external_id"`
	Reference   string          `json:"reference"`
	Amount      *big.Int        `json:"-"`
	Precision   int             `json:"precision"`
	Currency    string          `json:"currency"`
	LedgerID    string          `json:"ledger_id,omitempty"`
	Description string          `json:"description"`
	OccurredAt  time.Time       `json:"occurred_at"`
	Raw         json.RawMessage `json:"raw,omitempty"`
	// PaymentID is the provider's identifier of the payment this line is part of, Movement
	// what it is of that payment, and Method how it was paid. All empty for a bank.
	PaymentID string `json:"payment_id,omitempty"`
	Movement  string `json:"movement,omitempty"`
	Method    string `json:"method,omitempty"`

	// derivedID says ExternalID was made from the row itself.
	derivedID bool
	// anonymousID is the id the row may be stored under from before its composite
	// columns were read. See storedAnonymously.
	anonymousID string
}

// NormalizeMinor converts minor units from one precision to another.
//
// Two systems can both say "minor units" and still disagree: a source with
// precision 100 counts cents, one with precision 10000 counts hundredths of a
// cent. Comparing them directly is a factor-of-a-hundred error in the one number
// a reconciliation exists to verify, so the conversion is explicit and refuses
// to round.
//
// It returns false when the value cannot be represented at the target precision
// (a 4-decimal amount asked for at 2 decimals). Rounding there would invent a
// number the ledger never had.
func NormalizeMinor(minor *big.Int, fromPrecision, toPrecision int) (*big.Int, bool) {
	if minor == nil {
		return nil, false
	}
	if !validPrecision(fromPrecision) || !validPrecision(toPrecision) {
		return nil, false
	}
	if fromPrecision == toPrecision {
		return new(big.Int).Set(minor), true
	}

	num := new(big.Int).Mul(minor, big.NewInt(int64(toPrecision)))
	quotient, remainder := new(big.Int).QuoRem(num, big.NewInt(int64(fromPrecision)), new(big.Int))
	if remainder.Sign() != 0 {
		return nil, false
	}
	return quotient, true
}

// clone copies a record, including the big.Int it owns. Stores hand out copies
// so a caller cannot mutate what is persisted.
func (r *Record) clone() *Record {
	out := *r
	if r.Amount != nil {
		out.Amount = new(big.Int).Set(r.Amount)
	}
	if r.Raw != nil {
		out.Raw = append(json.RawMessage(nil), r.Raw...)
	}
	return &out
}

// validPrecision reports whether precision is a power of ten, which is what
// makes "minor units" meaningful.
func validPrecision(p int) bool {
	if p < 1 || p > 1_000_000_000 {
		return false
	}
	for p > 1 {
		if p%10 != 0 {
			return false
		}
		p /= 10
	}
	return true
}

// checkPrecision reports data expressed at a precision other than the one the
// caller is about to do arithmetic in.
//
// It exists because the failure it prevents is silent. A record stores its
// amount in minor units at its own precision, and the precision is captured at
// parse time: if a source's precision is ever changed, rows written before the
// change keep their old units. Summing them afterwards adds cents to thousandths
// and produces a total that looks like a total. Refusing is the only answer that
// keeps a number on a signed record honest.
//
// The message names one offending row rather than counting, because the operator
// needs to know where to look, not how many.
func checkPrecision(what string, precision int, candidates []int, ids []string) error {
	for i, p := range candidates {
		if p == precision {
			continue
		}
		id := ""
		if i < len(ids) {
			id = ids[i]
		}
		return fmt.Errorf("%w: %s %s is at precision %d, this pass is at %d",
			ErrPrecisionMismatch, what, id, p, precision)
	}
	return nil
}

// decimalsForPrecision returns how many decimal places a precision implies.
func decimalsForPrecision(p int) int {
	n := 0
	for p > 1 {
		p /= 10
		n++
	}
	return n
}

// AmountFormatError reports an amount written in another separator convention
// than the one it was read under, such as "150.00" under br.
//
// It is a type of its own because it condemns the file and not only the row: the
// value shows that the format is wrong for at least part of the file, so the rows
// that do parse cannot be trusted either.
type AmountFormatError struct {
	Value  string
	Format string
}

func (e *AmountFormatError) Error() string {
	example := "1500.00, with no thousands separator"
	switch e.Format {
	case FormatBR:
		example = "1.500,00 or 1500,00"
	case FormatUS:
		example = "1,500.00 or 1500.00"
	case FormatMinor:
		example = "150000, in cents"
	}
	return fmt.Sprintf("reconciliation: amount %q contradicts amount_format %s (expected a value like %s)",
		e.Value, e.Format, example)
}

// Unwrap keeps errors.Is(err, ErrInvalidFormat) true.
func (e *AmountFormatError) Unwrap() error { return ErrInvalidFormat }

// amountFormatConflict returns an error when any of the row errors is an amount
// that contradicts the format, and nil otherwise. A caller that gets one must not
// store the rows that did parse. It wraps the first conflict, which carries its
// row, and counts the others.
func amountFormatConflict(rowErrs []error) error {
	var (
		first error
		count int
	)
	for _, err := range rowErrs {
		var mismatch *AmountFormatError
		if errors.As(err, &mismatch) {
			if first == nil {
				first = err
			}
			count++
		}
	}
	switch count {
	case 0:
		return nil
	case 1:
		return fmt.Errorf("nothing was stored: %w", first)
	default:
		return fmt.Errorf("nothing was stored: %w; and %d more like it", first, count-1)
	}
}

// ParseAmount converts a decimal string into signed minor units.
//
// format declares the separator convention. An undeclared comma is rejected
// rather than guessed, because guessing wrong is a silent factor-of-a-thousand
// error in the one number that decides whether money reconciled.
func ParseAmount(raw string, precision int, format string) (*big.Int, error) {
	if !validPrecision(precision) {
		return nil, fmt.Errorf("%w: %d", ErrInvalidSource, precision)
	}

	s := sanitizeNumeric(raw)
	if s == "" {
		return nil, ErrEmptyValue
	}

	// Accounting convention: (1.234,56) means negative. Bank exports and ERP
	// reports still use it, and a reconciler that reads the parentheses as
	// garbage loses the row — which is the worst possible way to fail, because
	// the amount it drops is exactly the one that would not balance.
	negative := false
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") && len(s) > 1 {
		negative = true
		s = strings.TrimSpace(s[1 : len(s)-1])
		if s == "" {
			return nil, ErrEmptyValue
		}
	}
	// An unbalanced parenthesis is not a number; refusing it beats guessing
	// which half of the pair the exporter meant.
	if strings.ContainsAny(s, "()") {
		return nil, fmt.Errorf("%w: %q has an unbalanced parenthesis", ErrInvalidFormat, raw)
	}

	switch s[0] {
	case '-':
		if negative {
			return nil, fmt.Errorf("%w: %q", ErrAmountSign, raw)
		}
		negative, s = true, strings.TrimSpace(s[1:])
	case '+':
		if negative {
			return nil, fmt.Errorf("%w: %q", ErrAmountSign, raw)
		}
		s = strings.TrimSpace(s[1:])
	}
	if s == "" {
		return nil, ErrEmptyValue
	}
	// A second sign is a malformed value, not a double negative. Accepting it
	// would turn "--1" into +1 and quietly flip the direction of money.
	if s[0] == '-' || s[0] == '+' {
		return nil, fmt.Errorf("%w: %q", ErrAmountSign, raw)
	}

	separators := format
	if format == FormatMinor {
		whole, rest, _ := strings.Cut(s, ".")
		if strings.Trim(rest, "0") != "" {
			return nil, &AmountFormatError{Value: strings.TrimSpace(raw), Format: format}
		}
		s, precision, separators = whole, 1, FormatPlain
	}
	normalized, err := normalizeSeparators(s, separators)
	if errors.Is(err, errContradictsFormat) {
		if format == "" {
			format = FormatPlain
		}
		return nil, &AmountFormatError{Value: strings.TrimSpace(raw), Format: format}
	}
	if err != nil {
		return nil, err
	}

	d, err := decimal.NewFromString(normalized)
	if err != nil {
		return nil, fmt.Errorf("%w: %q", ErrNotANumber, raw)
	}

	scaled := d.Mul(decimal.NewFromInt(int64(precision)))
	if !scaled.Equal(scaled.Truncate(0)) {
		return nil, fmt.Errorf("%w: %q with precision %d", ErrAmountPrecision, raw, precision)
	}

	out := scaled.BigInt()
	if negative {
		out.Neg(out)
	}
	if new(big.Int).Abs(out).Cmp(MaxMinorAmount) > 0 {
		return nil, fmt.Errorf("%w: %q", ErrAmountRange, raw)
	}
	return out, nil
}

// ParseTolerancePercent converts a proportional tolerance given in percent
// ("4", "2.5", "0.40") into basis points of the amount (400, 250, 40). It is
// parsed with precision 100 so "4.25" is exactly 425 bps and a third decimal is
// rejected rather than silently rounded. Zero disables the proportional part;
// 100% is the ceiling because a wider band would let every amount pair with
// every other.
func ParseTolerancePercent(raw string) (int, error) {
	minor, err := ParseAmount(raw, 100, FormatPlain)
	if err != nil {
		return 0, err
	}
	if minor.Sign() < 0 {
		return 0, fmt.Errorf("%w: tolerance percent cannot be negative", ErrInvalidFormat)
	}
	if !minor.IsInt64() || minor.Int64() > 10000 {
		return 0, fmt.Errorf("%w: tolerance percent must be between 0 and 100", ErrInvalidFormat)
	}
	return int(minor.Int64()), nil
}

// numericNoise removes characters that carry no numeric meaning but appear in
// real exports: typographic minus signs, group separators written as spaces,
// and currency symbols.
//
// Every one of these is a byte sequence that would otherwise make an entire row
// unparseable. Excel substitutes U+2212 for the hyphen when a cell is pasted
// from Word; pt-BR reports group thousands with a no-break space; bank CSVs
// prefix the amount with "R$". None of them change the value, so refusing the
// row over them would be pedantry that costs money.
var numericNoise = strings.NewReplacer(
	"\u2212", "-", // MINUS SIGN
	"\u2012", "-", // FIGURE DASH
	"\u2010", "-", // HYPHEN
	"\u2011", "-", // NON-BREAKING HYPHEN
	"\u00a0", "", // NO-BREAK SPACE — the pt-BR group separator
	"\u202f", "", // NARROW NO-BREAK SPACE
	"\u2009", "", // THIN SPACE
	"\u2007", "", // FIGURE SPACE
	" ", "", // a plain space inside a number can only be a group separator
)

// currencyPrefixes are stripped when they lead an amount, on either side of its
// sign. They are unambiguous because none of them can begin a number.
var currencyPrefixes = []string{"R$", "US$", "$", "€", "£", "¥"}

// signMarks is every character that can stand between the start of a value and
// its currency symbol: a sign, in the spellings numericNoise folds into a hyphen,
// or the opening parenthesis of a negative.
const signMarks = "(+-\u2212\u2012\u2010\u2011"

// sanitizeNumeric normalizes an amount's presentation without changing its
// value. It never decides a sign or a decimal mark; that stays with ParseAmount
// and the declared format. What precedes the symbol is kept, so "-R$ -1,00"
// still reaches ParseAmount with its two signs.
func sanitizeNumeric(raw string) string {
	s := strings.TrimSpace(raw)
	number := strings.TrimLeftFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(signMarks, r)
	})
	sign := s[:len(s)-len(number)]
	for _, prefix := range currencyPrefixes {
		if strings.HasPrefix(number, prefix) {
			number = strings.TrimSpace(number[len(prefix):])
			break
		}
	}
	return numericNoise.Replace(sign + number)
}

// errContradictsFormat is normalizeSeparators' verdict on a number that follows
// some other convention. ParseAmount turns it into an AmountFormatError, which
// quotes the value as the file wrote it.
var errContradictsFormat = errors.New("value contradicts the amount format")

// normalizeSeparators rewrites a value into plain "1234.56" form.
//
// It never drops a separator the convention does not explain: reading "150.00"
// under br by deleting the dot is how 150 becomes fifteen thousand.
func normalizeSeparators(s, format string) (string, error) {
	switch format {
	case "", FormatPlain:
		if looksNumeric(s) && (strings.Contains(s, ",") || strings.Count(s, ".") > 1) {
			return "", errContradictsFormat
		}
		if strings.Contains(s, ",") {
			// Refusing is the point: "1,500" could be 1500 or 1.5 depending on
			// the provider's locale, and only the source config knows which.
			return "", fmt.Errorf("%w: %q contains a comma; declare amount_format as br or us", ErrInvalidFormat, s)
		}
		return s, nil
	case FormatBR:
		// Brazilian convention: dot groups thousands, comma is the decimal mark.
		return ungroup(s, ".", ",")
	case FormatUS:
		// US convention: comma groups thousands, dot is the decimal mark.
		return ungroup(s, ",", ".")
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidFormat, format)
	}
}

// ungroup removes the thousands separator of a value whose grouping is exact: a
// first group of one to three digits, then groups of three, and none after the
// decimal mark. The integer part may also be ungrouped ("1500,00") or empty
// (",50").
func ungroup(s, group, mark string) (string, error) {
	if !looksNumeric(s) {
		// Scientific notation is a number, but not in this convention.
		if _, err := decimal.NewFromString(s); err == nil {
			return "", errContradictsFormat
		}
		return s, nil // not a number at all; ParseAmount says so
	}

	whole, frac, _ := strings.Cut(s, mark)
	if strings.ContainsAny(frac, ".,") {
		return "", errContradictsFormat
	}
	if groups := strings.Split(whole, group); len(groups) > 1 {
		if len(groups[0]) < 1 || len(groups[0]) > 3 {
			return "", errContradictsFormat
		}
		for _, g := range groups[1:] {
			if len(g) != 3 {
				return "", errContradictsFormat
			}
		}
		whole = strings.Join(groups, "")
	}
	return whole + "." + frac, nil
}

// looksNumeric reports whether s has a digit and nothing but digits and
// separators, whatever convention they follow.
func looksNumeric(s string) bool {
	return strings.ContainsAny(s, "0123456789") && strings.Trim(s, "0123456789.,") == ""
}

// FormatAmount renders minor units as a decimal string, for humans and for
// JSON. Money crosses the API boundary as a string precisely so no client
// runtime can round it.
func FormatAmount(minor *big.Int, precision int) string {
	if minor == nil {
		return "0"
	}
	return decimal.NewFromBigInt(minor, 0).
		Div(decimal.NewFromInt(int64(precision))).
		StringFixed(int32(decimalsForPrecision(precision)))
}

// DeriveExternalID builds a stable identity when the provider does not supply
// one.
//
// Bank statements frequently have no transaction id at all. Falling back to the
// record's own content means re-uploading the same file is still a no-op
// instead of doubling every row — which is the difference between an ingest
// that is retry-safe and one that corrupts the reconciliation on the second run.
func DeriveExternalID(reference string, amount *big.Int, occurredAt time.Time, description string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%s",
		reference, amount.String(), occurredAt.UTC().Format(time.RFC3339Nano), description)))
	return hex.EncodeToString(sum[:16])
}

// Sign returns -1, 0 or 1 for the amount.
func Sign(minor *big.Int) int {
	if minor == nil {
		return 0
	}
	return minor.Sign()
}

// StoredCandidate is one imported ledger entry, as the matcher will read it.
//
// It is not a transaction. A double-entry ledger carries accounts, batches, a hash
// chain and a lifecycle; the match needs five facts about an entry and nothing
// else. Modelling somebody else's ledger here would mean maintaining their product.
type StoredCandidate struct {
	ID          string
	ExternalID  string
	Amount      *big.Int
	Currency    string
	Precision   int
	OccurredAt  time.Time
	Reference   string
	Description string
	ImportLabel string

	// anonymousID is as in Record.
	anonymousID string
}
