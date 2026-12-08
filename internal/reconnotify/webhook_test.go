/*
Copyright 2024 Tract Finance Authors.
Copyright 2024-2026 Tract Finance Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package reconnotify

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/reconciliation"
)

// sampleNotice is a notice with one finding worth reporting.
func sampleNotice() *reconciliation.Notice {
	return &reconciliation.Notice{
		SourceID:      "src_abacate",
		SourceName:    "AbacatePay",
		RunID:         "run_1",
		Currency:      "BRL",
		Precision:     100,
		Records:       12,
		Matched:       10,
		Unmatched:     2,
		FindingsTotal: 1,
		FindingsOpen:  1,
		FindingsHigh:  1,
		NeedsInvestigation: []reconciliation.NoticeFinding{{
			ExceptionID: "exc_1",
			Kind:        reconciliation.ExcMissingInLedger,
			Severity:    reconciliation.SeverityHigh,
			Amount:      "400.00",
			Explanation: "linha DOC-9 de 400.00 sem lançamento no livro",
			Suggestion:  "lançar a entrada que falta",
		}},
		GeneratedAt: time.Date(2026, 12, 7, 6, 0, 0, 0, time.UTC),
	}
}

// TestWebhookPostsTheNoticeAsJSON checks the contract a receiver codes against:
// a stable event name and the notice as data, not as prose to be parsed.
func TestWebhookPostsTheNoticeAsJSON(t *testing.T) {
	var (
		gotBody    []byte
		gotContent string
		gotHeader  string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotContent = r.Header.Get("Content-Type")
		gotHeader = r.Header.Get("X-Assinatura")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	w := &Webhook{URL: srv.URL, Headers: map[string]string{"X-Assinatura": "segredo"}}
	if err := w.Notify(context.Background(), sampleNotice()); err != nil {
		t.Fatalf("notify: %v", err)
	}

	if gotContent != "application/json" {
		t.Fatalf("content-type = %q", gotContent)
	}
	if gotHeader != "segredo" {
		t.Fatalf("configured header was not sent: %q", gotHeader)
	}

	var payload struct {
		Event   string                 `json:"event"`
		Subject string                 `json:"subject"`
		Text    string                 `json:"text"`
		Notice  *reconciliation.Notice `json:"notice"`
	}
	if err := json.Unmarshal(gotBody, &payload); err != nil {
		t.Fatalf("payload is not JSON: %v\n%s", err, gotBody)
	}
	if payload.Event != "reconciliation.completed" {
		t.Fatalf("event = %q, want a stable name the receiver can route on", payload.Event)
	}
	if !strings.Contains(payload.Subject, "grave") {
		t.Fatalf("subject = %q", payload.Subject)
	}
	// The text is there for the channels that display a body, and it is the same
	// text Slack would get.
	if !strings.Contains(payload.Text, "exc_1") {
		t.Fatalf("text does not name the finding:\n%s", payload.Text)
	}
	if payload.Notice == nil || payload.Notice.RunID != "run_1" {
		t.Fatalf("notice = %+v, want it embedded", payload.Notice)
	}
	if payload.Notice.NeedsInvestigation[0].Amount != "400.00" {
		t.Fatalf("amount = %q, want the formatted value", payload.Notice.NeedsInvestigation[0].Amount)
	}
}

// TestWebhookReportsTheReceiversAnswer checks that a 400 from the client's own
// endpoint carries its body: "status 400" alone sends them to their logs.
func TestWebhookReportsTheReceiversAnswer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"erro":"campo notice desconhecido"}`)
	}))
	defer srv.Close()

	w := &Webhook{URL: srv.URL}
	err := w.Notify(context.Background(), sampleNotice())
	if err == nil {
		t.Fatalf("a 400 was reported as success")
	}
	if !strings.Contains(err.Error(), "400") || !strings.Contains(err.Error(), "desconhecido") {
		t.Fatalf("err = %v, want the status and the receiver's message", err)
	}
}

// TestWebhookWithoutURLRefuses checks the misconfiguration path.
func TestWebhookWithoutURLRefuses(t *testing.T) {
	w := &Webhook{}
	if err := w.Notify(context.Background(), sampleNotice()); err == nil {
		t.Fatalf("a webhook without a url must refuse")
	}
}

// TestWebhookIgnoresANilNotice keeps a defensive nil from panicking.
func TestWebhookIgnoresANilNotice(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		t.Errorf("a nil notice must not be posted")
	}))
	defer srv.Close()

	w := &Webhook{URL: srv.URL}
	if err := w.Notify(context.Background(), nil); err != nil {
		t.Fatalf("err = %v", err)
	}
}

// TestSlackSendsTextAndNotJSON is the difference between a message a person reads
// in passing and a wall of JSON nobody reads.
func TestSlackSendsTextAndNotJSON(t *testing.T) {
	var got map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	s := &Slack{WebhookURL: srv.URL}
	if err := s.Notify(context.Background(), sampleNotice()); err != nil {
		t.Fatalf("notify: %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("payload keys = %v, want only text", got)
	}
	text, ok := got["text"]
	if !ok {
		t.Fatalf("payload has no text field: %v", got)
	}
	if !strings.Contains(text, "AbacatePay") || !strings.Contains(text, "sem lançamento") {
		t.Fatalf("text = %q, want the source and the explanation", text)
	}
}

// TestFanoutSucceedsWhenAnyChannelDid is the property that matters in production: a
// client whose Slack channel was archived should still get the webhook.
func TestFanoutSucceedsWhenAnyChannelDid(t *testing.T) {
	ok := &stubNotifier{}
	broken := &stubNotifier{err: errors.New("canal arquivado")}

	f := &Fanout{Notifiers: []reconciliation.Notifier{broken, ok}}
	if err := f.Notify(context.Background(), sampleNotice()); err != nil {
		t.Fatalf("one working channel is enough: %v", err)
	}
	if ok.calls != 1 || broken.calls != 1 {
		t.Fatalf("calls = %d/%d, want both attempted", ok.calls, broken.calls)
	}
}

// TestFanoutFailsOnlyWhenEveryChannelDid checks the other side.
func TestFanoutFailsOnlyWhenEveryChannelDid(t *testing.T) {
	a := &stubNotifier{err: errors.New("fora do ar")}
	b := &stubNotifier{err: errors.New("também fora")}

	f := &Fanout{Notifiers: []reconciliation.Notifier{a, b}}
	err := f.Notify(context.Background(), sampleNotice())
	if err == nil {
		t.Fatalf("every channel failed and the fan-out reported success")
	}
	if !strings.Contains(err.Error(), "fora do ar") || !strings.Contains(err.Error(), "também fora") {
		t.Fatalf("err = %v, want both reasons", err)
	}
}

// TestFanoutWithoutChannelsIsNotAnError keeps an empty configuration from turning
// into a failure on every run.
func TestFanoutWithoutChannelsIsNotAnError(t *testing.T) {
	f := &Fanout{}
	if err := f.Notify(context.Background(), sampleNotice()); err != nil {
		t.Fatalf("err = %v", err)
	}
}

// stubNotifier records calls and returns a fixed error.
type stubNotifier struct {
	calls int
	err   error
}

func (s *stubNotifier) Notify(context.Context, *reconciliation.Notice) error {
	s.calls++
	return s.err
}
