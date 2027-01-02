package api

import (
	"context"
	"encoding/csv"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	authz "github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/audit"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/sirupsen/logrus"
)

// Every request that changes something passes through recordActions. The two tables say
// what each route is: an action to record, or why it is not one. A route in neither fails
// TestEveryWriteIsAuditedOrExcused.

// auditedRoutes names what each route does. The part before the dot is what the console
// filters by.
var auditedRoutes = map[string]string{
	"POST /console/auth/bootstrap":                         "access.first_user",
	"POST /console/auth/login":                             "access.signed_in",
	"POST /console/auth/signup":                            "access.account_created",
	"GET /console/auth/sso/callback/:connection":           "access.signed_in",
	"POST /console/auth/logout":                            "access.signed_out",
	"POST /console/auth/reset":                             "access.password_reset",
	"POST /console/auth/password":                          "access.password_changed",
	"POST /console/auth/second-factor/enable":              "access.second_factor_on",
	"POST /console/auth/second-factor/disable":             "access.second_factor_off",
	"GET /console/export":                                  "account.exported",
	"POST /console/users":                                  "user.created",
	"PUT /console/users/:id":                               "user.changed",
	"PUT /console/sso":                                     "sso.saved",
	"POST /console/sso/verify":                             "sso.domain_verified",
	"DELETE /console/sso":                                  "sso.removed",
	"POST /console/assistants":                             "assistant.connected",
	"DELETE /console/assistants/:id":                       "assistant.disconnected",
	"POST /console/devices":                                "device.added",
	"DELETE /console/devices/:id":                          "device.removed",
	"POST /webhooks":                                       "webhook.created",
	"PUT /webhooks/:id":                                    "webhook.changed",
	"DELETE /webhooks/:id":                                 "webhook.removed",
	"POST /webhooks/:id/secret":                            "webhook.secret_renewed",
	"POST /api-keys":                                       "key.created",
	"DELETE /api-keys/:id":                                 "key.revoked",
	"POST /billing/trial":                                  "billing.trial_started",
	"POST /billing/checkout":                               "billing.plan_chosen",
	"PUT /billing/profile":                                 "billing.company_changed",
	"POST /billing/license":                                "billing.license_issued",
	"POST /billing/invoices/:id/claim":                     "billing.payment_claimed",
	"POST /billing/cancel":                                 "billing.renewal_cancelled",
	"PUT /billing/receipts/:id":                            "billing.payment_settled",
	"POST /billing/receipts/confirm":                       "billing.payments_confirmed",
	"POST /reconciliation/sources":                         "source.created",
	"PUT /reconciliation/sources/:id":                      "source.changed",
	"PUT /reconciliation/sources/:id/fees":                 "source.fees_changed",
	"POST /reconciliation/connect/abacatepay":              "source.connected",
	"POST /reconciliation/connect/stripe":                  "source.connected",
	"POST /reconciliation/connect/mercadopago":             "source.connected",
	"POST /reconciliation/connect/pagarme":                 "source.connected",
	"POST /reconciliation/connect/asaas":                   "source.connected",
	"POST /reconciliation/sources/:id/upload":              "source.statement_uploaded",
	"POST /reconciliation/ledger/import":                   "reconciliation.book_imported",
	"POST /reconciliation/sources/:id/match":               "reconciliation.run",
	"POST /reconciliation/pairs/:id/review":                "reconciliation.pair_reviewed",
	"POST /reconciliation/exceptions/:id/resolve":          "reconciliation.finding_resolved",
	"POST /reconciliation/runs/:id/exceptions/resolve":     "reconciliation.findings_resolved",
	"POST /reconciliation/runs/:id/close":                  "reconciliation.closed",
	"POST /reconciliation/adjustment-rules":                "adjustment.rule_created",
	"POST /reconciliation/adjustment-rules/:id/deactivate": "adjustment.rule_deactivated",
	"POST /reconciliation/exceptions/:id/adjustment":       "adjustment.prepared",
	"POST /reconciliation/adjustments/:id/approve":         "adjustment.approved",
	"POST /reconciliation/adjustments/:id/reject":          "adjustment.rejected",
	"POST /reconciliation/matching-rules":                  "reconciliation.rule_created",
	"PUT /reconciliation/matching-rules/:id":               "reconciliation.rule_changed",
	"DELETE /reconciliation/matching-rules/:id":            "reconciliation.rule_removed",
	"POST /hooks":                                          "system.hook_created",
	"PUT /hooks/:id":                                       "system.hook_changed",
	"DELETE /hooks/:id":                                    "system.hook_removed",
	"DELETE /identities/:id":                               "system.identity_removed",
	"POST /identities/:id/detokenize":                      "system.identity_revealed",
	"POST /transactions/recover":                           "system.transactions_recovered",
	"POST /search/reindex":                                 "system.search_rebuilt",
	"POST /workflows":                                      "workflow.created",
	"PUT /workflows/:id":                                   "workflow.changed",
	"POST /workflows/:id/versions":                         "workflow.version_created",
	"POST /workflows/:id/publish":                          "workflow.published",
	"POST /workflows/:id/archive":                          "workflow.archived",
}

