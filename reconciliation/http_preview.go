package reconciliation

// Trying an API before connecting it.
//
// A preview asks the API once or twice, shows what would become of the answer and stores
// nothing. What it suggests it has tried: a way to ask for the next page is only offered after
// the second page came back with other records.

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

const previewRecords = 5

// PreviewRequest is an http source that may still be missing everything but its address.
type PreviewRequest struct {
	Source *Source
	// Detect fills in what the configuration does not say. Without it the preview shows the
	// configuration as it is, which is how somebody checks a change they made.
	Detect bool
}

// Preview is what an API would bring.
type Preview struct {
	// Config is the one that was used, with the suggestions in it.
	Config SourceConfig `json:"config"`
	Lists  []ListFound  `json:"lists"`
	Fields []FieldFound `json:"fields"`
	Count  int          `json:"count"`
	// Records are the first lines as they would be stored, and Rejected the first that could
	// not be read.
	Records       []*Record      `json:"-"`
	RejectedCount int            `json:"rejected_count"`
	Rejected      []RejectedLine `json:"rejected"`
	// AskCents is true when no amount has a decimal, so only a person can say whether they
	// are cents.
	AskCents bool `json:"ask_cents"`
	// RepeatedIDs is how many records have the identifier of another, or nothing that tells
	// them apart when the API sends none. Only one of each would be stored.
	RepeatedIDs int `json:"repeated_ids"`
	// Second is how many records the next page has, and nil when there was no next page to
	// ask for. Problem says why it did not work.
	Second  *int   `json:"second_page"`
	Problem string `json:"second_page_problem,omitempty"`
	// MayHaveMore is true when nothing says how to ask for the rest and the count is one of
	// those APIs stop at.
	MayHaveMore bool `json:"may_have_more"`
	// Total is how many records the API says it has, when it says and there are more.
	Total int `json:"total,omitempty"`
}

// PreviewHTTP tries an http source and stores nothing.
func (s *Service) PreviewHTTP(ctx context.Context, req PreviewRequest) (*Preview, error) {
	src := *req.Source
	cfg := &src.Config
	target, err := url.Parse(strings.TrimSpace(cfg.URL))
	if err != nil || target.Host == "" {
		return nil, fmt.Errorf("%w: the address is not complete, as in https://api.example.com/payments", ErrInvalidSource)
	}
	if target.Scheme != "https" && len(cfg.Headers) > 0 {
		return nil, fmt.Errorf("%w: the address has to start with https, because the key goes with it", ErrInvalidSource)
	}
	cfg.URL = target.String()
	if len(cfg.AllowedHosts) == 0 {
		cfg.AllowedHosts = []string{target.Hostname()}
	}
	if req.Detect && cfg.Period == nil {
		cfg.Period = suggestPeriod(target.Query())
	}
	if err := src.Validate(); err != nil {
		return nil, err
	}
	provider := s.HTTP
	if provider == nil {
		provider = &HTTPProvider{}
	}
	to := s.now()
	from := to.AddDate(0, 0, -windowDays(cfg.WindowDays))
	pull, err := provider.newPull(&src, from, to)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSource, err)
	}
	// The list is looked for here, so an answer without one is described and not refused.
	path := cfg.RecordsPath
	cfg.RecordsPath = ""
	raw, err := pull.page(ctx, pull.first, false)
	if raw == nil || raw.payload == nil {
		if err == nil {
			err = fmt.Errorf("%w: the API answered with nothing", ErrInvalidSource)
		}
		return nil, s.previewError(err)
	}
	cfg.RecordsPath = path

	out := &Preview{Lists: listsIn(raw.payload), Fields: []FieldFound{}, Rejected: []RejectedLine{}}
	if out.Lists == nil {
		out.Lists = []ListFound{}
	}
	if req.Detect && path == "" && len(out.Lists) > 0 {
		cfg.RecordsPath = out.Lists[0].Path
	}
	first := &httpPage{payload: raw.payload, link: raw.link}
	if first.items, err = pull.items(raw.payload, false); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSource, err)
	}
	if len(out.Lists) == 0 && cfg.RecordsPath == "" {
		return nil, fmt.Errorf("%w: the answer has no list of records", ErrInvalidSource)
	}
	out.Count = len(first.items)
	if out.Count > 0 {
		out.Fields = fieldsIn(first.items)
		if req.Detect {
			out.suggest(cfg)
		}
		if f := out.field(cfg.FieldMap[FieldAmount]); f != nil {
			_, out.AskCents = suggestAmount(*f)
		}
		records, rowErrs := readItems(first.items, pull.options())
		ids := map[string]bool{}
		for _, r := range records {
			ids[r.ExternalID] = true
		}
		out.RepeatedIDs = len(records) - len(ids)
		out.Records = records[:min(len(records), previewRecords)]
		out.RejectedCount = len(rowErrs)
		if rows := rejectedLines(rowErrs); len(rows) > 0 {
			out.Rejected = rows[:min(len(rows), 3)]
		}
		if err := out.tryPages(ctx, pull, first, req.Detect); err != nil {
			return nil, s.previewError(err)
		}
	}
	out.Config = cfg.Redacted()
	return out, nil
}

