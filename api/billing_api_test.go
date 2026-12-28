package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	coremodel "github.com/miguellzzz72-source/tract/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Billing tests run over a bare router with an in-memory store, like the
// reconciliation module tests: no Postgres, no Redis.

func billingTestRouter(svc *billing.Service) *gin.Engine {
	return billingTestRouterFor(svc, "")
}

// billingTestRouterFor injects the authenticated API-key principal the auth
// middleware would set, so owner-scoped billing routes can be exercised without
// the database-backed key lookup.
func billingTestRouterFor(svc *billing.Service, owner string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	if owner != "" {
		router.Use(func(c *gin.Context) {
			c.Set("apiKey", &coremodel.APIKey{APIKeyID: "key_test", OwnerID: owner, Scopes: []string{"billing:*"}})
			c.Next()
		})
	}
	apiInstance := Api{billing: svc}
	if svc != nil {
		apiInstance.billingOwner = svc.DefaultOwner()
	}
	apiInstance.registerBillingRoutes(router)
	return router
}

type billingRoundTripFunc func(*http.Request) (*http.Response, error)

func (f billingRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func billingDo(router *gin.Engine, method, path string, body []byte, header http.Header) *httptest.ResponseRecorder {
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		reader = bytes.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, values := range header {
		for _, v := range values {
			req.Header.Add(k, v)
		}
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func billingSignedPaddle(secret string, ts int64, body []byte) http.Header {
	stamp := strconv.FormatInt(ts, 10)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(stamp))
	_, _ = mac.Write([]byte(":"))
	_, _ = mac.Write(body)
	h := http.Header{}
	h.Set("Paddle-Signature", "ts="+stamp+";h1="+hex.EncodeToString(mac.Sum(nil)))
	return h
}

func TestBillingRoutesAreRegistered(t *testing.T) {
	router := billingTestRouter(billing.NewService(billing.NewMemoryStore(), billing.Config{}))
	got := map[string]bool{}
	for _, route := range router.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	for _, want := range []string{
		"GET /billing/plans",
		"GET /billing/subscription",
		"POST /billing/trial",
		"POST /billing/checkout",
		"GET /billing/usage",
		"POST /billing/license",
		"POST /billing/webhooks/:provider",
	} {
		assert.True(t, got[want], "route %s is not mounted", want)
	}
}

func TestBillingPlansAndDefaultSubscription(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	svc := billing.NewService(billing.NewMemoryStore(), billing.Config{Now: func() time.Time { return now }})
	router := billingTestRouter(svc)

	rec := billingDo(router, http.MethodGet, "/billing/plans", nil, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var plans struct {
		Currency  string         `json:"currency"`
		TrialDays int            `json:"trial_days"`
		Plans     []billing.Plan `json:"plans"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &plans))
	assert.Equal(t, "BRL", plans.Currency)
	assert.Equal(t, billing.TrialDays, plans.TrialDays)
	require.Len(t, plans.Plans, 4)
	assert.Equal(t, billing.PlanFree, plans.Plans[0].ID)
	assert.Equal(t, int64(49700), plans.Plans[1].MonthlyPriceCents)

	rec = billingDo(router, http.MethodGet, "/billing/subscription", nil, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var sub struct {
		AccountID    string                `json:"account_id"`
		Subscription *billing.Subscription `json:"subscription"`
		Entitlement  billing.Entitlement   `json:"entitlement"`
		Usage        struct {
			Current billing.Usage   `json:"current"`
			History []billing.Usage `json:"history"`
		} `json:"usage"`
		Providers []string `json:"providers"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sub))
	assert.Equal(t, "default", sub.AccountID)
	assert.Nil(t, sub.Subscription)
	assert.Equal(t, billing.PlanFree, sub.Entitlement.PlanID)
	assert.Equal(t, billing.EffectiveFree, sub.Entitlement.Status)
	assert.True(t, sub.Entitlement.CanStartTrial)
	assert.Equal(t, int64(300), sub.Entitlement.IncludedLines)
	assert.Equal(t, "2026-12", sub.Usage.Current.Period)
	assert.NotNil(t, sub.Usage.History)

	usage := billingDo(router, http.MethodGet, "/billing/usage", nil, nil)
	require.Equal(t, http.StatusOK, usage.Code, usage.Body.String())
	assert.Contains(t, usage.Body.String(), `"lines":0`)

	// A deployment with no billing attached answers 503 on account routes but
	// still serves the public plan catalog.
	unavailable := billingTestRouter(nil)
	assert.Equal(t, string(apierror.ErrBillUnavailable), reconErrorCodeOf(t, billingDo(unavailable, http.MethodGet, "/billing/subscription", nil, nil)))
	assert.Equal(t, http.StatusOK, billingDo(unavailable, http.MethodGet, "/billing/plans", nil, nil).Code)
}

func TestBillingTrialCheckoutAndLicense(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	var checkoutCalls int
	var checkoutBody map[string]any
	// RoundTrip stub instead of a loopback httptest server: Windows occasionally
	// refuses a connection to a freshly bound loopback listener, which made this
	// test flaky for a reason that had nothing to do with billing.
	paddleHTTP := &http.Client{Transport: billingRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		checkoutCalls++
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &checkoutBody)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"data":{"id":"txn_55","checkout":{"url":"https://checkout.paddle.com/txn_55"}}}`)),
			Request:    r,
		}, nil
	})}

	pub, priv, err := billing.GenerateKeyPair()
	require.NoError(t, err)
	svc := billing.NewService(billing.NewMemoryStore(), billing.Config{
		SigningKey: priv,
		VerifyKey:  pub,
		Now:        func() time.Time { return now },
		Providers: map[string]billing.Provider{
			"paddle": &billing.PaddleClient{
				APIKey:  "pdl_test",
				BaseURL: "https://paddle.stub",
				Prices:  map[string]string{"pro:monthly": "pri_pro_month"},
				HTTP:    paddleHTTP,
			},
		},
	})
	router := billingTestRouter(svc)

	// Trial: one-shot, 14 days, Pro.
	rec := billingDo(router, http.MethodPost, "/billing/trial", []byte(`{}`), nil)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	rec = billingDo(router, http.MethodPost, "/billing/trial", []byte(`{}`), nil)
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrBillTrialAlreadyUsed), reconErrorCodeOf(t, rec))

	// Checkout: keeps the plan/interval mapping honest and returns the provider URL.
	rec = billingDo(router, http.MethodPost, "/billing/checkout", []byte(`{"plan_id":"pro","interval":"monthly"}`), nil)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var checkout billing.Checkout
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &checkout))
	assert.Equal(t, "https://checkout.paddle.com/txn_55", checkout.URL)
	assert.Equal(t, "txn_55", checkout.Reference)
	assert.Equal(t, 1, checkoutCalls)
	assert.Equal(t, []any{map[string]any{"price_id": "pri_pro_month", "quantity": float64(1)}}, checkoutBody["items"])

	// Enterprise/free are not self-serve; unknown intervals are rejected.
	rec = billingDo(router, http.MethodPost, "/billing/checkout", []byte(`{"plan_id":"enterprise","interval":"monthly"}`), nil)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, string(apierror.ErrBillPlanUnavailable), reconErrorCodeOf(t, rec))
	rec = billingDo(router, http.MethodPost, "/billing/checkout", []byte(`{"plan_id":"starter","interval":"weekly"}`), nil)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, string(apierror.ErrBillInvalidRequest), reconErrorCodeOf(t, rec))

	// License: signed for the trial window, verifiable offline.
	rec = billingDo(router, http.MethodPost, "/billing/license", nil, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var lic struct {
		License   string                `json:"license"`
		Claims    billing.LicenseClaims `json:"claims"`
		PublicKey string                `json:"public_key"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &lic))
	assert.Equal(t, billing.EncodeKey(pub), lic.PublicKey)
	assert.Equal(t, billing.PlanPro, lic.Claims.PlanID)
	assert.Equal(t, now.AddDate(0, 0, billing.TrialDays), lic.Claims.ExpiresAt)
	verified, err := billing.VerifyLicense(pub, lic.License, now)
	require.NoError(t, err)
	assert.Equal(t, lic.Claims.LicenseID, verified.LicenseID)

	// Subscription read reflects the trial.
	rec = billingDo(router, http.MethodGet, "/billing/subscription", nil, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	var sub struct {
		Subscription *billing.Subscription `json:"subscription"`
		Entitlement  billing.Entitlement   `json:"entitlement"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sub))
	require.NotNil(t, sub.Subscription)
	assert.Equal(t, billing.StatusTrialing, sub.Subscription.Status)
	assert.Equal(t, billing.EffectiveTrialing, sub.Entitlement.Status)
}

func TestBillingPaddleWebhookEndpoint(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	secret := "pdl_ntfset_test_secret"
	svc := billing.NewService(billing.NewMemoryStore(), billing.Config{
		Now: func() time.Time { return now },
		Providers: map[string]billing.Provider{
			"paddle": &billing.PaddleClient{
				WebhookSecret: secret,
				Now:           func() time.Time { return now },
				Prices:        map[string]string{"starter:monthly": "pri_starter_month"},
			},
		},
	})
	router := billingTestRouterFor(svc, "acct_web")

	body := []byte(`{"event_id":"evt_api_1","event_type":"subscription.updated","data":{
		"id":"sub_api_1","status":"active",
		"custom_data":{"owner_id":"acct_web","plan_id":"starter","interval":"monthly"},
		"current_billing_period":{"starts_at":"2026-12-28T12:00:00Z","ends_at":"2027-01-28T12:00:00Z"}}}`)
	rec := billingDo(router, http.MethodPost, "/billing/webhooks/paddle", body, billingSignedPaddle(secret, now.Unix(), body))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var delivered struct {
		Received     bool                  `json:"received"`
		Duplicate    bool                  `json:"duplicate"`
		Subscription *billing.Subscription `json:"subscription"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &delivered))
	assert.True(t, delivered.Received)
	assert.False(t, delivered.Duplicate)
	require.NotNil(t, delivered.Subscription)
	assert.Equal(t, billing.StatusActive, delivered.Subscription.Status)

	// Replay: acknowledged, flagged duplicate, state untouched.
	rec = billingDo(router, http.MethodPost, "/billing/webhooks/paddle", body, billingSignedPaddle(secret, now.Unix(), body))
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &delivered))
	assert.True(t, delivered.Duplicate)

	// Bad signature and unknown provider are terminal (no retry).
	rec = billingDo(router, http.MethodPost, "/billing/webhooks/paddle", body, billingSignedPaddle("wrong", now.Unix(), body))
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Equal(t, string(apierror.ErrBillWebhookUnauthorized), reconErrorCodeOf(t, rec))
	rec = billingDo(router, http.MethodPost, "/billing/webhooks/nope", body, nil)
	require.Equal(t, http.StatusNotFound, rec.Code)
	assert.Equal(t, string(apierror.ErrBillWebhookUnknownProvider), reconErrorCodeOf(t, rec))

	// The owner-scoped subscription endpoint sees the activated plan.
	rec = billingDo(router, http.MethodGet, "/billing/subscription", nil, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var sub struct {
		AccountID    string                `json:"account_id"`
		Subscription *billing.Subscription `json:"subscription"`
		Entitlement  billing.Entitlement   `json:"entitlement"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sub))
	assert.Equal(t, "acct_web", sub.AccountID)
	require.NotNil(t, sub.Subscription)
	assert.Equal(t, billing.PlanStarter, sub.Subscription.PlanID)
	assert.Equal(t, billing.EffectiveActive, sub.Entitlement.Status)

	// Overage is estimated, not blocked, for a paid plan.
	_, err := svc.RecordUsage(context.Background(), "acct_web", 5200)
	require.NoError(t, err)
	rec = billingDo(router, http.MethodGet, "/billing/subscription", nil, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sub))
	assert.False(t, sub.Entitlement.Blocked)
	assert.Equal(t, int64(5200), sub.Entitlement.UsedLines)
	assert.Equal(t, int64(200), sub.Entitlement.OverageLines)
	assert.Equal(t, int64(200*5), sub.Entitlement.EstimatedOverageCents)

	// The entitlement view of an over-quota free account is covered through
	// /billing/subscription here; the 402 gate on billable work is exercised in
	// reconciliation_billing_test.go against the real ingest and match routes.
	freeSvc := billing.NewService(billing.NewMemoryStore(), billing.Config{Now: func() time.Time { return now }})
	_, err = freeSvc.RecordUsage(context.Background(), "free_owner", 300)
	require.NoError(t, err)
	freeRouter := billingTestRouterFor(freeSvc, "free_owner")
	rec = billingDo(freeRouter, http.MethodGet, "/billing/subscription", nil, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sub))
	assert.True(t, sub.Entitlement.Blocked)
	assert.Equal(t, billing.BlockReasonQuotaExceeded, sub.Entitlement.BlockReason)
}