// unauditedRoutes write, and say why nobody has to read about it here.
var unauditedRoutes = map[string]string{
	// The ledger's own records say who, when and how much, and there are millions of them.
	"POST /ledgers": "ledger", "PUT /ledgers/:id": "ledger", "POST /balances": "ledger", "POST /balances-snapshots": "ledger",
	"PUT /balances/:id/identity": "ledger", "POST /balance-monitors": "ledger", "PUT /balance-monitors/:id": "ledger",
	"DELETE /balance-monitors/:id": "ledger", "POST /transactions": "ledger", "POST /transactions/bulk": "ledger",
	"POST /refund-transaction/:id": "ledger", "PUT /transactions/inflight/:txID": "ledger",
	"POST /transactions/inflight/bulk/void": "ledger", "POST /transactions/inflight/bulk/commit": "ledger",
	"POST /identities": "ledger", "PUT /identities/:id": "ledger", "POST /identities/:id/tokenize": "ledger",
	"POST /identities/:id/tokenize/:field": "ledger", "POST /accounts": "ledger", "POST /:entity-id/metadata": "ledger",
	// Sent by a system all day long. Each delivery is an ingest, with its own history.
	"POST /reconciliation/sources/:id/records": "integration", "POST /reconciliation/sources/:id/pull": "integration",
	"PUT /reconciliation/sources/:id/open-payments": "integration", "POST /reconciliation/ledger/entries": "integration",
	"POST /reconciliation/upload": "integration", "POST /reconciliation/start": "integration", "POST /reconciliation/start-instant": "integration",
	"POST /workflows/:id/runs": "integration", "POST /workflow-runs/:id/cancel": "integration", "POST /workflow-runs/:id/resume": "integration",
	// A provider calls these, not a person.
	"POST /billing/webhooks/:provider": "provider", "POST /payments/webhooks/:provider": "provider",
	"POST /reconciliation/webhooks/abacatepay/:source_id": "provider",
	// They only read, or have not changed anything yet.
	"POST /ledgers/filter": "reads", "POST /balances/filter": "reads", "POST /transactions/filter": "reads", "POST /identities/filter": "reads",
	"POST /accounts/filter": "reads", "POST /search/:collection": "reads", "POST /multi-search": "reads", "POST /workflows/validate": "reads", "POST /reconciliation/sources/preview": "reads",
	"PUT /console/devices/:id": "own", "POST /console/devices/:id/test": "starts",
	"POST /webhooks/:id/test": "starts", "POST /webhooks/:id/deliveries/:delivery/resend": "starts",
	"POST /billing/receipts/statement": "reads", "POST /mcp": "reads", "DELETE /mcp": "reads",
	"POST /console/auth/sso": "starts", "POST /console/auth/second-factor": "starts", "POST /console/auth/forgot": "starts",
	"POST /console/auth/verify": "starts", "POST /console/auth/verify/resend": "starts",
	// The person agreed before, and that is what is recorded.
	"POST /oauth/token": "starts",
	// It creates an account with a key and nobody signed in. The key's first use is the news.
	"POST /signup": "starts",
}

const auditNoteKey = "auditNote"

// auditNote is what only the handler knows about an action.
type auditNote struct {
	target, name string
	details      map[string]string
	actor        *consoleauth.User
	silent       bool
}

func noteOf(c *gin.Context) *auditNote {
	if v, ok := c.Get(auditNoteKey); ok {
		return v.(*auditNote)
	}
	note := &auditNote{details: map[string]string{}}
	c.Set(auditNoteKey, note)
	return note
}

// audited describes what the request did: to what, and any pairs of name and value. Never
// pass a password, a key or a secret.
func audited(c *gin.Context, target, name string, details ...string) {
	note := noteOf(c)
	note.target, note.name = target, name
	for i := 0; i+1 < len(details); i += 2 {
		if details[i+1] != "" {
			note.details[details[i]] = details[i+1]
		}
	}
}

// auditedAs says who did it, when they were not signed in as the request began.
func auditedAs(c *gin.Context, user *consoleauth.User) { noteOf(c).actor = user }

// notAudited says that a request ended well without doing what its route is for.
func notAudited(c *gin.Context) { noteOf(c).silent = true }

// WithAudit records who did what in each account.
func (a *Api) WithAudit(store audit.Store) *Api {
	a.audit = store
	return a
}

// recordActions writes down what a request did, after it worked. The action already
// happened, so an event that cannot be stored is an error in the log and not for the caller.
func (a Api) recordActions(c *gin.Context) {
	c.Next()
	action, ok := auditedRoutes[c.Request.Method+" "+c.FullPath()]
	if a.audit == nil || !ok || c.Writer.Status() >= http.StatusBadRequest {
		return
	}
	note := noteOf(c)
	if note.silent {
		return
	}
	event := audit.Event{OwnerID: a.accountOwner(c), Action: action, Actor: auditActor(c), TargetID: note.target,
		TargetName: note.name, Details: note.details, ClientIP: a.clientIP(c)}
	if note.actor != nil {
		event.OwnerID = note.actor.OwnerID
		event.Actor = audit.Actor{Kind: audit.Person, ID: note.actor.ID, Name: displayName(note.actor)}
	}
	if event.TargetID == "" {
		event.TargetID = c.Param("id")
	}
	a.recordAudit(c.Request.Context(), event)
}

