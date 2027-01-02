package reconciliation

// The generic connector: any API that answers a GET with JSON.
//
// The danger of a generic connector is not that it fails, it is that it half works. An API
// that answers the first 50 of 300 records answers 200, and the other 250 become differences
// nobody can explain. So every rule here prefers an error to a partial statement: a page that
// repeats, a page that fails and a list that never ends all fail the whole pull.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/internal/netguard"
)

// How an API hands out its pages.
const (
	PageByNumber = "page"    // ?page=2
	PageByOffset = "offset"  // ?offset=100
	PageByCursor = "cursor"  // ?cursor=abc, with the next value in the answer
	PageByLastID = "last_id" // ?starting_after=tx_99, the identifier of the last record
	PageByLink   = "link"    // the answer carries the address of the next page
)

const (
	httpMaxPages   = 500
	httpMaxRecords = 100_000
	httpMaxBytes   = 64 << 20
	httpTries      = 3
	httpMaxWait    = 20 * time.Second
)

// PageConfig is how the next page is asked for.
type PageConfig struct {
	By string `json:"by"`
	// Param is the query parameter that changes from page to page. A link needs none.
	Param string `json:"param,omitempty"`
	// Start is the number of the first page. Most APIs count from 1, and some from 0.
	Start *int `json:"start,omitempty"`
	// SizeParam and Size ask for bigger pages.
	SizeParam string `json:"size_param,omitempty"`
	Size      int    `json:"size,omitempty"`
	// Next is the path of the next cursor or link in the answer, or of the identifier in the
	// last record. A link without it is read from the Link header.
	Next string `json:"next,omitempty"`
}

// PeriodConfig names the query parameters that limit an answer to some days.
type PeriodConfig struct {
	From string `json:"from"`
	To   string `json:"to,omitempty"`
	// Format is how the day is written: date (2027-01-31, the default), br (31/01/2027),
	// datetime (RFC 3339), unix or unix_ms.
	Format string `json:"format,omitempty"`
}

var periodFormats = map[string]func(time.Time) string{
	"":         func(t time.Time) string { return t.Format(time.DateOnly) },
	"date":     func(t time.Time) string { return t.Format(time.DateOnly) },
	"br":       func(t time.Time) string { return t.Format("02/01/2006") },
	"datetime": func(t time.Time) string { return t.Format(time.RFC3339) },
	"unix":     func(t time.Time) string { return strconv.FormatInt(t.Unix(), 10) },
	"unix_ms":  func(t time.Time) string { return strconv.FormatInt(t.UnixMilli(), 10) },
}

func (c SourceConfig) validatePull() error {
	if p := c.Pages; p != nil {
		switch p.By {
		case PageByNumber, PageByOffset, PageByCursor, PageByLastID:
			if strings.TrimSpace(p.Param) == "" {
				return fmt.Errorf("%w: pages by %s need the param that asks for the next one", ErrInvalidSource, p.By)
			}
			if p.Next == "" && (p.By == PageByCursor || p.By == PageByLastID) {
				return fmt.Errorf("%w: pages by %s need next, where the value is in the answer", ErrInvalidSource, p.By)
			}
		case PageByLink:
		default:
			return fmt.Errorf("%w: pages.by must be page, offset, cursor, last_id or link", ErrInvalidSource)
		}
		if p.Size < 0 || (p.Size > 0) != (p.SizeParam != "") {
			return fmt.Errorf("%w: pages.size and pages.size_param go together", ErrInvalidSource)
		}
	}
	if p := c.Period; p != nil {
		if strings.TrimSpace(p.From) == "" {
			return fmt.Errorf("%w: period needs from, the param of the first day", ErrInvalidSource)
		}
		if periodFormats[p.Format] == nil {
			return fmt.Errorf("%w: period.format must be date, br, datetime, unix or unix_ms", ErrInvalidSource)
		}
	}
	return nil
}

// httpPull is one pull of an http source.
type httpPull struct {
	src    *Source
	client *http.Client
	first  *url.URL
	bytes  int
}

// httpPage is one answer.
type httpPage struct {
	payload any
	items   []any
	link    string
	gone    bool // 404, which past the first page is how some APIs say there is no more
}

func (p *HTTPProvider) fetchHTTP(ctx context.Context, src *Source, from, to time.Time) ([]*Record, []error, error) {
	pull, err := p.newPull(src, from, to)
	if err != nil {
		return nil, nil, err
	}
	items, err := pull.all(ctx)
	if err != nil {
		return nil, nil, err
	}
	records, rowErrs := readItems(items, pull.options())
	return records, rowErrs, nil
}

func (h *httpPull) options() ParseOptions {
	return ParseOptions{SourceID: h.src.ID, Currency: h.src.Currency, Precision: h.src.Precision,
		AmountFormat: h.src.Config.AmountFormat, FieldMap: h.src.Config.FieldMap, Outgoing: h.src.Config.Outgoing}
}

