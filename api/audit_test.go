package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"context"

	"github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/audit"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEveryWriteIsAuditedOrExcused asks the router for every route. A new one that changes
// something has to be in one of the two tables, and says why when it is not recorded.
func TestEveryWriteIsAuditedOrExcused(t *testing.T) {
	w := newIsolationWorld(t, nil, true)
	served := map[string]bool{}
	for _, r := range w.router.Routes() {
		route := r.Method + " " + r.Path
		served[route] = true
		_, recorded := auditedRoutes[route]
		_, excused := unauditedRoutes[route]
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
			assert.False(t, excused, "%s only reads", route)
			continue
		}
		assert.True(t, recorded != excused, "%s has to be in auditedRoutes or in unauditedRoutes, and in one only", route)
	}
	for _, table := range []map[string]string{auditedRoutes, unauditedRoutes} {
		for route, what := range table {
			assert.NotEmpty(t, what, route)
			// Workflows have a store of their own, which this world does without.
			assert.True(t, served[route] || strings.Contains(route, "/workflow"), "%s is not a route any more", route)
		}
	}
}

type activity struct {
	Events []audit.Event `json:"events"`
	More   bool          `json:"more"`
}

func activityOf(t *testing.T, b *browser, query string) activity {
	t.Helper()
	rec := b.do(http.MethodGet, "/console/activity"+query, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var out activity
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	return out
}

func auditedWorld(t *testing.T, store audit.Store) *isolationWorld {
	t.Helper()
	w := newIsolationWorld(t, nil, false)
	plans := billing.NewService(billing.NewMemoryStore(), billing.Config{Pix: &billing.PixReceiver{Key: "k@x.com", Name: "Joao", City: "Recife"}})
	_, _, err := plans.StartTrial(t.Context(), "acct_a") // For more people than the free plan has.
	require.NoError(t, err)
	w.router = NewAPI(w.core).WithConsole(w.console).WithReconciliation(w.stores).WithAudit(store).WithBilling(plans).Router()
	return w
}

func TestActivityLog(t *testing.T) {
	w := auditedWorld(t, &audit.MemoryStore{})
	ana := w.signIn(t, "acct_a", "ana@loja.com", consoleauth.RoleOwner)
	leo := w.signIn(t, "acct_a", "leo@loja.com", consoleauth.RoleFinance)
	other := w.signIn(t, "acct_b", "dono@outra.com", consoleauth.RoleOwner)
	operator := w.signIn(t, reconciliation.DefaultOwner, "eu@tract.com", consoleauth.RoleOwner)

	rec := ana.do(http.MethodPost, "/console/users", `{"email":"bia@loja.com","name":"Bia","role":"viewer","password":"uma senha secreta"}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	bia := stringField(t, rec.Body.Bytes(), "user_id")
	require.Equal(t, http.StatusOK, ana.do(http.MethodPut, "/console/users/"+bia, `{"role":"finance","password":"outra senha secreta"}`).Code)
	// What did not work is not something that was done.
	require.Equal(t, http.StatusForbidden, leo.do(http.MethodPut, "/console/users/"+bia, `{"role":"owner"}`).Code)
	require.Equal(t, http.StatusBadRequest, ana.do(http.MethodPost, "/console/users", `{"email":"x"}`).Code)
	require.Equal(t, http.StatusCreated, leo.do(http.MethodPost, "/reconciliation/sources", sourceBody("banco")).Code)

	events := activityOf(t, ana, "").Events
	var actions []string
	for _, e := range events {
		actions = append(actions, e.Action)
	}
	assert.Equal(t, []string{"source.created", "user.changed", "user.created", "access.signed_in", "access.signed_in"}, actions)
	changed := events[1]
	assert.Equal(t, audit.Actor{Kind: audit.Person, ID: ana.userID(t), Name: "Nome de ana@loja.com (ana@loja.com)"}, changed.Actor)
	assert.Equal(t, bia, changed.TargetID)
	assert.Equal(t, "Bia (bia@loja.com)", changed.TargetName)
	assert.Equal(t, map[string]string{"role": "finance", "password": "yes"}, changed.Details)
	assert.Equal(t, ana.address, changed.ClientIP)
	assert.Equal(t, leo.userID(t), events[0].Actor.ID)

	raw := ana.do(http.MethodGet, "/console/activity", "").Body.String() + ana.do(http.MethodGet, "/console/activity.csv", "").Body.String()
	assert.NotContains(t, raw, "secreta")
	assert.NotContains(t, raw, "outra.com")

	assert.Len(t, activityOf(t, ana, "?kind=user,source").Events, 3)
	assert.Empty(t, activityOf(t, ana, "?to=2020-01-01T00:00:00Z").Events)
	assert.Len(t, activityOf(t, other, "").Events, 1)
	for _, bad := range []string{"?from=ontem", "?before=x", "?before=-1", "?kind=" + strings.Repeat("a,", 20)} {
		assert.Equal(t, http.StatusBadRequest, ana.do(http.MethodGet, "/console/activity"+bad, "").Code, bad)
	}
	for _, path := range []string{"/console/activity", "/console/activity.csv"} {
		assert.Equal(t, http.StatusForbidden, leo.do(http.MethodGet, path, "").Code)
		assert.Equal(t, http.StatusUnauthorized, (&browser{w: w}).do(http.MethodGet, path, "").Code)
		assert.Equal(t, http.StatusOK, (&browser{w: w}).request(http.MethodGet, path, "", master()).Code)
	}

	// A payment the operator confirms is in both accounts, and does not name them to the customer.
	require.Equal(t, http.StatusCreated, ana.do(http.MethodPost, "/billing/checkout", `{"plan_id":"pro","payer":{"name":"Loja","email":"f@loja.com"}}`).Code)
	var billed struct {
		Invoices []struct {
			ID string `json:"charge_id"`
		} `json:"invoices"`
	}
	require.NoError(t, json.Unmarshal(ana.do(http.MethodGet, "/billing/invoices", "").Body.Bytes(), &billed))
	require.Equal(t, http.StatusOK, operator.do(http.MethodPut, "/billing/receipts/"+billed.Invoices[0].ID, `{"status":"paid"}`).Code)
	mine := activityOf(t, ana, "?kind=billing").Events
	require.Len(t, mine, 2)
	assert.Equal(t, audit.Actor{Kind: audit.Operator}, mine[0].Actor)
	assert.Equal(t, "1497.00", mine[0].Details["amount"])
	assert.Empty(t, mine[0].ClientIP)
	theirs := activityOf(t, operator, "?kind=billing").Events
	require.Len(t, theirs, 1)
	assert.Equal(t, "acct_a", theirs[0].Details["account"])
}

func TestActivityLogPages(t *testing.T) {
	store := &audit.MemoryStore{}
	w := auditedWorld(t, store)
	ana := w.signIn(t, "acct_a", "ana@loja.com", consoleauth.RoleOwner)
	for range auditPage {
		require.NoError(t, store.Record(t.Context(), audit.Event{OwnerID: "acct_a", At: time.Now(), Action: "key.created", TargetName: "=HYPERLINK(1)"}))
	}
	first := activityOf(t, ana, "")
	assert.True(t, first.More)
	require.Len(t, first.Events, auditPage)
	last := activityOf(t, ana, "?before="+itoa(first.Events[auditPage-1].ID))
	assert.False(t, last.More)
	require.Len(t, last.Events, 1)
	assert.Equal(t, "access.signed_in", last.Events[0].Action)

	rec := ana.do(http.MethodGet, "/console/activity.csv", "")
	assert.Equal(t, auditPage+2, strings.Count(rec.Body.String(), "\n"))
	assert.Contains(t, rec.Body.String(), ",'=HYPERLINK(1),", "a name must not run as a formula")
	assert.Contains(t, rec.Header().Get("Content-Disposition"), "attachment")
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

type brokenAudit struct{ audit.MemoryStore }

func (*brokenAudit) Record(context.Context, audit.Event) error { return errors.New("no database") }

// TestActivityLogDoesNotStopTheWork: the action already happened when it is written down.
func TestActivityLogDoesNotStopTheWork(t *testing.T) {
	w := auditedWorld(t, &brokenAudit{})
	ana := w.signIn(t, "acct_a", "ana@loja.com", consoleauth.RoleOwner)
	assert.Equal(t, http.StatusCreated, ana.do(http.MethodPost, "/reconciliation/sources", sourceBody("banco")).Code)

	w = auditedWorld(t, nil)
	assert.Equal(t, http.StatusOK, (&browser{w: w}).request(http.MethodGet, "/console/users", "", map[string]string{middleware.KeyHeader: isolationMasterKey}).Code)
}
