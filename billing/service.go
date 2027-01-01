package billing

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Config configures a Service. Every field has a safe zero value: no signing
// key means licenses cannot be issued, no providers means checkout answers
// "not configured", and empty default owner means "default".
type Config struct {
	DefaultOwner  string
	TrialPlanID   string
	TrialDays     int
	SignupEnabled bool
	SigningKey    ed25519.PrivateKey
	VerifyKey     ed25519.PublicKey
	Providers     map[string]Provider
	// Pix sells the plans straight to a key of the operator. It goes before the providers.
	Pix *PixReceiver
	// Remind sends a charge to who pays it. Nil sends nothing.
	Remind func(ctx context.Context, rec *Recurrence, charge Charge) error
	Now    func() time.Time
}

// WebhookResult reports what a provider delivery did.
type WebhookResult struct {
	Provider     string        `json:"provider"`
	EventType    string        `json:"event_type,omitempty"`
	Duplicate    bool          `json:"duplicate"`
	Ignored      bool          `json:"ignored"`
	Subscription *Subscription `json:"subscription,omitempty"`
}

// Service is the use-case layer over a Store and a set of payment providers.
type Service struct {
	store Store
	cfg   Config
}

// NewService builds a billing service.
func NewService(store Store, cfg Config) *Service {
	if store == nil {
		store = NewMemoryStore()
	}
	if strings.TrimSpace(cfg.DefaultOwner) == "" {
		cfg.DefaultOwner = "default"
	}
	if cfg.TrialDays <= 0 {
		cfg.TrialDays = TrialDays
	}
	if cfg.TrialPlanID == "" {
		cfg.TrialPlanID = DefaultTrialPlan
	}
	if _, ok := PlanByID(cfg.TrialPlanID); !ok {
		cfg.TrialPlanID = DefaultTrialPlan
	}
	if cfg.Providers == nil {
		cfg.Providers = map[string]Provider{}
	}
	return &Service{store: store, cfg: cfg}
}

func (s *Service) now() time.Time {
	if s.cfg.Now != nil {
		return s.cfg.Now().UTC()
	}
	return time.Now().UTC()
}

// Now returns the service clock (UTC). Callers that stamp sibling records, like
// the API key issued at signup, use it so both share one clock in tests.
func (s *Service) Now() time.Time { return s.now() }

// DefaultOwner is the account used for master-key traffic.
func (s *Service) DefaultOwner() string { return s.cfg.DefaultOwner }

// Plans returns the plan catalog.
func (s *Service) Plans() []Plan { return Catalog() }

// ProviderNames lists configured payment providers in stable order.
func (s *Service) ProviderNames() []string {
	out := make([]string, 0, len(s.cfg.Providers))
	for name := range s.cfg.Providers {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// HasSigningKey reports whether this deployment can issue license tokens.
func (s *Service) HasSigningKey() bool { return len(s.cfg.SigningKey) == ed25519.PrivateKeySize }

// SignWith sets the key that signs licences. Call it before serving.
func (s *Service) SignWith(key ed25519.PrivateKey) {
	s.cfg.SigningKey = key
	s.cfg.VerifyKey, _ = key.Public().(ed25519.PublicKey)
}

// LicensePublicKeyHex returns the configured verification key as hex, or "".
func (s *Service) LicensePublicKeyHex() string {
	if len(s.cfg.VerifyKey) != ed25519.PublicKeySize {
		return ""
	}
	return hex.EncodeToString(s.cfg.VerifyKey)
}

// Subscription returns the owner's subscription or nil.
func (s *Service) Subscription(ctx context.Context, ownerID string) (*Subscription, error) {
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		return nil, ErrOwnerRequired
	}
	return s.store.Subscription(ctx, ownerID)
}

// Entitlement resolves what the owner may do right now.
func (s *Service) Entitlement(ctx context.Context, ownerID string) (Entitlement, error) {
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		return Entitlement{}, ErrOwnerRequired
	}
	now := s.now()
	period := PeriodOf(now)
	sub, err := s.store.Subscription(ctx, ownerID)
	if err != nil {
		return Entitlement{}, err
	}
	usage, err := s.store.Usage(ctx, ownerID, period)
	if err != nil {
		return Entitlement{}, err
	}
	return s.stopUnpaid(ctx, resolveEntitlement(ownerID, sub, usage, now, s.cfg.TrialDays))
}

