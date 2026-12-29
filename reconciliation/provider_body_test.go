package reconciliation

import (
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// stubProvider answers every host from one local server, through a real transport so
// a compressed body is decompressed the way it is in production.
func stubProvider(t *testing.T, handler http.HandlerFunc) *HTTPProvider {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)
	transport := srv.Client().Transport.(*http.Transport).Clone()
	transport.TLSClientConfig.InsecureSkipVerify = true
	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}
	t.Cleanup(transport.CloseIdleConnections)
	return &HTTPProvider{Client: &http.Client{Transport: transport}}
}

func httpStatementSource() *Source {
	return &Source{ID: "src_http", Name: "erp", Kind: KindHTTP, Currency: "BRL", Precision: 100, Active: true,
		Config: SourceConfig{URL: "https://erp.example/statement", AllowedHosts: []string{"erp.example"}}}
}

// compressed answers with size bytes of JSON whitespace, a few kilobytes on the wire,
// followed by body.
func compressed(size int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		zw := gzip.NewWriter(w)
		chunk := strings.Repeat(" ", 1<<20)
		for written := 0; written < size; written += len(chunk) {
			if _, err := io.WriteString(zw, chunk); err != nil {
				return
			}
		}
		_, _ = io.WriteString(zw, body)
		_ = zw.Close()
	}
}

// TestProviderResponsesAreBounded: the size that matters is the one in memory, which a
// few compressed kilobytes can make as large as the sender likes.
func TestProviderResponsesAreBounded(t *testing.T) {
	provider := func(kind string) *Source {
		return &Source{ID: "src_" + kind, Name: kind, Kind: kind, Currency: "BRL", Precision: 100, Active: true,
			Config: SourceConfig{Headers: map[string]string{"Authorization": "Bearer t", "access_token": "t"}}}
	}
	for name, tc := range map[string]struct {
		src  *Source
		body string
	}{
		"http":        {httpStatementSource(), `[{"external_id":"1","amount":"1.00","date":"2026-01-05"}]`},
		"abacatepay":  {provider(KindAbacatePay), `{"data":[],"success":true,"pagination":{"hasMore":false}}`},
		"stripe":      {provider(KindStripe), `{"data":[],"has_more":false}`},
		"mercadopago": {provider(KindMercadoPago), `{"results":[],"paging":{"total":0}}`},
		"pagarme":     {provider(KindPagarMe), `{"data":[],"paging":{}}`},
		"asaas":       {provider(KindAsaas), `{"data":[],"hasMore":false}`},
	} {
		t.Run(name, func(t *testing.T) {
			now := time.Date(2026, 1, 6, 0, 0, 0, 0, time.UTC)
			p := stubProvider(t, compressed(1<<20, tc.body))
			if _, _, err := p.Fetch(t.Context(), tc.src, now.AddDate(0, 0, -1), now); err != nil {
				t.Fatalf("a 1 MB answer must be read: %v", err)
			}
			p = stubProvider(t, compressed(maxProviderBodyBytes, tc.body))
			_, _, err := p.Fetch(t.Context(), tc.src, now.AddDate(0, 0, -1), now)
			if !errors.Is(err, ErrTooManyRecords) || !strings.Contains(err.Error(), "exceeds") {
				t.Fatalf("error = %v, want the size limit", err)
			}
		})
	}
}
