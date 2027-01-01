package billing

import (
	"context"
	"crypto/ed25519"
	"errors"
	"net/http"
	"testing"
	"time"
)

type fakeProvider struct {
	name        string
	last        CheckoutRequest
	checkout    Checkout
	checkoutErr error
	event       ProviderEvent
	parseErr    error
}

func (f *fakeProvider) Name() string { return f.name }
func (f *fakeProvider) CreateCheckout(_ context.Context, req CheckoutRequest) (Checkout, error) {
	f.last = req
	return f.checkout, f.checkoutErr
}
func (f *fakeProvider) ParseWebhook(_ http.Header, _ []byte) (ProviderEvent, error) {
	return f.event, f.parseErr
}

func newTestService(t *testing.T, now *time.Time, providers ...Provider) (*Service, *MemoryStore, ed25519.PublicKey) {
	t.Helper()
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Provider{}
	for _, p := range providers {
		byName[p.Name()] = p
	}
	store := NewMemoryStore()
	svc := NewService(store, Config{
		SigningKey: priv,
		VerifyKey:  pub,
		Providers:  byName,
		Now:        func() time.Time { return *now },
	})
	return svc, store, pub
}

func TestServiceStartTrialOnce(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	svc, _, _ := newTestService(t, &now)
	ctx := context.Background()

	sub, ent, err := svc.StartTrial(ctx, "acct_1")
	if err != nil {
		t.Fatal(err)
	}
	if sub.Status != StatusTrialing || sub.PlanID != PlanPro || sub.Provider != "trial" || sub.TrialEndsAt == nil {
		t.Fatalf("trial subscription = %+v", sub)
	}
	if !sub.TrialEndsAt.Equal(now.AddDate(0, 0, TrialDays)) {
		t.Fatalf("trial end = %v", sub.TrialEndsAt)
	}
	if ent.Status != EffectiveTrialing || ent.PlanID != PlanPro || ent.CanStartTrial {
		t.Fatalf("trial entitlement = %+v", ent)
	}

	if _, _, err := svc.StartTrial(ctx, "acct_1"); !errors.Is(err, ErrTrialAlreadyUsed) {
		t.Fatalf("second trial err = %v, want ErrTrialAlreadyUsed", err)
	}

	now = now.AddDate(0, 0, TrialDays+1)
	expired, err := svc.Entitlement(ctx, "acct_1")
	if err != nil {
		t.Fatal(err)
	}
	if expired.PlanID != PlanFree || expired.Status != EffectiveExpired || expired.CanStartTrial {
		t.Fatalf("expired entitlement = %+v", expired)
	}
	if _, _, err := svc.StartTrial(ctx, "acct_1"); !errors.Is(err, ErrTrialAlreadyUsed) {
		t.Fatalf("trial after expiry err = %v, want ErrTrialAlreadyUsed", err)
	}
	if _, _, err := svc.StartTrial(ctx, "  "); !errors.Is(err, ErrOwnerRequired) {
		t.Fatalf("blank owner err = %v", err)
	}
}

func TestServiceCreateCheckout(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	fake := &fakeProvider{name: "paddle", checkout: Checkout{Provider: "paddle", URL: "https://pay.example/x", Reference: "txn_1"}}
	svc, _, _ := newTestService(t, &now, fake)
	ctx := context.Background()

	got, err := svc.CreateCheckout(ctx, "acct_1", "starter", "monthly", "https://tract.example/ok", Extras{}, Payer{})
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != "https://pay.example/x" {
		t.Fatalf("checkout = %+v", got)
	}
	if fake.last.OwnerID != "acct_1" || fake.last.PlanID != PlanStarter || fake.last.Interval != IntervalMonthly || fake.last.SuccessURL != "https://tract.example/ok" {
		t.Fatalf("request = %+v", fake.last)
	}

	for _, plan := range []string{"free", "enterprise", "nope"} {
		if _, err := svc.CreateCheckout(ctx, "acct_1", plan, "monthly", "", Extras{}, Payer{}); !errors.Is(err, ErrPlanUnavailable) {
			t.Errorf("plan %s err = %v, want ErrPlanUnavailable", plan, err)
		}
	}
	if _, err := svc.CreateCheckout(ctx, "acct_1", "pro", "weekly", "", Extras{}, Payer{}); !errors.Is(err, ErrInvalidRequest) {
		t.Errorf("weekly err = %v, want ErrInvalidRequest", err)
	}

	noProvider, _, _ := newTestService(t, &now)
	if _, err := noProvider.CreateCheckout(ctx, "acct_1", "pro", "monthly", "", Extras{}, Payer{}); !errors.Is(err, ErrProviderUnavailable) {
		t.Errorf("no provider err = %v", err)
	}
}