func (p *HTTPProvider) newPull(src *Source, from, to time.Time) (*httpPull, error) {
	target, err := url.Parse(src.Config.URL)
	if err != nil {
		return nil, fmt.Errorf("parse url: %w", err)
	}
	if err := guardURL(target, src.Config.AllowedHosts); err != nil {
		return nil, err
	}
	query := target.Query()
	if period := src.Config.Period; period != nil {
		write := periodFormats[period.Format]
		first, last := dayOf(from), dayOf(to)
		if period.Format != "" && period.Format != "date" && period.Format != "br" {
			last = last.Add(24*time.Hour - time.Second)
		}
		query.Set(period.From, write(first))
		if period.To != "" {
			query.Set(period.To, write(last))
		}
	}
	if pages := src.Config.Pages; pages != nil {
		if pages.SizeParam != "" {
			query.Set(pages.SizeParam, strconv.Itoa(pages.Size))
		}
		switch pages.By {
		case PageByNumber:
			query.Set(pages.Param, strconv.Itoa(pages.start()))
		case PageByOffset:
			query.Set(pages.Param, "0")
		case PageByCursor, PageByLastID:
			query.Del(pages.Param)
		}
	}
	target.RawQuery = query.Encode()
	return &httpPull{src: src, client: p.httpClient(src), first: target}, nil
}

func (p *PageConfig) start() int {
	if p.Start == nil {
		return 1
	}
	return *p.Start
}

func (p *HTTPProvider) httpClient(src *Source) *http.Client {
	if p.Client != nil {
		return p.Client
	}
	timeout := time.Duration(src.Config.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	// The guard runs twice: on the URL the operator configured and on the address the
	// connection is actually made to, after DNS resolution. The second check is what stops a
	// public-looking name that resolves to loopback, and it re-runs on every redirect hop.
	return netguard.NewClient(netguard.Options{Timeout: timeout, AllowedHosts: src.Config.AllowedHosts, MaxRedirects: 3})
}

// all reads every page. It ends at an empty one and never at a short one: an API may cap the
// size it was asked for, and then every page is short.
func (h *httpPull) all(ctx context.Context) ([]any, error) {
	var items []any
	target, before := h.first, ""
	seen := map[string]bool{target.String(): true}
	for number := 0; number < httpMaxPages; number++ {
		page, err := h.page(ctx, target, number > 0)
		if err != nil {
			return nil, err
		}
		if page.gone || (len(page.items) == 0 && !h.byToken()) {
			return items, nil
		}
		// The same records again mean the API ignored the parameter. Going on would read them
		// for ever, and stopping would call the first page the whole statement.
		now := fingerprint(page.items)
		if number > 0 && len(page.items) > 0 && now == before {
			return nil, fmt.Errorf("%w: page %d of %s has the same records as the one before it, so %q is not how it is asked for",
				ErrInvalidSource, number+1, h.first.Host, h.src.Config.Pages.Param)
		}
		before = now
		items = append(items, page.items...)
		if len(items) > httpMaxRecords {
			return nil, fmt.Errorf("%w: %s has more than %d records in the period", ErrTooManyRecords, h.first.Host, httpMaxRecords)
		}
		next, err := h.next(target, page, number, len(items))
		if err != nil || next == nil {
			return items, err
		}
		if seen[next.String()] {
			return nil, fmt.Errorf("%w: %s sends page %d back to one already read", ErrInvalidSource, h.first.Host, number+1)
		}
		seen[next.String()] = true
		target = next
	}
	return nil, fmt.Errorf("%w: %s did not finish after %d pages", ErrTooManyRecords, h.first.Host, httpMaxPages)
}

// byToken says whether the answer itself tells if there is more.
func (h *httpPull) byToken() bool {
	pages := h.src.Config.Pages
	return pages != nil && (pages.By == PageByCursor || pages.By == PageByLink)
}

// next is the address of the page after this one, and nil after the last.
func (h *httpPull) next(now *url.URL, page *httpPage, number, read int) (*url.URL, error) {
	pages := h.src.Config.Pages
	if pages == nil {
		return nil, nil
	}
	value := ""
	switch pages.By {
	case PageByNumber:
		value = strconv.Itoa(pages.start() + number + 1)
	case PageByOffset:
		value = strconv.Itoa(read)
	case PageByLastID:
		last, _ := page.items[len(page.items)-1].(map[string]any)
		if value, _ = lookupJSON(last, pages.Next); value == "" {
			return nil, fmt.Errorf("%w: the last record has no %q to ask for the next page with", ErrInvalidSource, pages.Next)
		}
	case PageByCursor:
		body, _ := page.payload.(map[string]any)
		if value, _ = lookupJSON(body, pages.Next); value == "" || value == "false" {
			return nil, nil
		}
	case PageByLink:
		link := page.link
		if pages.Next != "" {
			body, _ := page.payload.(map[string]any)
			link, _ = lookupJSON(body, pages.Next)
		}
		if link == "" {
			return nil, nil
		}
		next, err := now.Parse(link)
		if err != nil {
			return nil, fmt.Errorf("%w: the next page is not an address: %q", ErrInvalidSource, link)
		}
		// The credential goes with the request, so the link may not choose who gets it.
		if origin(next.String()) != origin(h.first.String()) {
			return nil, fmt.Errorf("%w: the next page is on another host, %s", ErrInvalidSource, next.Host)
		}
		return next, guardURL(next, h.src.Config.AllowedHosts)
	}
	next := *now
	query := next.Query()
	query.Set(pages.Param, value)
	next.RawQuery = query.Encode()
	return &next, nil
}

// page asks for one page, and again when the API says to slow down or is briefly out.
func (h *httpPull) page(ctx context.Context, target *url.URL, later bool) (*httpPage, error) {
	method := strings.ToUpper(strings.TrimSpace(h.src.Config.Method))
	if method == "" {
		method = http.MethodGet
	}
	for try := 1; ; try++ {
		req, err := http.NewRequestWithContext(ctx, method, target.String(), nil)
		if err != nil {
			return nil, fmt.Errorf("build request: %w", err)
		}
		applyProviderHeaders(req, h.src)
		resp, err := h.client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("fetch %s: %w", target.Host, err)
		}
		if busy := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500; busy && try < httpTries {
			wait := retryAfter(resp.Header.Get("Retry-After"), try)
			drainProviderBody(resp)
			select {
			case <-ctx.Done():
				return nil, fmt.Errorf("fetch %s: %w", target.Host, ctx.Err())
			case <-time.After(wait):
			}
			continue
		}
		if later && resp.StatusCode == http.StatusNotFound {
			drainProviderBody(resp)
			return &httpPage{gone: true}, nil
		}
		if err := checkProviderStatus(resp); err != nil {
			return nil, fmt.Errorf("fetch %s: %w", target.Host, err)
		}
		return h.read(resp, later)
	}
}

