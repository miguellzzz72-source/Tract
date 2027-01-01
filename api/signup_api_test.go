package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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

type signupKeyCall struct {
	name      string
	ownerID   string
	scopes    []string
	expiresAt time.Time
}

type signupKeyRecorder struct {
	calls []signupKeyCall
	key   *coremodel.APIKey
	err   error
}

func (r *signupKeyRecorder) create(_ context.Context, name, ownerID string, scopes []string, expiresAt time.Time) (*coremodel.APIKey, error) {
	r.calls = append(r.calls, signupKeyCall{name: name, ownerID: ownerID, scopes: append([]string(nil), scopes...), expiresAt: expiresAt})
	if r.err != nil {
		return nil, r.err
	}
	if r.key != nil {
		cp := *r.key
		return &cp, nil
	}
	return &coremodel.APIKey{
		APIKeyID:  "api_key_signup_test",
		Key:       "tract_signup_plain_key",
		Name:      name,
		OwnerID:   ownerID,
		Scopes:    append([]string(nil), scopes...),
		ExpiresAt: expiresAt,
		CreatedAt: time.Now().UTC(),
	}, nil
}

func signupTestRouter(svc *billing.Service, keys *signupKeyRecorder) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	apiInstance := Api{billing: svc, signupKeyCreate: keys.create}
	if svc != nil {
		apiInstance.billingOwner = svc.DefaultOwner()
	}
	apiInstance.registerSignupRoutes(router)
	apiInstance.registerBillingRoutes(router)
	return router
}

func TestSignupPageIsServedWithoutAKey(t *testing.T) {
	router := signupTestRouter(nil, &signupKeyRecorder{})
	rec := billingDo(router, http.MethodGet, "/signup", nil, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Header().Get("Content-Type"), "text/html")
	assert.Contains(t, rec.Header().Get("Cache-Control"), "no-store")
	body := rec.Body.String()
	assert.Contains(t, body, "Comece o teste Pro de 14 dias")
	assert.Contains(t, body, `id="signup-form"`)
	assert.Contains(t, body, `fetch('/signup'`)
}

func TestSignupDisabledAnswers503(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	svc := billing.NewService(billing.NewMemoryStore(), billing.Config{Now: func() time.Time { return now }})
	keys := &signupKeyRecorder{}
	router := signupTestRouter(svc, keys)

	rec := billingDo(router, http.MethodPost, "/signup", []byte(`{"email":"maria@empresa.com"}`), nil)
	require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrBillUnavailable), reconErrorCodeOf(t, rec))
	assert.Empty(t, keys.calls)

	// No billing service at all is the same 503, not a panic.
	rec = billingDo(signupTestRouter(nil, keys), http.MethodPost, "/signup", []byte(`{"email":"maria@empresa.com"}`), nil)
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
}

