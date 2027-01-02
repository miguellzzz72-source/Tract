package reconciliation

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var pullFrom, pullTo = time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC), time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)

// shop is an API with total payments. rows gives some of them, as the API would.
type shop struct{ total int }

func (s shop) rows(from, size int) []map[string]any {
	out := []map[string]any{}
	for i := max(from, 0); i < min(from+size, s.total); i++ {
		out = append(out, map[string]any{"id": fmt.Sprintf("tx_%03d", i), "amount": fmt.Sprintf("%d.50", 10+i), "date": "2026-12-05"})
	}
	return out
}

func answer(w http.ResponseWriter, body any) { _ = json.NewEncoder(w).Encode(body) }

func number(r *http.Request, name string, fallback int) int {
	if n, err := strconv.Atoi(r.URL.Query().Get(name)); err == nil {
		return n
	}
	return fallback
}

func paged(path string, pages *PageConfig) *Source {
	src := httpStatementSource()
	src.Config.RecordsPath, src.Config.Pages = path, pages
	return src
}

func TestEveryPageIsRead(t *testing.T) {
	s, zero := shop{127}, 0
	for name, tc := range map[string]struct {
		pages   *PageConfig
		path    string
		handler http.HandlerFunc
	}{
		"by number": {&PageConfig{By: PageByNumber, Param: "page"}, "data", func(w http.ResponseWriter, r *http.Request) {
			answer(w, map[string]any{"data": s.rows((number(r, "page", 1)-1)*50, 50)})
		}},
		"by number from zero, and 404 at the end": {&PageConfig{By: PageByNumber, Param: "p", Start: &zero}, "", func(w http.ResponseWriter, r *http.Request) {
			rows := s.rows(number(r, "p", 0)*50, 50)
			if len(rows) == 0 {
				http.NotFound(w, r)
				return
			}
			answer(w, rows)
		}},
		"the API gives less than was asked": {&PageConfig{By: PageByOffset, Param: "offset", SizeParam: "limit", Size: 500}, "data.items", func(w http.ResponseWriter, r *http.Request) {
			answer(w, map[string]any{"data": map[string]any{"items": s.rows(number(r, "offset", 0), min(number(r, "limit", 10), 20))}})
		}},
		"by cursor, with null at the end": {&PageConfig{By: PageByCursor, Param: "cursor", Next: "meta.next"}, "data", func(w http.ResponseWriter, r *http.Request) {
			at := number(r, "cursor", 0)
			var next any
			if at+50 < s.total {
				next = strconv.Itoa(at + 50)
			}
			answer(w, map[string]any{"data": s.rows(at, 50), "meta": map[string]any{"next": next}})
		}},
		"by the last identifier": {&PageConfig{By: PageByLastID, Param: "starting_after", Next: "id"}, "data", func(w http.ResponseWriter, r *http.Request) {
			at, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Query().Get("starting_after"), "tx_"))
			if r.URL.Query().Has("starting_after") {
				at++
			}
			answer(w, map[string]any{"data": s.rows(at, 50)})
		}},
		"by link": {&PageConfig{By: PageByLink, Next: "links.next"}, "data", func(w http.ResponseWriter, r *http.Request) {
			at, links := number(r, "at", 0), map[string]any{}
			if at+50 < s.total {
				links["next"] = fmt.Sprintf("/statement?at=%d", at+50)
			}
			answer(w, map[string]any{"data": s.rows(at, 50), "links": links})
		}},
		"by the Link header": {&PageConfig{By: PageByLink}, "", func(w http.ResponseWriter, r *http.Request) {
			at := number(r, "at", 0)
			if at+50 < s.total {
				w.Header().Set("Link", fmt.Sprintf(`<https://erp.example/statement?at=0>; rel="first", <https://erp.example/statement?at=%d>; rel="next"`, at+50))
			}
			answer(w, s.rows(at, 50))
		}},
	} {
		t.Run(name, func(t *testing.T) {
			records, rowErrs, err := stubProvider(t, tc.handler).Fetch(context.Background(), paged(tc.path, tc.pages), pullFrom, pullTo)
			require.NoError(t, err)
			assert.Empty(t, rowErrs)
			ids := map[string]bool{}
			for _, r := range records {
				ids[r.ExternalID] = true
			}
			assert.Len(t, records, s.total)
			assert.Len(t, ids, s.total)
		})
	}
}

