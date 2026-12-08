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

package reconciliation

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
)

// signBody computes the signature the provider sends, exactly as their
// documentation describes: HMAC-SHA256 over the raw body with the public key,
// base64.
func signBody(body []byte) string {
	mac := hmac.New(sha256.New, []byte(AbacatePayPublicKey))
	mac.Write(body)
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// delivery builds a request as the provider sends it: a body, a secret and a
// signature over that exact body.
func delivery(body []byte, secret string) WebhookRequest {
	return WebhookRequest{
		Body:         body,
		SecretHeader: secret,
		Signature:    signBody(body),
	}
}

// webhookBody is a delivery envelope as the provider documents it.
func webhookBody(id, event string) []byte {
	return []byte(`{"id":"` + id + `","event":"` + event + `","apiVersion":2,
		"devMode":false,"data":{"checkout":{"id":"bill_1"},"amount":10000}}`)
}

// TestVerifyWebhookSecretAcceptsHeaderAndQuery covers both places the provider
// sends the secret. Refusing a delivery because it arrived in the query instead of
// the header would be a lost event that nobody sees.
func TestVerifyWebhookSecretAcceptsHeaderAndQuery(t *testing.T) {
	const secret = "f72179170ec5a0c845c0fcd18457e241006d09363b2d2a7d296d7bffbcd027c4"

	if err := VerifyWebhookSecret(secret, secret, ""); err != nil {
		t.Fatalf("header: %v", err)
	}
	if err := VerifyWebhookSecret(secret, "", secret); err != nil {
		t.Fatalf("query: %v", err)
	}
	if err := VerifyWebhookSecret(secret, "  "+secret+"  ", ""); err != nil {
		t.Fatalf("surrounding whitespace must not fail the comparison: %v", err)
	}
}

// TestVerifyWebhookSecretRejectsMismatch covers the obvious case, and the one that
// matters: a prefix of the real secret must not pass.
func TestVerifyWebhookSecretRejectsMismatch(t *testing.T) {
	const secret = "f72179170ec5a0c845c0fcd18457e241006d09363b2d2a7d296d7bffbcd027c4"

	for name, presented := range map[string]string{
		"errado":    "outro-valor-qualquer",
		"prefixo":   secret[:32],
		"sufixo":    secret[16:],
		"vazio":     "",
		"maiusculo": strings.ToUpper(secret),
	} {
		if err := VerifyWebhookSecret(secret, presented, ""); !errors.Is(err, ErrWebhookUnauthorized) {
			t.Fatalf("%s: err = %v, want ErrWebhookUnauthorized", name, err)
		}
	}
}

// TestVerifyWebhookSecretFailsClosedWithoutConfiguration is the property that keeps
// an unconfigured deployment from being a public reconciliation trigger.
func TestVerifyWebhookSecretFailsClosedWithoutConfiguration(t *testing.T) {
	for _, configured := range []string{"", "   "} {
		if err := VerifyWebhookSecret(configured, "qualquer", ""); !errors.Is(err, ErrWebhookNotConfigured) {
			t.Fatalf("configured %q: err = %v, want ErrWebhookNotConfigured", configured, err)
		}
	}
}

// TestParseWebhookEventRequiresIdentity is what makes deduplication possible: an
// event with no id cannot be told apart from a retry of itself.
func TestParseWebhookEventRequiresIdentity(t *testing.T) {
	ev, err := ParseWebhookEvent(webhookBody("log_1", "checkout.completed"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if ev.ID != "log_1" || ev.Event != "checkout.completed" || ev.APIVersion != 2 {
		t.Fatalf("envelope = %+v", ev)
	}
	if string(ev.Data) == "" {
		t.Fatalf("data was dropped")
	}

	for name, body := range map[string]string{
		"sem id":      `{"event":"checkout.completed","data":{}}`,
		"id vazio":    `{"id":"  ","event":"checkout.completed","data":{}}`,
		"sem evento":  `{"id":"log_1","data":{}}`,
		"corpo vazio": ``,
		"nao e json":  `not json`,
	} {
		if _, err := ParseWebhookEvent([]byte(body)); !errors.Is(err, ErrInvalidWebhook) {
			t.Fatalf("%s: err = %v, want ErrInvalidWebhook", name, err)
		}
	}
}

// TestParseWebhookEventIgnoresUnknownFields is the provider's own instruction: do
// not validate the whole payload with a rigid schema, because fields get added.
func TestParseWebhookEventIgnoresUnknownFields(t *testing.T) {
	body := `{"id":"log_2","event":"checkout.completed","apiVersion":2,
		"campoNovo":"qualquer coisa","data":{"mais":{"fundo":true}}}`
	if _, err := ParseWebhookEvent([]byte(body)); err != nil {
		t.Fatalf("a new provider field broke the receiver: %v", err)
	}
}

// TestHandleWebhookTriggersOncePerEvent is the core behaviour: the first delivery
// asks for a pull, and the retries do not.
func TestHandleWebhookTriggersOncePerEvent(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()
	src := abacatePaySource()
	if err := store.SaveSource(ctx, src); err != nil {
		t.Fatalf("save: %v", err)
	}

	svc := &Service{Store: store, Now: func() time.Time { return day0 }}
	const secret = "segredo-de-teste"

	first, err := svc.HandleWebhook(ctx, src, delivery(webhookBody("log_1", "checkout.completed"), secret), secret)
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	if first.Duplicate || !first.TriggerPull {
		t.Fatalf("first = %+v, want a new event that triggers a pull", first)
	}

	// The same id again: a retry.
	second, err := svc.HandleWebhook(ctx, src, delivery(webhookBody("log_1", "checkout.completed"), secret), secret)
	if err != nil {
		t.Fatalf("retry must not be an error: %v", err)
	}
	if !second.Duplicate || second.TriggerPull {
		t.Fatalf("retry = %+v, want a duplicate that triggers nothing", second)
	}

	// A different event with a different id is new again.
	third, err := svc.HandleWebhook(ctx, src, delivery(webhookBody("log_2", "checkout.completed"), secret), secret)
	if err != nil {
		t.Fatalf("third: %v", err)
	}
	if !third.TriggerPull {
		t.Fatalf("a new id must trigger a pull")
	}
}

// TestHandleWebhookDoesNotRecordARejectedDelivery keeps a stranger's traffic out of
// the table: otherwise an attacker could pre-register event ids and make the real
// deliveries look like duplicates.
func TestHandleWebhookDoesNotRecordARejectedDelivery(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()
	src := abacatePaySource()
	if err := store.SaveSource(ctx, src); err != nil {
		t.Fatalf("save: %v", err)
	}

	svc := &Service{Store: store, Now: func() time.Time { return day0 }}
	const secret = "segredo-de-teste"

	_, err := svc.HandleWebhook(ctx, src, delivery(webhookBody("log_1", "checkout.completed"), "errado"), secret)
	if !errors.Is(err, ErrWebhookUnauthorized) {
		t.Fatalf("err = %v, want ErrWebhookUnauthorized", err)
	}

	// The legitimate delivery of the same id must still be treated as new.
	ok, err := svc.HandleWebhook(ctx, src, delivery(webhookBody("log_1", "checkout.completed"), secret), secret)
	if err != nil {
		t.Fatalf("legitimate: %v", err)
	}
	if ok.Duplicate {
		t.Fatalf("a rejected delivery consumed the event id")
	}
}

// TestHandleWebhookRefusesASourceThatCannotBePulled keeps a webhook on an upload
// source from looking like it worked.
func TestHandleWebhookRefusesASourceThatCannotBePulled(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()
	src := &Source{
		ID: "src_upload", Name: "Upload", Kind: KindFile,
		Currency: "BRL", Precision: 100, Active: true,
	}
	if err := store.SaveSource(ctx, src); err != nil {
		t.Fatalf("save: %v", err)
	}

	svc := &Service{Store: store, Now: func() time.Time { return day0 }}
	_, err := svc.HandleWebhook(ctx, src, delivery(webhookBody("log_1", "checkout.completed"), "s"), "s")
	if !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("err = %v, want ErrInvalidSource", err)
	}
}

// TestRecordWebhookEventRejectsAnEmptyID keeps the store from accepting a row that
// can never be deduplicated.
func TestRecordWebhookEventRejectsAnEmptyID(t *testing.T) {
	store := NewMemoryStore()
	_, err := store.RecordWebhookEvent(context.Background(), "  ", "src", "evt", day0)
	if !errors.Is(err, ErrInvalidWebhook) {
		t.Fatalf("err = %v, want ErrInvalidWebhook", err)
	}
}

// TestPruneWebhookEventsUsesTheRetentionWindow pins the cutoff: the store is asked
// to drop everything older than now minus the retention, and the retention lives in
// one place.
func TestPruneWebhookEventsUsesTheRetentionWindow(t *testing.T) {
	store := &pruneSpyStore{MemoryStore: NewMemoryStore()}
	now := time.Date(2026, 12, 7, 4, 0, 0, 0, time.UTC)
	svc := &Service{Store: store, Now: func() time.Time { return now }}

	if _, err := svc.PruneWebhookEvents(context.Background(), DefaultWebhookRetention); err != nil {
		t.Fatalf("prune: %v", err)
	}

	want := now.Add(-DefaultWebhookRetention)
	if !store.before.Equal(want) {
		t.Fatalf("cutoff = %s, want %s", store.before, want)
	}
}

// TestPruneWebhookEventsFallsBackToTheDefault keeps a zero retention from deleting
// everything, which is what "older than now" would mean.
func TestPruneWebhookEventsFallsBackToTheDefault(t *testing.T) {
	store := &pruneSpyStore{MemoryStore: NewMemoryStore()}
	now := time.Date(2026, 12, 7, 4, 0, 0, 0, time.UTC)
	svc := &Service{Store: store, Now: func() time.Time { return now }}

	for _, retention := range []time.Duration{0, -time.Hour} {
		store.before = time.Time{}
		if _, err := svc.PruneWebhookEvents(context.Background(), retention); err != nil {
			t.Fatalf("retention %s: %v", retention, err)
		}
		if !store.before.Equal(now.Add(-DefaultWebhookRetention)) {
			t.Fatalf("retention %s produced cutoff %s, want the default window",
				retention, store.before)
		}
	}
}

// pruneSpyStore records the cutoff it was asked to prune to.
type pruneSpyStore struct {
	*MemoryStore
	before time.Time
}

func (p *pruneSpyStore) PruneWebhookEvents(_ context.Context, before time.Time) (int64, error) {
	p.before = before
	return 0, nil
}

// TestVerifyAbacatePaySignatureAcceptsTheProvidersSignature pins the recipe: HMAC
// SHA-256 over the raw body with the published key, base64.
func TestVerifyAbacatePaySignatureAcceptsTheProvidersSignature(t *testing.T) {
	body := webhookBody("log_sig", "checkout.completed")
	if err := VerifyAbacatePaySignature(body, signBody(body)); err != nil {
		t.Fatalf("the provider's own signature was rejected: %v", err)
	}
}

// TestVerifyAbacatePaySignatureRejectsATamperedBody is the property the check
// exists for: the body changed on the way.
func TestVerifyAbacatePaySignatureRejectsATamperedBody(t *testing.T) {
	body := webhookBody("log_sig", "checkout.completed")
	signature := signBody(body)

	tampered := []byte(strings.Replace(string(body), `"amount":10000`, `"amount":90000`, 1))
	if err := VerifyAbacatePaySignature(tampered, signature); !errors.Is(err, ErrWebhookSignature) {
		t.Fatalf("err = %v, want ErrWebhookSignature", err)
	}
}

// TestVerifyAbacatePaySignatureRejectsAMissingHeader fails closed: accepting a
// delivery with no signature would make the check optional in practice.
func TestVerifyAbacatePaySignatureRejectsAMissingHeader(t *testing.T) {
	body := webhookBody("log_sig", "checkout.completed")
	for _, signature := range []string{"", "   "} {
		if err := VerifyAbacatePaySignature(body, signature); !errors.Is(err, ErrWebhookSignature) {
			t.Fatalf("signature %q: err = %v, want ErrWebhookSignature", signature, err)
		}
	}
}

// TestHandleWebhookNeedsBothProofs is the point of having two.
//
// The signing key is public, so a valid signature proves nothing about origin —
// anyone can produce one. The secret proves origin but says nothing about the body.
// A receiver that checked only one of them would be open to a different forgery.
func TestHandleWebhookNeedsBothProofs(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()
	src := abacatePaySource()
	if err := store.SaveSource(ctx, src); err != nil {
		t.Fatalf("save: %v", err)
	}
	svc := &Service{Store: store, Now: func() time.Time { return day0 }}
	const secret = "segredo-de-teste"
	body := webhookBody("log_both", "checkout.completed")

	t.Run("assinatura válida, segredo errado", func(t *testing.T) {
		req := WebhookRequest{Body: body, SecretHeader: "errado", Signature: signBody(body)}
		if _, err := svc.HandleWebhook(ctx, src, req, secret); !errors.Is(err, ErrWebhookUnauthorized) {
			t.Fatalf("err = %v, want ErrWebhookUnauthorized", err)
		}
	})

	t.Run("segredo válido, sem assinatura", func(t *testing.T) {
		req := WebhookRequest{Body: body, SecretHeader: secret}
		if _, err := svc.HandleWebhook(ctx, src, req, secret); !errors.Is(err, ErrWebhookSignature) {
			t.Fatalf("err = %v, want ErrWebhookSignature", err)
		}
	})

	t.Run("segredo válido, corpo alterado", func(t *testing.T) {
		req := WebhookRequest{Body: []byte(`{"id":"log_x","event":"x"}`), SecretHeader: secret,
			Signature: signBody(body)}
		if _, err := svc.HandleWebhook(ctx, src, req, secret); !errors.Is(err, ErrWebhookSignature) {
			t.Fatalf("err = %v, want ErrWebhookSignature", err)
		}
	})

	t.Run("os dois válidos", func(t *testing.T) {
		out, err := svc.HandleWebhook(ctx, src, delivery(body, secret), secret)
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if !out.TriggerPull {
			t.Fatalf("outcome = %+v, want a pull", out)
		}
	})
}
