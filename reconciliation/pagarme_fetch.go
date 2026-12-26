package reconciliation

// Pagar.me pagination and the HTTP fetcher shared by payables and transfers.

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// fetchPagarMe walks paid payables and successful transfers for a window,
// deduplicating repeated records across pages.
func (p *HTTPProvider) fetchPagarMe(ctx context.Context, src *Source, from, to time.Time) ([]*Record, []error, error) {
	base, err := providerBaseURL("pagarme", p.PagarMeBaseURL, pagarMeDefaultBase)
	if err != nil {
		return nil, nil, err
	}
	f := &pagarMeFetcher{
		client: p.providerClient(src),
		src:    src,
		base:   base,
		opts: ParseOptions{
			SourceID:  src.ID,
			Currency:  src.Currency,
			Precision: src.Precision,
		},
		seenRecords: map[string]bool{},
	}
	if err := f.fetchPayables(ctx, from, to); err != nil {
		return nil, nil, err
	}
	if err := f.fetchTransfers(ctx, from, to); err != nil {
		return nil, nil, err
	}
	return f.records, f.rowErrs, nil
}

type pagarMeFetcher struct {
	client      *http.Client
	src         *Source
	base        string
	opts        ParseOptions
	pages       int
	seenRecords map[string]bool
	records     []*Record
	rowErrs     []error
}

func (f *pagarMeFetcher) fetchPayables(ctx context.Context, from, to time.Time) error {
	cursor := ""
	for {
		if f.pages >= pagarMeMaxPages {
			return fmt.Errorf("%w: pagar.me payables did not finish after %d pages",
				ErrTooManyRecords, pagarMeMaxPages)
		}
		target := PagarMePayablesURLAt(f.base, "paid", from, to, cursor)
		parsed, err := f.getPayablesPage(ctx, target)
		if err != nil {
			return err
		}
		f.pages++
		f.appendPage(parsed, from, to)
		if parsed.PageSize == 0 || parsed.Cursor == "" {
			return nil
		}
		if parsed.Cursor == cursor {
			return fmt.Errorf("%w: pagar.me payables cursor did not advance", ErrTooManyRecords)
		}
		cursor = parsed.Cursor
	}
}

func (f *pagarMeFetcher) fetchTransfers(ctx context.Context, from, to time.Time) error {
	cursor := ""
	for {
		if f.pages >= pagarMeMaxPages {
			return fmt.Errorf("%w: pagar.me transfers did not finish after %d pages",
				ErrTooManyRecords, pagarMeMaxPages)
		}
		target := PagarMeTransfersURLAt(f.base, "transferred", cursor)
		parsed, next, err := f.getTransfersPage(ctx, target)
		if err != nil {
			return err
		}
		if next == "" {
			next = parsed.Cursor
		}
		f.pages++
		f.appendPage(parsed, from, to)
		if parsed.PageSize == 0 || next == "" {
			return nil
		}
		if next == cursor {
			return fmt.Errorf("%w: pagar.me transfers cursor did not advance", ErrTooManyRecords)
		}
		cursor = next
	}
}

func (f *pagarMeFetcher) getPayablesPage(ctx context.Context, target string) (PagarMePage, error) {
	resp, err := f.do(ctx, target)
	if err != nil {
		return PagarMePage{}, err
	}
	parsed, perr := ParsePagarMePayables(resp.Body, f.opts)
	_ = resp.Body.Close()
	return parsed, perr
}

func (f *pagarMeFetcher) getTransfersPage(ctx context.Context, target string) (PagarMePage, string, error) {
	resp, err := f.do(ctx, target)
	if err != nil {
		return PagarMePage{}, "", err
	}
	next := strings.TrimSpace(resp.Header.Get("x-cursor-nextpage"))
	parsed, perr := ParsePagarMeTransfers(resp.Body, f.opts)
	_ = resp.Body.Close()
	return parsed, next, perr
}

func (f *pagarMeFetcher) do(ctx context.Context, target string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	applyProviderHeaders(req, f.src)
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: fetch %s: %w", ErrProviderUnreachable, pagarMeHost, err)
	}
	if err := checkProviderStatus(resp); err != nil {
		_ = resp.Body.Close()
		return nil, err
	}
	return resp, nil
}

func (f *pagarMeFetcher) appendPage(page PagarMePage, from, to time.Time) {
	f.rowErrs = append(f.rowErrs, page.RowErrs...)
	for _, rec := range page.Records {
		if rec == nil {
			continue
		}
		// The API date filters are calendar-day bounds; keep the exact half-open
		// window for both endpoints so a nearby day cannot leak in.
		if !from.IsZero() && rec.OccurredAt.Before(from) {
			continue
		}
		if !to.IsZero() && !rec.OccurredAt.Before(to) {
			continue
		}
		if f.seenRecords[rec.ExternalID] {
			continue
		}
		f.seenRecords[rec.ExternalID] = true
		f.records = append(f.records, rec)
	}
}