func TestSignupCreatesAccountKeyAndTrial(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	svc := billing.NewService(billing.NewMemoryStore(), billing.Config{
		SignupEnabled: true,
		Now:           func() time.Time { return now },
	})
	keys := &signupKeyRecorder{}
	router := signupTestRouter(svc, keys)

	body := []byte(`{"email":"  Maria@Empresa.com ","name":" Maria Souza ","company":" Acme Ltda "}`)
	rec := billingDo(router, http.MethodPost, "/signup", body, nil)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var out struct {
		AccountID    string                `json:"account_id"`
		Email        string                `json:"email"`
		Name         string                `json:"name"`
		APIKey       string                `json:"api_key"`
		APIKeyID     string                `json:"api_key_id"`
		Scopes       []string              `json:"scopes"`
		ExpiresAt    time.Time             `json:"expires_at"`
		ConsoleURL   string                `json:"console_url"`
		Subscription *billing.Subscription `json:"subscription"`
		Entitlement  *billing.Entitlement  `json:"entitlement"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	assert.True(t, strings.HasPrefix(out.AccountID, "acct_"))
	assert.Equal(t, "maria@empresa.com", out.Email)
	assert.Equal(t, "Maria Souza", out.Name)
	assert.Equal(t, "tract_signup_plain_key", out.APIKey)
	assert.Equal(t, "api_key_signup_test", out.APIKeyID)
	assert.Equal(t, "/reconciliation/ui", out.ConsoleURL)
	assert.ElementsMatch(t, []string{
		"reconciliation:read", "reconciliation:write",
		"billing:read", "billing:write",
		"api-keys:read", "api-keys:write", "api-keys:delete",
		"webhooks:read", "webhooks:write", "webhooks:delete",
		"ledgers:read", "ledgers:write", "balances:read", "balances:write",
		"identities:read", "identities:write", "identities:delete",
		"transactions:read", "transactions:write",
	}, out.Scopes)
	assert.True(t, out.ExpiresAt.Equal(now.Add(365*24*time.Hour)))
	require.NotNil(t, out.Subscription)
	assert.Equal(t, billing.StatusTrialing, out.Subscription.Status)
	assert.Equal(t, billing.PlanPro, out.Subscription.PlanID)
	require.NotNil(t, out.Entitlement)
	assert.Equal(t, billing.EffectiveTrialing, out.Entitlement.Status)
	assert.Equal(t, billing.PlanPro, out.Entitlement.PlanID)
	assert.False(t, out.Entitlement.CanStartTrial)

	// The key was requested for the new account, which is also the billing owner.
	require.Len(t, keys.calls, 1)
	assert.Equal(t, "Self-serve signup", keys.calls[0].name)
	assert.Equal(t, out.AccountID, keys.calls[0].ownerID)
	assert.ElementsMatch(t, out.Scopes, keys.calls[0].scopes)

	// The billing account and trial are wired to that same owner id.
	ent, err := svc.Entitlement(context.Background(), out.AccountID)
	require.NoError(t, err)
	assert.Equal(t, billing.PlanPro, ent.PlanID)
	assert.Equal(t, billing.EffectiveTrialing, ent.Status)

	// The console's subscription endpoint works with this owner's principal.
	ownerRouter := gin.New()
	ownerRouter.Use(func(c *gin.Context) {
		c.Set("apiKey", &coremodel.APIKey{APIKeyID: out.APIKeyID, OwnerID: out.AccountID, Scopes: out.Scopes})
		c.Next()
	})
	apiInstance := Api{billing: svc, billingOwner: svc.DefaultOwner()}
	apiInstance.registerBillingRoutes(ownerRouter)
	subRec := billingDo(ownerRouter, http.MethodGet, "/billing/subscription", nil, nil)
	require.Equal(t, http.StatusOK, subRec.Code, subRec.Body.String())
	assert.Contains(t, subRec.Body.String(), `"status":"trialing"`)

	// Duplicate email (case-insensitive) is a 409 and never creates a second key.
	rec = billingDo(router, http.MethodPost, "/signup", []byte(`{"email":"MARIA@empresa.com"}`), nil)
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrBillEmailTaken), reconErrorCodeOf(t, rec))
	assert.Len(t, keys.calls, 1)

	// Invalid email and malformed payload are 400s, still no extra key.
	rec = billingDo(router, http.MethodPost, "/signup", []byte(`{"email":"not-an-email"}`), nil)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, string(apierror.ErrBillInvalidRequest), reconErrorCodeOf(t, rec))
	rec = billingDo(router, http.MethodPost, "/signup", []byte(`{"email":`), nil)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, string(apierror.ErrGenMalformedRequest), reconErrorCodeOf(t, rec))
	assert.Len(t, keys.calls, 1)
}

func TestSignupKeyCreationFailureDoesNotStartTrial(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	store := billing.NewMemoryStore()
	svc := billing.NewService(store, billing.Config{SignupEnabled: true, Now: func() time.Time { return now }})
	keys := &signupKeyRecorder{err: errors.New("api key store offline")}
	router := signupTestRouter(svc, keys)

	rec := billingDo(router, http.MethodPost, "/signup", []byte(`{"email":"maria@empresa.com"}`), nil)
	require.Equal(t, http.StatusInternalServerError, rec.Code)
	// The account exists (the email is taken) but no trial was started for it.
	rec = billingDo(router, http.MethodPost, "/signup", []byte(`{"email":"maria@empresa.com"}`), nil)
	require.Equal(t, http.StatusConflict, rec.Code)
	assert.Equal(t, string(apierror.ErrBillEmailTaken), reconErrorCodeOf(t, rec))

	// Locate the account via the store's email index.
	acct, err := store.AccountByEmail(context.Background(), "maria@empresa.com")
	require.NoError(t, err)
	ent, err := svc.Entitlement(context.Background(), acct.AccountID)
	require.NoError(t, err)
	assert.Equal(t, billing.PlanFree, ent.PlanID)
	assert.True(t, ent.CanStartTrial)
}

func TestSignupPageDoesNotCatchSubpaths(t *testing.T) {
	// The page lives at /signup and nowhere else.
	router := signupTestRouter(nil, &signupKeyRecorder{})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/signup/extra", nil))
	assert.Equal(t, http.StatusNotFound, rec.Code)
}
