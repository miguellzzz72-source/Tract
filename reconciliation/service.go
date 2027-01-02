package reconciliation

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// maxReportedErrors bounds what goes into Ingest.Error. A statement with 4000
// broken rows would otherwise write a megabyte into a status column; the
// operator needs the pattern, not every instance.
const maxReportedErrors = 5

// Service orchestrates ingestion against a Store.
//
// Every method records the ingest before doing any work. A parse that throws
// after reading half a file must still leave a row behind saying it happened —
// an ingest that fails invisibly is how a gap in the reconciliation goes
// unnoticed until close.
type Service struct {
	Store Store
	// HTTP is the pull connector. Injectable for tests.
	HTTP *HTTPProvider
	// Notifier delivers the result of a scheduled run. Nil means the deployment
	// does not notify, which is a valid configuration: the API is still there.
	Notifier Notifier
	// Announce tells the systems of the account what happened. Nil tells nobody.
	Announce func(ctx context.Context, event string, data any)
	// Balances is the account's own ledger, for the sources compared with one of its balances.
	Balances BalanceCandidateSource
	// ConnectTo is the balance that a source is compared with from its first pull on.
	ConnectTo string
	// HideErrorDetail is set for accounts: what they read about a failure must not
	// describe the network of the deployment. See ErrorDetail.
	HideErrorDetail bool
	// Now is injectable so tests are not time-dependent.
	Now func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// IngestFile parses an uploaded document (CSV, JSON, OFX, XLSX or XLS).
func (s *Service) IngestFile(ctx context.Context, src *Source, r io.Reader, format string) (*Ingest, error) {
	ing, err := s.begin(ctx, src, time.Time{}, time.Time{})
	if err != nil {
		return nil, err
	}

	var (
		records []*Record
		rowErrs []error
	)
	opts := s.options(src, ing.ID)
	opts.file = true
	switch strings.ToLower(format) {
	case "csv":
		records, rowErrs = ParseCSV(r, opts)
	case "json":
		records, rowErrs = ParseJSON(r, opts)
	case "ofx":
		records, rowErrs = ParseOFX(r, opts)
	case "xlsx":
		records, rowErrs = ParseXLSX(r, opts)
	case "xls":
		records, rowErrs = ParseXLS(r, opts)
	case "pdf":
		records, rowErrs = ParsePDF(r, opts)
		var refused *PDFError
		if len(rowErrs) == 1 && errors.As(rowErrs[0], &refused) {
			return s.fail(ctx, ing, refused)
		}
	default:
		return s.fail(ctx, ing, fmt.Errorf("%w: format must be csv, json, ofx, xlsx, xls or pdf", ErrInvalidSource))
	}
	return s.finish(ctx, ing, records, rowErrs)
}

// IngestPush stores records a provider posted to us.
func (s *Service) IngestPush(ctx context.Context, src *Source, payload []byte) (*Ingest, error) {
	ing, err := s.begin(ctx, src, time.Time{}, time.Time{})
	if err != nil {
		return nil, err
	}
	records, rowErrs := ParseJSON(strings.NewReader(string(payload)), s.options(src, ing.ID))
	return s.finish(ctx, ing, records, rowErrs)
}

// IngestHTTP pulls from the source's configured URL.
//
// The window is resolved here rather than left to the provider, because it is a
// property of the ingest and not of the connector: a pull covers the last
// WindowDays days up to today, and an ingest that names its own window in
// window_start/window_end is one an operator can check afterwards.
func (s *Service) IngestHTTP(ctx context.Context, src *Source) (*Ingest, error) {
	to := s.now()
	from := to.AddDate(0, 0, -windowDays(src.Config.WindowDays))

	ing, err := s.begin(ctx, src, from, to)
	if err != nil {
		return nil, err
	}

	provider := s.HTTP
	if provider == nil {
		provider = &HTTPProvider{}
	}

	records, rowErrs, err := provider.Fetch(ctx, src, from, to)
	if err != nil {
		return s.fail(ctx, ing, s.fetchError(err))
	}
	for _, rec := range records {
		rec.IngestID = ing.ID
	}
	ing, err = s.finish(ctx, ing, records, rowErrs)
	if err == nil {
		s.refreshOpenPayments(ctx, provider, src)
	}
	return ing, err
}

// windowDays is how far back one pull reaches, in days.
//
// One by default: yesterday and today, which is what a daily pull needs and what
// keeps a retry cheap. Zero is not "no window" here — a provider asked for zero
// days returns today, and a provider asked for nothing returns everything it has,
// which for a two-year-old account is a very expensive surprise.
func windowDays(configured int) int {
	if configured <= 0 {
		return 1
	}
	if configured > 90 {
		// A quarter is already a backfill, not a daily pull. Bounding it keeps one
		// request from turning into an unbounded crawl.
		return 90
	}
	return configured
}

func (s *Service) options(src *Source, ingestID string) ParseOptions {
	return ParseOptions{
		SourceID:     src.ID,
		IngestID:     ingestID,
		Currency:     src.Currency,
		Precision:    src.Precision,
		AmountFormat: src.Config.AmountFormat,
		FieldMap:     src.Config.FieldMap,
		RecordsPath:  src.Config.RecordsPath,
		Outgoing:     src.Config.Outgoing,
	}
}

// begin records the ingest in running state before any parsing happens.
func (s *Service) begin(ctx context.Context, src *Source, from, to time.Time) (*Ingest, error) {
	if err := src.Validate(); err != nil {
		return nil, err
	}
	ing := &Ingest{
		ID:          newID("ing_"),
		SourceID:    src.ID,
		Status:      IngestRunning,
		WindowStart: from,
		WindowEnd:   to,
		CreatedAt:   s.now(),
	}
	if err := s.Store.CreateIngest(ctx, ing); err != nil {
		return nil, err
	}
	return ing, nil
}

// finish stores what parsed, records what did not, and closes the ingest.
//
// One amount that contradicts the declared format fails the whole ingest: it says
// the format is wrong, which puts every other row in doubt too.
func (s *Service) finish(ctx context.Context, ing *Ingest, records []*Record, rowErrs []error) (*Ingest, error) {
	ing.RejectedCount, ing.Rejected = len(rowErrs), rejectedLines(rowErrs)
	if err := amountFormatConflict(rowErrs); err != nil {
		return s.fail(ctx, ing, err)
	}

	stored, skipped, err := s.Store.AppendRecords(ctx, records)
	if err != nil {
		return s.fail(ctx, ing, s.storeError(err))
	}

	// Nothing stored and nothing already known, yet rows were rejected: the
	// file's shape is wrong, not its contents. Calling that "completed with
	// warnings" would let a misconfigured column map look like a clean ingest
	// that simply found no transactions.
	if stored == 0 && skipped == 0 && len(rowErrs) > 0 {
		return s.fail(ctx, ing, fmt.Errorf("no usable records: %s", summarize(rowErrs)))
	}

	ing.RecordCount = stored
	ing.SkippedCount = skipped
	ing.Status = IngestCompleted
	if len(rowErrs) > 0 {
		// A partial ingest is not a failed one: the good rows are usable and
		// the operator needs to know exactly which ones were dropped.
		ing.Error = summarize(rowErrs)
	}
	finished := s.now()
	ing.FinishedAt = &finished

	if err := s.closeIngest(ctx, ing); err != nil {
		return nil, err
	}
	return ing, nil
}

// closeIngest writes the final state of an ingest. The context that ran out may be the
// very reason it ended, so the write does not depend on it: a row left "running" says
// that nobody knows what happened.
func (s *Service) closeIngest(ctx context.Context, ing *Ingest) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return s.Store.UpdateIngest(ctx, ing)
}

// fail closes the ingest in failed state. It returns the original error so the
// caller can report it, but only after the row says what happened.
func (s *Service) fail(ctx context.Context, ing *Ingest, cause error) (*Ingest, error) {
	ing.Status = IngestFailed
	ing.Error = cause.Error()
	finished := s.now()
	ing.FinishedAt = &finished
	if err := s.closeIngest(ctx, ing); err != nil && !errors.Is(err, ErrNoIngest) {
		// The status write failing is secondary; the caller's error is the one
		// that explains what went wrong.
		return ing, cause
	}
	return ing, cause
}

// summarize condenses row errors into something an operator can act on.
func summarize(errs []error) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d row(s) rejected: ", len(errs))
	for i, err := range errs {
		if i >= maxReportedErrors {
			fmt.Fprintf(&b, "; and %d more", len(errs)-i)
			break
		}
		if i > 0 {
			b.WriteString("; ")
		}
		b.WriteString(err.Error())
	}
	out := b.String()
	if len(out) > 900 {
		// The cut may land inside a character, and PostgreSQL refuses half of one.
		out = strings.ToValidUTF8(out[:900], "") + "..."
	}
	return out
}