func (h *httpPull) read(resp *http.Response, later bool) (*httpPage, error) {
	defer func() { _ = resp.Body.Close() }()
	data, err := readProviderBody(h.first.Host, resp.Body)
	if err != nil {
		return nil, err
	}
	if h.bytes += len(data); h.bytes > httpMaxBytes {
		return nil, fmt.Errorf("%w: %s sent more than %d bytes", ErrTooManyRecords, h.first.Host, httpMaxBytes)
	}
	page := &httpPage{link: nextLink(resp.Header.Values("Link"))}
	if len(bytes.TrimSpace(data)) == 0 && (later || resp.StatusCode == http.StatusNoContent) {
		return page, nil
	}
	if page.payload, err = decodeJSON(data); err != nil {
		return nil, fmt.Errorf("%w: %s did not answer with JSON", ErrInvalidSource, h.first.Host)
	}
	if page.items, err = h.items(page.payload, later); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSource, err)
	}
	return page, nil
}

// items finds the records. A list that is null is an empty one, and past the first page so is
// one that is not there.
func (h *httpPull) items(payload any, later bool) ([]any, error) {
	path := h.src.Config.RecordsPath
	if payload == nil {
		return nil, nil
	}
	if body, ok := payload.(map[string]any); ok && path != "" {
		if value, found := lookupAny(body, path); (found && value == nil) || (!found && later) {
			return nil, nil
		}
	}
	return locateRecords(payload, path)
}

func fingerprint(value any) string {
	data, _ := json.Marshal(value)
	return string(data)
}

func retryAfter(header string, try int) time.Duration {
	if seconds, err := strconv.Atoi(strings.TrimSpace(header)); err == nil && seconds >= 0 {
		return min(time.Duration(seconds)*time.Second, httpMaxWait)
	}
	return time.Duration(try) * time.Second
}

var linkNext = regexp.MustCompile(`<([^>]+)>\s*;[^,]*\brel="?next"?`)

// nextLink reads the Link header of RFC 8288, which GitHub made common.
func nextLink(headers []string) string {
	if m := linkNext.FindStringSubmatch(strings.Join(headers, ", ")); m != nil {
		return m[1]
	}
	return ""
}

// guardURL refuses to fetch anything that is not an explicitly allowed public host.
//
// The allowlist is required rather than optional. A reconciliation source is a URL an operator
// types once and the server calls forever, which makes it a standing request from inside the
// network, exactly the shape of an SSRF bug.
func guardURL(target *url.URL, allowed []string) error {
	_, err := netguard.ValidateURL(target.String(), allowed, false)
	return err
}