// StartTrial opens the one-time cardless trial. A second call, even after the
// trial expired or a subscription was canceled, returns ErrTrialAlreadyUsed:
// "once per account" has to survive a canceled row to mean anything.
func (s *Service) StartTrial(ctx context.Context, ownerID string) (*Subscription, Entitlement, error) {
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		return nil, Entitlement{}, ErrOwnerRequired
	}
	existing, err := s.store.Subscription(ctx, ownerID)
	if err != nil {
		return nil, Entitlement{}, err
	}
	if existing != nil {
		return nil, Entitlement{}, ErrTrialAlreadyUsed
	}
	now := s.now()
	ends := now.AddDate(0, 0, s.cfg.TrialDays)
	sub := &Subscription{
		OwnerID:            ownerID,
		SubscriptionID:     newSubscriptionID(),
		PlanID:             s.cfg.TrialPlanID,
		Interval:           IntervalMonthly,
		Status:             StatusTrialing,
		Provider:           "trial",
		TrialEndsAt:        &ends,
		CurrentPeriodStart: &now,
		CurrentPeriodEnd:   &ends,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if err := s.store.SaveSubscription(ctx, sub); err != nil {
		return nil, Entitlement{}, err
	}
	ent, err := s.Entitlement(ctx, ownerID)
	if err != nil {
		return nil, Entitlement{}, err
	}
	return sub, ent, nil
}

// CreateCheckout asks the configured provider for a hosted checkout for a
// self-serve paid plan, or starts charging for it by Pix. payer is only for the latter.
func (s *Service) CreateCheckout(ctx context.Context, ownerID, planID, interval, successURL string, extras Extras, payer Payer) (Checkout, error) {
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		return Checkout{}, ErrOwnerRequired
	}
	planID = strings.ToLower(strings.TrimSpace(planID))
	plan, ok := PlanByID(planID)
	if !ok || !plan.SelfServe || plan.MonthlyPriceCents <= 0 {
		return Checkout{}, fmt.Errorf("%w: %q", ErrPlanUnavailable, planID)
	}
	interval, err := NormalizeInterval(strings.ToLower(strings.TrimSpace(interval)))
	if err != nil {
		return Checkout{}, err
	}
	if err := extras.check(plan); err != nil {
		return Checkout{}, err
	}
	if s.cfg.Pix != nil {
		return s.subscribe(ctx, ownerID, plan, interval, extras, payer)
	}
	if extras != (Extras{}) {
		return Checkout{}, fmt.Errorf("%w: extras are sold by Pix only", ErrInvalidRequest)
	}
	provider := s.checkoutProvider()
	if provider == nil {
		return Checkout{}, ErrProviderUnavailable
	}
	return provider.CreateCheckout(ctx, CheckoutRequest{
		OwnerID:    ownerID,
		PlanID:     planID,
		Interval:   interval,
		SuccessURL: strings.TrimSpace(successURL),
	})
}

func (s *Service) checkoutProvider() Provider {
	if p, ok := s.cfg.Providers["paddle"]; ok {
		return p
	}
	if len(s.cfg.Providers) == 1 {
		for _, p := range s.cfg.Providers {
			return p
		}
	}
	return nil
}

// HandleWebhook verifies, deduplicates and applies one provider delivery.
func (s *Service) HandleWebhook(ctx context.Context, providerName string, header http.Header, body []byte) (WebhookResult, error) {
	providerName = strings.ToLower(strings.TrimSpace(providerName))
	provider, ok := s.cfg.Providers[providerName]
	if !ok {
		return WebhookResult{}, fmt.Errorf("%w: %q", ErrUnknownProvider, providerName)
	}
	ev, err := provider.ParseWebhook(header, body)
	if err != nil {
		return WebhookResult{}, err
	}
	res := WebhookResult{Provider: providerName, EventType: ev.Type}
	now := s.now()

	// A delivery we cannot route to an account is acknowledged and remembered
	// so the provider does not keep retrying it.
	if ev.Ignore || strings.TrimSpace(ev.OwnerID) == "" {
		res.Ignored = true
		if strings.TrimSpace(ev.EventID) != "" {
			isNew, recErr := s.store.RecordWebhookEvent(ctx, WebhookEvent{
				Provider: providerName, EventID: ev.EventID, EventType: ev.Type, ReceivedAt: now,
			})
			if recErr != nil {
				return WebhookResult{}, recErr
			}
			res.Duplicate = !isNew
		}
		return res, nil
	}
	if strings.TrimSpace(ev.EventID) == "" {
		return WebhookResult{}, ErrWebhookEventMismatch
	}

	// Build and validate the new state before consuming the event id: a bad
	// payload must fail visibly instead of being marked as processed.
	existing, err := s.store.Subscription(ctx, strings.TrimSpace(ev.OwnerID))
	if err != nil {
		return WebhookResult{}, err
	}
	sub, err := s.buildSubscription(providerName, ev, existing, now)
	if err != nil {
		return WebhookResult{}, err
	}

	isNew, err := s.store.RecordWebhookEvent(ctx, WebhookEvent{
		Provider: providerName, EventID: ev.EventID, EventType: ev.Type, ReceivedAt: now,
	})
	if err != nil {
		return WebhookResult{}, err
	}
	if !isNew {
		res.Duplicate = true
		res.Subscription = sub
		return res, nil
	}
	if err := s.store.SaveSubscription(ctx, sub); err != nil {
		return WebhookResult{}, err
	}
	res.Subscription = sub
	return res, nil
}