// Half a statement looks like a whole one. So whatever stops the reading fails the pull.
func TestAPullIsWholeOrFails(t *testing.T) {
	s := shop{127}
	byPage := &PageConfig{By: PageByNumber, Param: "page"}
	for name, tc := range map[string]struct {
		pages   *PageConfig
		handler http.HandlerFunc
		want    error
		says    string
	}{
		"the parameter is ignored": {byPage, func(w http.ResponseWriter, _ *http.Request) { answer(w, s.rows(0, 50)) }, ErrInvalidSource, "same records"},
		"the second page fails": {byPage, func(w http.ResponseWriter, r *http.Request) {
			if number(r, "page", 1) > 1 {
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			answer(w, s.rows(0, 50))
		}, ErrProviderUnreachable, "500"},
		"the key expires half way": {byPage, func(w http.ResponseWriter, r *http.Request) {
			if number(r, "page", 1) > 1 {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			answer(w, s.rows(0, 50))
		}, ErrProviderRejected, "401"},
		"the next page is on another host": {&PageConfig{By: PageByLink}, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Link", `<https://evil.example/x>; rel="next"`)
			answer(w, s.rows(0, 50))
		}, ErrInvalidSource, "another host"},
		"the cursor goes round": {&PageConfig{By: PageByCursor, Param: "c", Next: "next"}, func(w http.ResponseWriter, r *http.Request) {
			answer(w, map[string]any{"next": strconv.Itoa((number(r, "c", 0) + 1) % 2), "x": []any{}})
		}, ErrInvalidSource, "already read"},
		"it is not JSON": {nil, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>Login</html>")) }, ErrInvalidSource, "JSON"},
	} {
		t.Run(name, func(t *testing.T) {
			src := paged("", tc.pages)
			if name == "the cursor goes round" {
				src.Config.RecordsPath = "x"
			}
			records, _, err := stubProvider(t, tc.handler).Fetch(context.Background(), src, pullFrom, pullTo)
			require.ErrorIs(t, err, tc.want)
			assert.Contains(t, err.Error(), tc.says)
			assert.Empty(t, records)
		})
	}
}

func TestAPullAsksForItsDays(t *testing.T) {
	for format, want := range map[string][2]string{
		"": {"2026-12-01", "2026-12-08"}, "br": {"01/12/2026", "08/12/2026"},
		"datetime": {"2026-12-01T00:00:00Z", "2026-12-08T23:59:59Z"}, "unix": {"1796083200", "1796774399"},
	} {
		var got [2]string
		provider := stubProvider(t, func(w http.ResponseWriter, r *http.Request) {
			got = [2]string{r.URL.Query().Get("de"), r.URL.Query().Get("ate")}
			assert.Equal(t, "pago", r.URL.Query().Get("status"), "what was in the address stays")
			answer(w, nil)
		})
		src := httpStatementSource()
		src.Config.URL += "?status=pago&de=2020-01-01"
		src.Config.Period = &PeriodConfig{From: "de", To: "ate", Format: format}
		records, _, err := provider.Fetch(context.Background(), src, pullFrom, pullTo)
		require.NoError(t, err)
		assert.Empty(t, records, "null is an empty list")
		assert.Equal(t, want, got, format)
	}
}

func TestCentsAndKindsThatTakeMoneyOut(t *testing.T) {
	src := httpStatementSource()
	src.Config.AmountFormat, src.Config.Outgoing = FormatMinor, []string{"REFUND", "fee"}
	src.Config.FieldMap = map[string]string{FieldDirection: "kind"}
	records, rowErrs, err := stubProvider(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"id":1,"amount":12990,"date":"2026-12-05","kind":"sale"},{"id":2,"amount":"500","date":1796083200,"kind":"refund"},
			{"id":3,"amount":37.00,"date":"2026-12-05","kind":"fee"},{"id":4,"amount":12.5,"date":"2026-12-05","kind":"sale"}]`))
	}).Fetch(context.Background(), src, pullFrom, pullTo)
	require.NoError(t, err)
	var got []string
	for _, r := range records {
		got = append(got, FormatAmount(r.Amount, 100))
	}
	assert.Equal(t, []string{"129.90", "-5.00", "-0.37"}, got)
	require.Len(t, rowErrs, 1, "12.5 is not cents")
	require.Error(t, amountFormatConflict(rowErrs), "and that puts the others in doubt")
}

func TestTheConfigurationOfAPullIsChecked(t *testing.T) {
	for _, c := range []SourceConfig{
		{Pages: &PageConfig{By: "scroll"}}, {Pages: &PageConfig{By: PageByNumber}}, {Pages: &PageConfig{By: PageByCursor, Param: "c"}},
		{Pages: &PageConfig{By: PageByNumber, Param: "p", Size: 10}}, {Period: &PeriodConfig{To: "ate"}}, {Period: &PeriodConfig{From: "de", Format: "iso"}},
	} {
		src := httpStatementSource()
		src.Config.Pages, src.Config.Period = c.Pages, c.Period
		assert.ErrorIs(t, src.Validate(), ErrInvalidSource, "%+v %+v", c.Pages, c.Period)
	}
}
