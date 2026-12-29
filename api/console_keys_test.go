package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func keyBody(name, scope string) string {
	return fmt.Sprintf(`{"name":%q,"owner":"default","scopes":[%q],"expires_at":%q}`,
		name, scope, time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
}

// userID is who the browser is signed in as.
func (b *browser) userID(t *testing.T) string {
	t.Helper()
	var me struct {
		User struct {
			ID string `json:"user_id"`
		} `json:"user"`
	}
	require.NoError(t, json.Unmarshal(b.do(http.MethodGet, "/console/auth/me", "").Body.Bytes(), &me))
	require.NotEmpty(t, me.User.ID)
	return me.User.ID
}

// TestKeysOfAPersonWhoLostAccess: a key outlives the session that created it, so it has
// to go when its creator does.
func TestKeysOfAPersonWhoLostAccess(t *testing.T) {
	for name, tc := range map[string]struct {
		change  string
		master  bool
		revoked bool
	}{
		"deactivated":               {`{"disabled":true}`, false, true},
		"demoted":                   {`{"role":"finance"}`, false, true},
		"password reset":            {`{"password":"outra senha bem longa"}`, false, true},
		"password reset, by master": {`{"password":"outra senha bem longa"}`, true, true},
		"renamed":                   {`{"name":"Bia"}`, false, false},
		"still an owner":            {`{"role":"owner","disabled":false}`, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			w := newIsolationWorld(t, nil, false)
			ana := w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
			bia := w.signIn(t, reconciliation.DefaultOwner, "bia@empresa.com", consoleauth.RoleOwner)
			create := func(rec *httptest.ResponseRecorder) string {
				require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
				return stringField(t, rec.Body.Bytes(), "key")
			}
			use := func(key string) int {
				return w.do(http.MethodGet, "/reconciliation/sources", key, "", "", nil).Code
			}
			body := keyBody("erp", "reconciliation:read")
			hers := []string{create(bia.do(http.MethodPost, "/api-keys", body)), create(bia.do(http.MethodPost, "/api-keys", body))}
			others := []string{create(ana.do(http.MethodPost, "/api-keys", body)),
				create(w.do(http.MethodPost, "/api-keys", isolationMasterKey, body, "", nil))}

			path := "/console/users/" + bia.userID(t)
			change := func() *httptest.ResponseRecorder { return ana.do(http.MethodPut, path, tc.change) }
			if tc.master {
				change = func() *httptest.ResponseRecorder {
					return w.do(http.MethodPut, path, isolationMasterKey, tc.change, "", nil)
				}
			}
			rec := change()
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			want := http.StatusOK
			if tc.revoked {
				want = http.StatusUnauthorized
				assert.Contains(t, rec.Body.String(), `"revoked_keys":["api_key_`)
			}
			for _, key := range hers {
				assert.Equal(t, want, use(key))
			}
			for _, key := range others {
				assert.Equal(t, http.StatusOK, use(key), "somebody else's key")
			}
		})
	}
}

// TestKeyCreatedWhileLosingAccess: the request was allowed, and then its author was not.
func TestKeyCreatedWhileLosingAccess(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	bia := w.signIn(t, reconciliation.DefaultOwner, "bia@empresa.com", consoleauth.RoleOwner)
	id, viewer := bia.userID(t), consoleauth.RoleViewer
	w.keys.created = func() {
		_, err := w.console.UpdateUser(t.Context(), reconciliation.DefaultOwner, id, consoleauth.UserChange{Role: &viewer})
		require.NoError(t, err)
	}
	rec := bia.do(http.MethodPost, "/api-keys", keyBody("erp", "reconciliation:read"))
	assertErrorCode(t, rec, http.StatusUnauthorized, apierror.ErrAuthSessionExpired)
	require.Len(t, w.keys.keys, 1)
	assert.True(t, w.keys.keys[0].IsRevoked)
	assert.NotContains(t, rec.Body.String(), w.keys.keys[0].Key)
}

func TestOwnPasswordChangeKeepsTheKeys(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	b := w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	rec := b.do(http.MethodPost, "/api-keys", keyBody("erp", "reconciliation:read"))
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	key := stringField(t, rec.Body.Bytes(), "key")
	rec = b.do(http.MethodPost, "/console/auth/password", `{"current_password":"`+consolePassword+`","new_password":"outra senha bem longa"}`)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	assert.Equal(t, http.StatusOK, w.do(http.MethodGet, "/reconciliation/sources", key, "", "", nil).Code)
}

// TestConsoleKeysDoNotManageKeys: such a key could create others, which nobody would
// know to revoke with the person.
func TestConsoleKeysDoNotManageKeys(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	b := w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	for _, scope := range []string{"api-keys:read", "api-keys:write", "api-keys:delete", "api-keys:*", "*:*", "*:delete"} {
		assertErrorCode(t, b.do(http.MethodPost, "/api-keys", keyBody("erp", scope)), http.StatusForbidden, apierror.ErrAuthScopeEscalation)
	}
	for _, scope := range []string{"reconciliation:read", "reconciliation:write"} {
		assert.Equal(t, http.StatusCreated, b.do(http.MethodPost, "/api-keys", keyBody("erp", scope)).Code, scope)
	}
	assert.Equal(t, http.StatusCreated,
		w.do(http.MethodPost, "/api-keys", isolationMasterKey, keyBody("erp", "api-keys:write"), "", nil).Code, "the API is as it was")
}

// TestKeysAreNotNamedLikePeople: "console:<email>" next to a decision means that person
// was signed in.
func TestKeysAreNotNamedLikePeople(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	b := w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	for _, name := range []string{"console:ana@empresa.com", " Console:x", "CONSOLE:", "\u200bconsole:x", "console :x"} {
		body := keyBody(name, "reconciliation:read")
		assertErrorCode(t, b.do(http.MethodPost, "/api-keys", body), http.StatusBadRequest, apierror.ErrGenValidation)
		assertErrorCode(t, w.do(http.MethodPost, "/api-keys", isolationMasterKey, body, "", nil), http.StatusBadRequest, apierror.ErrGenValidation)
	}
	for _, name := range []string{"console", "erp console: prod"} {
		assert.Equal(t, http.StatusCreated, b.do(http.MethodPost, "/api-keys", keyBody(name, "reconciliation:read")).Code, name)
	}
}
