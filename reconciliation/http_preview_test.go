package reconciliation

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func preview(t *testing.T, address string, detect bool, handler http.HandlerFunc, set ...func(*SourceConfig)) (*Preview, error) {
	t.Helper()
	src := &Source{Name: "x", Kind: KindHTTP, Currency: "BRL", Precision: 100, Config: SourceConfig{URL: address, Headers: map[string]string{"Authorization": "Bearer segredo"}}}
	for _, f := range set {
		f(&src.Config)
	}
	svc := &Service{Store: NewMemoryStore(), HTTP: stubProvider(t, handler), HideErrorDetail: true}
	return svc.PreviewHTTP(context.Background(), PreviewRequest{Source: src, Detect: detect})
}

// Each of these is the shape of a kind of API, and nothing but the address is given.
func TestAnAPIIsRecognised(t *testing.T) {
	t.Run("in English, in cents, with a cursor", func(t *testing.T) {
		got, err := preview(t, "https://api.pay.example/v1/transactions?created_from=2026-12-01&created_to=2026-12-31&limit=50", true, func(w http.ResponseWriter, r *http.Request) {
			at := number(r, "page_token", 0)
			if r.URL.Query().Has("cursor") || r.URL.Query().Has("starting_after") {
				http.Error(w, "unknown parameter", http.StatusBadRequest)
				return
			}
			assert.NotEqual(t, "2026-12-01", r.URL.Query().Get("created_from"), "the days are those of a pull")
			rows := []any{}
			for i := at; i < min(at+50, 70); i++ {
				kind := []string{"payment", "refund", "fee"}[i%3]
				rows = append(rows, map[string]any{"id": fmt.Sprint("tx", i), "amount": 1000 + i, "type": kind, "createdAt": "2026-12-01T10:00:00Z",
					"paidAt": "2026-12-02T10:00:00Z", "customer": map[string]any{"id": fmt.Sprint("c", i), "name": "Ana"}, "externalReference": fmt.Sprint("PED-", i)})
			}
			answer(w, map[string]any{"data": rows, "paging": map[string]any{"nextPageToken": fmt.Sprint(at + 50), "total": 70}, "warnings": []any{}})
		})
		require.NoError(t, err)
		c := got.Config
		assert.Equal(t, "data", c.RecordsPath)
		assert.Equal(t, map[string]string{FieldExternalID: "id", FieldAmount: "amount", FieldDate: "paidAt", FieldReference: "externalReference",
			FieldDescription: "customer.name", FieldDirection: "type"}, c.FieldMap)
		assert.Equal(t, FormatMinor, c.AmountFormat)
		assert.True(t, got.AskCents, "1000 may be ten or a thousand")
		assert.Equal(t, []string{"fee", "refund"}, c.Outgoing)
		assert.Equal(t, &PeriodConfig{From: "created_from", To: "created_to", Format: "date"}, c.Period)
		assert.Equal(t, &PageConfig{By: PageByCursor, Param: "page_token", Next: "paging.nextPageToken"}, c.Pages)
		require.NotNil(t, got.Second)
		assert.Equal(t, 20, *got.Second)
		assert.Equal(t, 50, got.Count)
		require.Len(t, got.Records, previewRecords)
		assert.Equal(t, "-10.01", FormatAmount(got.Records[1].Amount, 100))
		assert.Equal(t, SecretMask, c.Headers["Authorization"])
	})
	t.Run("in Portuguese, with commas, counting from zero", func(t *testing.T) {
		got, err := preview(t, "https://erp.example/lancamentos", true, func(w http.ResponseWriter, r *http.Request) {
			rows := []any{}
			for i := number(r, "pagina", number(r, "page", 0)) * 20; i < 45 && len(rows) < 20; i++ {
				rows = append(rows, map[string]any{"codigo": i, "valor": fmt.Sprintf("1.%03d,90", i), "data_pagamento": "05/12/2026", "tipo": "C", "historico": "Venda"})
			}
			answer(w, map[string]any{"resultado": map[string]any{"lancamentos": rows}})
		})
		require.NoError(t, err)
		zero := 0
		assert.Equal(t, "resultado.lancamentos", got.Config.RecordsPath)
		assert.Equal(t, FormatBR, got.Config.AmountFormat)
		assert.False(t, got.AskCents)
		assert.Empty(t, got.Config.Outgoing, "C and D are already understood")
		assert.Equal(t, &PageConfig{By: PageByNumber, Param: "page", Start: &zero}, got.Config.Pages)
		assert.Equal(t, "1000.90", FormatAmount(got.Records[0].Amount, 100))
	})
	t.Run("a short list asks for nothing else", func(t *testing.T) {
		asked := 0
		got, err := preview(t, "https://erp.example/x", true, func(w http.ResponseWriter, _ *http.Request) {
			asked++
			answer(w, []any{map[string]any{"valor": 10.5, "data": "2026-12-05"}, map[string]any{"valor": 10.5, "data": "2026-12-05"}})
		})
		require.NoError(t, err)
		assert.Equal(t, 1, asked)
		assert.False(t, got.MayHaveMore)
		assert.Nil(t, got.Config.Pages)
		assert.Equal(t, 1, got.RepeatedIDs, "nothing tells the two apart")
	})
	t.Run("the answer says how many there are, and calls the place skip", func(t *testing.T) {
		list := func(param string) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				answer(w, map[string]any{"carts": shop{38}.rows(number(r, param, 0), 7), "total": 38, "skip": number(r, param, 0), "limit": 7})
			}
		}
		got, err := preview(t, "https://erp.example/x", true, list("skip"))
		require.NoError(t, err)
		assert.Equal(t, &PageConfig{By: PageByOffset, Param: "skip"}, got.Config.Pages)
		assert.Zero(t, got.Total)
		got, err = preview(t, "https://erp.example/x", true, list("another_name"))
		require.NoError(t, err)
		assert.Nil(t, got.Config.Pages)
		assert.Equal(t, 38, got.Total)
		assert.True(t, got.MayHaveMore)
	})
	t.Run("a full page with no way to go on", func(t *testing.T) {
		got, err := preview(t, "https://erp.example/x", true, func(w http.ResponseWriter, _ *http.Request) { answer(w, shop{100}.rows(0, 50)) })
		require.NoError(t, err)
		assert.Nil(t, got.Config.Pages)
		assert.True(t, got.MayHaveMore)
	})
}