func (s *Service) buildSubscription(providerName string, ev ProviderEvent, existing *Subscription, now time.Time) (*Subscription, error) {
	ownerID := strings.TrimSpace(ev.OwnerID)
	planID := strings.ToLower(strings.TrimSpace(ev.PlanID))
	interval := strings.ToLower(strings.TrimSpace(ev.Interval))
	if (planID == "" || interval == "") && existing != nil {
		if planID == "" {
			planID = existing.PlanID
		}
		if interval == "" {
			interval = existing.Interval
		}
	}
	if _, ok := PlanByID(planID); !ok {
		return nil, fmt.Errorf("%w: unknown plan %q in webhook", ErrInvalidRequest, planID)
	}
	interval, err := NormalizeInterval(interval)
	if err != nil {
		return nil, err
	}
	switch ev.Status {
	case StatusActive, StatusTrialing, StatusPastDue, StatusPaused, StatusCanceled:
	default:
		return nil, fmt.Errorf("%w: unknown subscription status %q", ErrInvalidRequest, ev.Status)
	}

	sub := &Subscription{
		OwnerID:            ownerID,
		SubscriptionID:     newSubscriptionID(),
		PlanID:             planID,
		Interval:           interval,
		Status:             ev.Status,
		Provider:           providerName,
		ProviderRef:        strings.TrimSpace(ev.SubscriptionID),
		TrialEndsAt:        ev.trialEnd(),
		CurrentPeriodStart: ev.CurrentPeriodStart,
		CurrentPeriodEnd:   ev.CurrentPeriodEnd,
		CancelAtPeriodEnd:  ev.CancelAtPeriodEnd,
		ManageURL:          strings.TrimSpace(ev.ManageURL),
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if existing != nil {
		sub.SubscriptionID = existing.SubscriptionID
		if sub.SubscriptionID == "" {
			sub.SubscriptionID = newSubscriptionID()
		}
		sub.CreatedAt = existing.CreatedAt
		if sub.ProviderRef == "" {
			sub.ProviderRef = existing.ProviderRef
		}
		if sub.ManageURL == "" {
			sub.ManageURL = existing.ManageURL
		}
		if sub.TrialEndsAt == nil && ev.Status == StatusTrialing {
			sub.TrialEndsAt = existing.TrialEndsAt
		}
		if sub.CurrentPeriodStart == nil && ev.Status != StatusCanceled {
			sub.CurrentPeriodStart = existing.CurrentPeriodStart
		}
		if sub.CurrentPeriodEnd == nil && ev.Status != StatusCanceled {
			sub.CurrentPeriodEnd = existing.CurrentPeriodEnd
		}
		// A Paddle trial converted to paid arrives as status=active; the old
		// trial end is no longer part of the entitlement.
		if ev.Status == StatusActive {
			sub.TrialEndsAt = nil
		}
	}
	return sub, nil
}

// trialEnd returns the trial end an event itself carries: a trialing
// subscription's billing period end is its trial end.
func (ev ProviderEvent) trialEnd() *time.Time {
	if ev.Status != StatusTrialing {
		return nil
	}
	if ev.CurrentPeriodEnd != nil {
		t := ev.CurrentPeriodEnd.UTC()
		return &t
	}
	return nil
}

// RecordUsage adds accepted statement lines to the current period. It does not
// reject an over-quota write: the work already happened, and hiding it would
// make the usage number lie. The next request sees Blocked=true on a hard cap.
func (s *Service) RecordUsage(ctx context.Context, ownerID string, lines int64) (Usage, error) {
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		return Usage{}, ErrOwnerRequired
	}
	now := s.now()
	if lines <= 0 {
		return s.store.Usage(ctx, ownerID, PeriodOf(now))
	}
	// The lines are counted even when the plan cannot be read, and then nobody pays for them.
	ent, entErr := s.Entitlement(ctx, ownerID)
	var allowance Allowance
	if entErr == nil && ent.OverageAllowed {
		allowance = Allowance{Included: ent.IncludedLines, PerLineCents: ent.OveragePerLineCents}
	}
	usage, err := s.store.AddUsage(ctx, ownerID, PeriodOf(now), lines, allowance, now)
	return usage, errors.Join(entErr, err)
}