func (a Api) recordAudit(ctx context.Context, event audit.Event) {
	if a.audit == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	event.At = time.Now().UTC()
	if err := a.audit.Record(ctx, event); err != nil {
		logrus.WithError(err).WithFields(logrus.Fields{"owner_id": event.OwnerID, "action": event.Action,
			"actor": event.Actor.ID, "target": event.TargetID}).Error("audit: an action was not recorded")
	}
}

func displayName(user *consoleauth.User) string {
	if user.Name == "" {
		return user.Email
	}
	return user.Name + " (" + user.Email + ")"
}

func auditActor(c *gin.Context) audit.Actor {
	if active, ok := authz.ConsoleSession(c); ok {
		return audit.Actor{Kind: audit.Person, ID: active.User.ID, Name: displayName(active.User)}
	}
	if key, ok := currentAPIKeyPrincipal(c); ok && key != nil {
		return audit.Actor{Kind: audit.APIKey, ID: key.APIKeyID, Name: key.Name}
	}
	if hasMasterKey(c) {
		return audit.Actor{Kind: audit.MasterKey}
	}
	return audit.Actor{Kind: audit.Nobody}
}

const (
	auditPage   = 50
	auditExport = 50000
)

// auditQuery reads the filters, for an owner of the account or the master key.
func (r consoleRoutes) auditQuery(c *gin.Context) (q audit.Query, ok bool) {
	if q.OwnerID, _, ok = requireUserAdmin(c); !ok {
		return q, false
	}
	if r.audit == nil {
		respondCode(c, apierror.ErrConUnavailable, "this deployment keeps no activity log", nil)
		return q, false
	}
	for name, at := range map[string]*time.Time{"from": &q.From, "to": &q.To} {
		if raw := c.Query(name); raw != "" {
			day, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				respondCode(c, apierror.ErrGenValidation, name+" must be a date and time like 2027-01-31T00:00:00-03:00", nil)
				return q, false
			}
			*at = day
		}
	}
	since, err := r.activitySince(c.Request.Context(), q.OwnerID)
	if err != nil {
		r.respondBillingError(c, err)
		return q, false
	}
	if q.From.Before(since) {
		q.From = since
	}
	if kinds := c.Query("kind"); kinds != "" {
		for _, kind := range strings.Split(kinds, ",") {
			q.Actions = append(q.Actions, strings.TrimSuffix(kind, ".")+".")
		}
		if len(q.Actions) > 10 {
			respondCode(c, apierror.ErrGenValidation, "at most 10 kinds at a time", nil)
			return q, false
		}
	}
	return q, true
}

// ListConsoleActivity lists what was done in the account, the newest first.
func (r consoleRoutes) ListConsoleActivity(c *gin.Context) {
	q, ok := r.auditQuery(c)
	if !ok {
		return
	}
	if raw := c.Query("before"); raw != "" {
		before, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || before < 1 {
			respondCode(c, apierror.ErrGenValidation, "before must be an event_id", nil)
			return
		}
		q.Before = before
	}
	q.Limit = auditPage + 1
	events, err := r.audit.Events(c.Request.Context(), q)
	if err != nil {
		respondConsoleError(c, err)
		return
	}
	more := len(events) > auditPage
	c.JSON(http.StatusOK, gin.H{"events": events[:min(len(events), auditPage)], "more": more})
}

// ExportConsoleActivity answers with the same list as a spreadsheet.
func (r consoleRoutes) ExportConsoleActivity(c *gin.Context) {
	q, ok := r.auditQuery(c)
	if !ok {
		return
	}
	q.Limit = auditExport
	events, err := r.audit.Events(c.Request.Context(), q)
	if err != nil {
		respondConsoleError(c, err)
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="atividade-tract.csv"`)
	c.Status(http.StatusOK)
	_, _ = c.Writer.WriteString("\ufeff") // Or Excel misreads every accent.
	w := csv.NewWriter(c.Writer)
	_ = w.Write([]string{"event_id", "at", "action", "actor_kind", "actor_id", "actor_name", "target_id", "target_name", "details", "client_ip"})
	for _, e := range events {
		var details []string
		for name, value := range e.Details {
			details = append(details, name+"="+value)
		}
		slices.Sort(details)
		row := []string{strconv.FormatInt(e.ID, 10), e.At.UTC().Format(time.RFC3339), e.Action, string(e.Actor.Kind),
			e.Actor.ID, e.Actor.Name, e.TargetID, e.TargetName, strings.Join(details, "; "), e.ClientIP}
		for i := range row {
			row[i] = safeCell(row[i])
		}
		_ = w.Write(row)
	}
	w.Flush()
}

// safeCell keeps a name somebody chose from running as a formula in whoever opens the file.
func safeCell(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r", rune(text[0])) {
		return "'" + text
	}
	return text
}