func TestServicePaddleWebhookActivatesAndIsIdempotent(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	secret := "pdl_ntfset_test"
	paddle := &PaddleClient{
		WebhookSecret: secret,
		Now:           func() time.Time { return now },
		Prices:        map[string]string{"starter:monthly": "pri_starter_month"},
	}
	svc, _, pub := newTestService(t, &now, paddle)
	ctx := context.Background()

	period1End := "2027-01-28T12:00:00Z"
	body := []byte(`{"event_id":"evt_1","event_type":"subscription.updated","data":{
		"id":"sub_1","status":"active",
		"custom_data":{"owner_id":"acct_1","plan_id":"starter","interval":"monthly"},
		"current_billing_period":{"starts_at":"2026-12-28T12:00:00Z","ends_at":"` + period1End + `"},
		"management_urls":{"view_subscription":"https://portal.example/sub_1"}}}`)

	res, err := svc.HandleWebhook(ctx, "paddle", signPaddle(secret, now.Unix(), body), body)
	if err != nil {
		t.Fatal(err)
	}
	if res.Duplicate || res.Ignored || res.Subscription == nil || res.Subscription.Status != StatusActive {
		t.Fatalf("result = %+v", res)
	}

	ent, err := svc.Entitlement(ctx, "acct_1")
	if err != nil {
		t.Fatal(err)
	}
	if ent.PlanID != PlanStarter || ent.Status != EffectiveActive || ent.CanStartTrial || ent.CurrentPeriodEnd == nil {
		t.Fatalf("entitlement after activation = %+v", ent)
	}
	if ent.CurrentPeriodEnd.Format(time.RFC3339) != period1End {
		t.Fatalf("period end = %v", ent.CurrentPeriodEnd)
	}

	// Same delivery again: acknowledged as duplicate, nothing changes.
	dup, err := svc.HandleWebhook(ctx, "paddle", signPaddle(secret, now.Unix(), body), body)
	if err != nil {
		t.Fatal(err)
	}
	if !dup.Duplicate {
		t.Fatalf("replay was not flagged as duplicate: %+v", dup)
	}

	// A newer renewal arrives, then Paddle retries the old event. The retry
	// must not roll the period back.
	body2 := []byte(`{"event_id":"evt_2","event_type":"subscription.updated","data":{
		"id":"sub_1","status":"active",
		"custom_data":{"owner_id":"acct_1","plan_id":"starter","interval":"monthly"},
		"current_billing_period":{"starts_at":"2027-01-28T12:00:00Z","ends_at":"2027-02-28T12:00:00Z"}}}`)
	if _, err := svc.HandleWebhook(ctx, "paddle", signPaddle(secret, now.Unix(), body2), body2); err != nil {
		t.Fatal(err)
	}
	late, err := svc.HandleWebhook(ctx, "paddle", signPaddle(secret, now.Unix(), body), body)
	if err != nil {
		t.Fatal(err)
	}
	if !late.Duplicate {
		t.Fatal("late retry was not flagged as duplicate")
	}
	sub, _ := svc.Subscription(ctx, "acct_1")
	if sub.CurrentPeriodEnd == nil || sub.CurrentPeriodEnd.Format(time.RFC3339) != "2027-02-28T12:00:00Z" {
		t.Fatalf("late retry rewrote the period: %+v", sub.CurrentPeriodEnd)
	}

	// The license comes with Pro.
	if _, _, err := svc.IssueLicense(ctx, "acct_1"); !errors.Is(err, ErrLicenseNotInPlan) {
		t.Fatalf("starter license err = %v", err)
	}
	pro := *sub
	pro.PlanID = PlanPro
	if err := svc.store.SaveSubscription(ctx, &pro); err != nil {
		t.Fatal(err)
	}

	// License issuance for the active period, verifiable with the public key.
	token, claims, err := svc.IssueLicense(ctx, "acct_1")
	if err != nil {
		t.Fatal(err)
	}
	if claims.PlanID != PlanPro || claims.IncludedLines != 50000 || claims.OwnerID != "acct_1" {
		t.Fatalf("license claims = %+v", claims)
	}
	wantExpiry := sub.CurrentPeriodEnd.Add(GraceWindow)
	if !claims.ExpiresAt.Equal(wantExpiry) {
		t.Fatalf("license expiry = %v, want %v", claims.ExpiresAt, wantExpiry)
	}
	if _, err := VerifyLicense(pub, token, now); err != nil {
		t.Fatalf("issued license does not verify: %v", err)
	}

	// Bad signature is rejected before touching anything.
	bad := signPaddle("other-secret", now.Unix(), body2)
	if _, err := svc.HandleWebhook(ctx, "paddle", bad, body2); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("bad signature err = %v", err)
	}
	if _, err := svc.HandleWebhook(ctx, "nope", bad, body2); !errors.Is(err, ErrUnknownProvider) {
		t.Fatalf("unknown provider err = %v", err)
	}
}

