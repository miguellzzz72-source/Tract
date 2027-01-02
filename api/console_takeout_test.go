package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/audit"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/internal/takeout"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type takeoutFunc func(ctx context.Context, w io.Writer, o takeout.Options) error

func (f takeoutFunc) Write(ctx context.Context, w io.Writer, o takeout.Options) error {
	return f(ctx, w, o)
}

func TestOwnerDownloadsTheWholeAccount(t *testing.T) {
	const path = "/console/export"
	w := newIsolationWorld(t, nil, false)
	log := &audit.MemoryStore{}
	var asked []string
	broken := errors.New("postgres: secret detail")
	var fails error
	w.router = NewAPI(w.core).WithReconciliation(w.stores).WithReconciliationLedger(w.ledger).WithConsole(w.console).WithAudit(log).WithWebhooks(w.webhooks).
		WithBilling(billing.NewService(billing.NewMemoryStore(), billing.Config{DefaultOwner: "operator_" + w.tag, SignupEnabled: true})).
		WithTakeout(takeoutFunc(func(_ context.Context, out io.Writer, o takeout.Options) error {
			asked = append(asked, o.OwnerID)
			_, _ = io.WriteString(out, "zip of "+o.OwnerID)
			return fails
		})).Router()
	mine, other := w.signUp(t, "a", "7331"), w.signUp(t, "b", "2112")
	owner := w.signIn(t, mine.owner, "dona@cliente.com", consoleauth.RoleOwner)
	finance := w.signIn(t, mine.owner, "fin@cliente.com", consoleauth.RoleFinance)
	stranger := w.signIn(t, other.owner, "dono@outro.com", consoleauth.RoleOwner)

	rec := owner.do(http.MethodGet, path, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "zip of "+mine.owner, rec.Body.String())
	assert.Equal(t, "application/zip", rec.Header().Get("Content-Type"))
	assert.Regexp(t, `^attachment; filename="tract-dados-\d{4}-\d\d-\d\d\.zip"$`, rec.Header().Get("Content-Disposition"))
	assert.Equal(t, "zip of "+other.owner, stranger.do(http.MethodGet, path, "").Body.String())

	// Only an owner, and never a key: it is everything the company has.
	assertErrorCode(t, finance.do(http.MethodGet, path, ""), http.StatusForbidden, apierror.ErrAuthInsufficientPermissions)
	assertErrorCode(t, w.do(http.MethodGet, path, mine.key, "", "", nil), http.StatusForbidden, apierror.ErrAuthUnknownResource)
	assert.Equal(t, []string{mine.owner, other.owner}, asked)

	events, err := log.Events(context.Background(), audit.Query{OwnerID: mine.owner, Limit: 10})
	require.NoError(t, err)
	require.NotEmpty(t, events)
	assert.Equal(t, "account.exported", events[0].Action)

	takeoutTurn <- struct{}{}
	assertErrorCode(t, owner.do(http.MethodGet, path, ""), http.StatusConflict, apierror.ErrConExportBusy)
	<-takeoutTurn

	// Half a file is never handed over as a whole one.
	fails = broken
	rec = owner.do(http.MethodGet, path, "")
	assertErrorCode(t, rec, http.StatusInternalServerError, apierror.ErrGenInternal)
	assert.NotContains(t, rec.Body.String(), "secret detail")
	assert.NotContains(t, rec.Body.String(), "zip of")
}