// previewError tells a host that did not answer from an answer that does not fit.
func (s *Service) previewError(err error) error {
	if describesNetwork(err) {
		return fmt.Errorf("%w: %w", ErrProviderUnreachable, s.fetchError(err))
	}
	return err
}

func (p *Preview) field(path string) *FieldFound {
	if i := slices.IndexFunc(p.Fields, func(f FieldFound) bool { return f.Path == path }); i >= 0 {
		return &p.Fields[i]
	}
	return nil
}

// suggest fills in what the configuration does not say about the fields.
func (p *Preview) suggest(cfg *SourceConfig) {
	if len(cfg.FieldMap) == 0 {
		cfg.FieldMap = suggestFields(p.Fields)
	}
	amount, direction := p.field(cfg.FieldMap[FieldAmount]), p.field(cfg.FieldMap[FieldDirection])
	if amount != nil && cfg.AmountFormat == "" {
		cfg.AmountFormat, _ = suggestAmount(*amount)
	}
	if amount != nil && direction != nil && len(cfg.Outgoing) == 0 {
		cfg.Outgoing = suggestOutgoing(*direction, *amount)
	}
}

// tryPages asks for the second page. With detect and no configuration it tries the ways the
// answer hints at, and keeps the first that brings other records.
func (p *Preview) tryPages(ctx context.Context, pull *httpPull, first *httpPage, detect bool) error {
	cfg := &pull.src.Config
	if cfg.Pages != nil {
		count, problem, err := pull.second(ctx, first)
		if err != nil {
			return err
		}
		p.Second, p.Problem = count, problem
		return nil
	}
	if total := totalIn(first.payload); total > p.Count {
		p.Total = total
	}
	p.MayHaveMore = p.Total > 0 || p.Count >= 10 && (p.Count%10 == 0 || p.Count%25 == 0)
	if !detect {
		return nil
	}
	hinted := first.link != ""
	candidates := suggestPages(first.payload, first.link, pull.first.Query())
	for _, candidate := range candidates {
		if !p.MayHaveMore && !hinted && candidate.Next == "" && !pull.first.Query().Has(candidate.Param) {
			continue // Nothing says there is more, so the API is not asked at random.
		}
		cfg.Pages = &candidate
		count, _, err := pull.second(ctx, first)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil && count != nil && *count > 0 && pull.countsFrom(ctx, first) {
			p.Second, p.MayHaveMore, p.Total = count, false, 0
			return nil
		}
		cfg.Pages = nil
	}
	return nil
}

// second asks for the page after the first. The problem is the configuration's, and the error
// the connection's.
func (h *httpPull) second(ctx context.Context, first *httpPage) (count *int, problem string, err error) {
	next, err := h.next(h.first, first, 0, len(first.items))
	if errors.Is(err, ErrInvalidSource) {
		return nil, "missing", nil
	}
	if err != nil || next == nil {
		return nil, "", err
	}
	page, err := h.page(ctx, next, true)
	if err != nil {
		if describesNetwork(err) {
			return nil, "", err
		}
		return nil, "refused", nil
	}
	known, again := map[string]bool{}, 0
	for _, item := range first.items {
		known[fingerprint(item)] = true
	}
	for _, item := range page.items {
		if known[fingerprint(item)] {
			again++
		}
	}
	// One or two may move to the next page while a list grows. Half of it is the same page.
	if again > 0 && again*2 >= len(page.items) {
		return nil, "same", nil
	}
	n := len(page.items)
	return &n, "", nil
}

// countsFrom finds the number of the first page, when nobody said it. An API that counts from 0
// answers page=2 with its third page, and the second would never be read.
func (h *httpPull) countsFrom(ctx context.Context, first *httpPage) bool {
	pages := h.src.Config.Pages
	if pages.By != PageByNumber || pages.Start != nil {
		return true
	}
	for _, number := range []int{1, 0} {
		target := *h.first
		query := target.Query()
		query.Set(pages.Param, strconv.Itoa(number))
		target.RawQuery = query.Encode()
		page, err := h.page(ctx, &target, true)
		if err == nil && fingerprint(page.items) == fingerprint(first.items) {
			pages.Start = &number
			return true
		}
	}
	return false
}