func TestServiceUsageAndLicenseGating(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	svc, _, _ := newTestService(t, &now)
	ctx := context.Background()

	u, err := svc.RecordUsage(ctx, "acct_1", 250)
	if err != nil {
		t.Fatal(err)
	}
	if u.Period != "2026-12" || u.Lines != 250 {
		t.Fatalf("usage = %+v", u)
	}
	if _, err := svc.RecordUsage(ctx, "acct_1", 100); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RecordUsage(ctx, "acct_1", 0); err != nil {
		t.Fatal(err)
	}
	current, history, err := svc.Usage(ctx, "acct_1", 12)
	if err != nil {
		t.Fatal(err)
	}
	if current.Lines != 350 || len(history) != 1 || history[0].Lines != 350 {
		t.Fatalf("current=%+v history=%+v", current, history)
	}
	ent, err := svc.Entitlement(ctx, "acct_1")
	if err != nil {
		t.Fatal(err)
	}
	if !ent.Blocked || ent.UsedLines != 350 || ent.BlockReason != BlockReasonQuotaExceeded {
		t.Fatalf("over-cap free entitlement = %+v", ent)
	}

	// Next month starts at zero and unblocks.
	now = time.Date(2027, 1, 1, 0, 0, 1, 0, time.UTC)
	ent, _ = svc.Entitlement(ctx, "acct_1")
	if ent.Blocked || ent.Period != "2027-01" || ent.UsedLines != 0 {
		t.Fatalf("new period entitlement = %+v", ent)
	}

	// Free accounts cannot be licensed.
	if _, _, err := svc.IssueLicense(ctx, "acct_2"); !errors.Is(err, ErrLicenseNotActive) {
		t.Fatalf("free license err = %v", err)
	}

	// A trial can be licensed until trial end.
	if _, _, err := svc.StartTrial(ctx, "acct_3"); err != nil {
		t.Fatal(err)
	}
	_, claims, err := svc.IssueLicense(ctx, "acct_3")
	if err != nil {
		t.Fatal(err)
	}
	if !claims.ExpiresAt.Equal(now.AddDate(0, 0, TrialDays)) {
		t.Fatalf("trial license expiry = %v", claims.ExpiresAt)
	}

	// Without a signing key the endpoint refuses honestly.
	noKey := NewService(NewMemoryStore(), Config{})
	if _, _, err := noKey.IssueLicense(ctx, "acct_3"); !errors.Is(err, ErrLicenseUnavailable) {
		t.Fatalf("no signing key err = %v", err)
	}
}

func TestServiceWebhookIgnoresUnroutableEvent(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	fake := &fakeProvider{name: "paddle", event: ProviderEvent{EventID: "evt_x", Type: "subscription.updated", Ignore: false, OwnerID: ""}}
	svc, _, _ := newTestService(t, &now, fake)
	res, err := svc.HandleWebhook(context.Background(), "paddle", http.Header{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Ignored || res.Duplicate {
		t.Fatalf("result = %+v", res)
	}
	// The same ignored event is remembered: the second delivery is a duplicate.
	again, err := svc.HandleWebhook(context.Background(), "paddle", http.Header{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Ignored || !again.Duplicate {
		t.Fatalf("second ignored delivery = %+v, want duplicate", again)
	}
}