// stopUnpaid makes the plan stop at its limit while a charge for lines is late.
func (s *Service) stopUnpaid(ctx context.Context, ent Entitlement) (Entitlement, error) {
	if !ent.OverageAllowed || ent.UsedLines < ent.IncludedLines {
		return ent, nil // Nothing to stop, and nothing to ask the database for.
	}
	late, err := s.linesLate(ctx, ent.OwnerID)
	if err != nil {
		return Entitlement{}, err
	}
	if late {
		ent.OverageAllowed, ent.Blocked, ent.BlockReason, ent.RemainingLines = false, true, BlockReasonLinesUnpaid, 0
	}
	return ent, nil
}

// Usage returns the current period and recent history.
func (s *Service) Usage(ctx context.Context, ownerID string, historyLimit int) (Usage, []Usage, error) {
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		return Usage{}, nil, ErrOwnerRequired
	}
	now := s.now()
	current, err := s.store.Usage(ctx, ownerID, PeriodOf(now))
	if err != nil {
		return Usage{}, nil, err
	}
	history, err := s.store.UsageHistory(ctx, ownerID, historyLimit)
	if err != nil {
		return Usage{}, nil, err
	}
	return current, history, nil
}

// IssueLicense signs a license token for the owner's current entitlement.
// Trials get a token until the trial ends; paid plans get one until the period
// end plus the grace window. Accounts on a plan without it cannot be licensed - a
// self-hosted production install is what a license is for.
func (s *Service) IssueLicense(ctx context.Context, ownerID string) (string, LicenseClaims, error) {
	if !s.HasSigningKey() {
		return "", LicenseClaims{}, ErrLicenseUnavailable
	}
	now := s.now()
	ent, err := s.Entitlement(ctx, ownerID)
	if err != nil {
		return "", LicenseClaims{}, err
	}
	var expires time.Time
	switch ent.Status {
	case EffectiveTrialing:
		if ent.TrialEndsAt != nil {
			expires = ent.TrialEndsAt.UTC()
		}
	case EffectiveActive, EffectiveGrace:
		if ent.CurrentPeriodEnd != nil {
			expires = ent.CurrentPeriodEnd.UTC().Add(GraceWindow)
		} else {
			expires = now.AddDate(0, 1, 0)
		}
	}
	if !expires.After(now) {
		return "", LicenseClaims{}, ErrLicenseNotActive
	}
	if !ent.Limits.License {
		return "", LicenseClaims{}, ErrLicenseNotInPlan
	}
	plan, _ := PlanByID(ent.PlanID)
	claims := LicenseClaims{
		LicenseID:           NewLicenseID(),
		OwnerID:             ent.OwnerID,
		PlanID:              plan.ID,
		PlanName:            plan.Name,
		Features:            []string{"reconciliation"},
		IncludedLines:       ent.IncludedLines,
		OveragePerLineCents: plan.OveragePerLineCents,
		IssuedAt:            now,
		ExpiresAt:           expires,
	}
	token, err := SignLicense(s.cfg.SigningKey, claims)
	if err != nil {
		return "", LicenseClaims{}, err
	}
	return token, claims, nil
}

// VerifyLicense checks a license token against the configured verify key.
func (s *Service) VerifyLicense(token string) (LicenseClaims, error) {
	if len(s.cfg.VerifyKey) != ed25519.PublicKeySize {
		return LicenseClaims{}, ErrLicenseUnavailable
	}
	return VerifyLicense(s.cfg.VerifyKey, token, s.now())
}

func newSubscriptionID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("sub_%d", time.Now().UnixNano())
	}
	return "sub_" + hex.EncodeToString(b[:])
}