// The documentation shows what this file becomes.
func TestTheSampleAPIReadsAsDocumented(t *testing.T) {
	sample, err := os.ReadFile("../website/public/exemplo/pagamentos.json")
	require.NoError(t, err)
	got, err := preview(t, "https://tractledger.example/exemplo/pagamentos.json", true, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(sample) })
	require.NoError(t, err)
	assert.Equal(t, "data", got.Config.RecordsPath)
	assert.Equal(t, map[string]string{FieldAmount: "amount", FieldDate: "paid_at", FieldExternalID: "id", FieldReference: "order",
		FieldDescription: "description", FieldDirection: "type"}, got.Config.FieldMap)
	assert.Equal(t, []string{"fee", "refund"}, got.Config.Outgoing)
	assert.Equal(t, []any{FormatMinor, true, 27, false, 0, 0}, []any{got.Config.AmountFormat, got.AskCents, got.Count, got.MayHaveMore, got.RejectedCount, got.RepeatedIDs})
	assert.Equal(t, "PED-100", got.Records[0].Reference)
	assert.Equal(t, "241.22", FormatAmount(got.Records[0].Amount, 100))
}

func TestAPreviewSaysWhatIsWrong(t *testing.T) {
	ok := func(w http.ResponseWriter, _ *http.Request) { answer(w, shop{50}.rows(0, 50)) }
	for name, tc := range map[string]struct {
		address string
		handler http.HandlerFunc
		want    error
	}{
		"no address":        {"api", ok, ErrInvalidSource},
		"a key in the open": {"http://erp.example/x", ok, ErrInvalidSource},
		"this network":      {"https://127.0.0.1/x", ok, ErrInvalidSource},
		"the key is wrong":  {"https://erp.example/x", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(403) }, ErrProviderRejected},
		"the API is down": {"https://erp.example/x", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(503)
		}, ErrProviderUnreachable},
		"a page and not an API": {"https://erp.example/x", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) }, ErrInvalidSource},
		"no list":               {"https://erp.example/x", func(w http.ResponseWriter, _ *http.Request) { answer(w, map[string]any{"ok": true}) }, ErrInvalidSource},
		"the connection drops":  {"https://erp.example/x", func(w http.ResponseWriter, _ *http.Request) { panic(http.ErrAbortHandler) }, ErrProviderUnreachable},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := preview(t, tc.address, true, tc.handler)
			require.ErrorIs(t, err, tc.want)
			assert.NotContains(t, err.Error(), "segredo")
			assert.False(t, strings.Contains(err.Error(), "EOF"), "the network stays hidden")
		})
	}

	got, err := preview(t, "https://erp.example/x", false, ok, func(c *SourceConfig) { c.Pages = &PageConfig{By: PageByNumber, Param: "pg"} })
	require.NoError(t, err)
	assert.Equal(t, "same", got.Problem)
	assert.Empty(t, got.Config.FieldMap, "without detect nothing is filled in")
}
