package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// providerSourceBody is an http source whose headers carry a credential, which
// is what every real provider connector looks like.
//
// auth is the literal Authorization value, not a token: the read-modify-write
// case has to send back exactly what the API emitted, which is the mask alone
// and not "Bearer <mask>".
func providerSourceBody(name, auth string) string {
	b, _ := json.Marshal(map[string]any{
		"name":      name,
		"kind":      "http",
		"currency":  "BRL",
		"precision": 100,
		"config": map[string]any{
			"url":           "https://api.provedor.com/v1/statement",
			"headers":       map[string]string{"Authorization": auth},
			"allowed_hosts": []string{"api.provedor.com"},
		},
	})
	return string(b)
}

// bearer is the value a client configures.
func bearer(token string) string { return "Bearer " + token }

// TestReconSourceNeverReturnsItsCredential is the leak this was written for.
//
// A source's headers carry the provider's bearer token, and every read endpoint
// used to return the configuration verbatim — a credential in the body of a GET.
// The header name has to survive, because an operator needs to see that one is
// configured; the value must not.
func TestReconSourceNeverReturnsItsCredential(t *testing.T) {
	const token = "tok_live_9f2a7c"
	store := reconciliation.NewMemoryStore()
	router := reconMatchRouter(store, stubCandidates{})

	created := reconDo(t, router, http.MethodPost, "/reconciliation/sources",
		[]byte(providerSourceBody("Provedor", bearer(token))), "application/json")
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	assert.NotContains(t, created.Body.String(), token, "the credential came back on create")

	var out struct {
		SourceID string `json:"source_id"`
	}
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &out))
	require.NotEmpty(t, out.SourceID)

	one := reconDo(t, router, http.MethodGet, "/reconciliation/sources/"+out.SourceID, nil, "")
	require.Equal(t, http.StatusOK, one.Code, one.Body.String())
	assert.NotContains(t, one.Body.String(), token, "the credential came back on read")
	assert.Contains(t, one.Body.String(), "Authorization", "the header name must survive")
	assert.Contains(t, one.Body.String(), reconciliation.SecretMask)

	list := reconDo(t, router, http.MethodGet, "/reconciliation/sources", nil, "")
	require.Equal(t, http.StatusOK, list.Code, list.Body.String())
	assert.NotContains(t, list.Body.String(), token, "the credential came back in the list")

	// What is stored is still the real thing: redaction is on the way out only.
	stored, err := store.Source(t.Context(), out.SourceID)
	require.NoError(t, err)
	assert.Equal(t, "Bearer "+token, stored.Config.Headers["Authorization"],
		"the stored credential must not have been masked in place")
}

// TestReconSourceUpdateKeepsMaskedCredential is the trap redaction creates. A
// client reads the source, changes the name, sends the object back with the mask
// in place. Writing the mask literally would replace a working token with eight
// asterisks, and the failure would only appear on the next pull, as a 401.
func TestReconSourceUpdateKeepsMaskedCredential(t *testing.T) {
	const token = "tok_live_9f2a7c"
	store := reconciliation.NewMemoryStore()
	router := reconMatchRouter(store, stubCandidates{})

	created := reconDo(t, router, http.MethodPost, "/reconciliation/sources",
		[]byte(providerSourceBody("Provedor", bearer(token))), "application/json")
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())

	var out struct {
		SourceID string `json:"source_id"`
	}
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &out))

	// Exactly what a read-modify-write client sends: the redacted body, with one
	// field changed.
	updated := reconDo(t, router, http.MethodPut, "/reconciliation/sources/"+out.SourceID,
		[]byte(providerSourceBody("Provedor renomeado", reconciliation.SecretMask)),
		"application/json")
	require.Equal(t, http.StatusOK, updated.Code, updated.Body.String())
	assert.NotContains(t, updated.Body.String(), token)
	assert.Contains(t, updated.Body.String(), "Provedor renomeado")

	stored, err := store.Source(t.Context(), out.SourceID)
	require.NoError(t, err)
	assert.Equal(t, "Bearer "+token, stored.Config.Headers["Authorization"],
		"the credential was overwritten by the mask")
}

// TestReconSourceUpdateRotatesCredential keeps the guard from blocking the one
// operation it must allow: replacing a leaked or expired token.
func TestReconSourceUpdateRotatesCredential(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := reconMatchRouter(store, stubCandidates{})

	created := reconDo(t, router, http.MethodPost, "/reconciliation/sources",
		[]byte(providerSourceBody("Provedor", bearer("tok_antigo"))), "application/json")
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())

	var out struct {
		SourceID string `json:"source_id"`
	}
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &out))

	rotated := reconDo(t, router, http.MethodPut, "/reconciliation/sources/"+out.SourceID,
		[]byte(providerSourceBody("Provedor", bearer("tok_novo"))), "application/json")
	require.Equal(t, http.StatusOK, rotated.Code, rotated.Body.String())
	assert.NotContains(t, rotated.Body.String(), "tok_novo", "the new credential must not echo back")

	stored, err := store.Source(t.Context(), out.SourceID)
	require.NoError(t, err)
	assert.Equal(t, "Bearer tok_novo", stored.Config.Headers["Authorization"])
}

// TestReconSourceUpdateDoesNotRedirectItsCredential: whoever may edit a source cannot
// read its credential, so they must not be able to have it sent to a place of their own.
func TestReconSourceUpdateDoesNotRedirectItsCredential(t *testing.T) {
	const token = "tok_live_9f2a7c"
	body := func(kind, auth string, change map[string]any) []byte {
		config := map[string]any{
			"url": "https://api.provedor.com/v1/statement", "headers": map[string]string{"Authorization": auth},
			"allowed_hosts": []string{"api.provedor.com", "cdn.provedor.com"},
		}
		for k, v := range change {
			config[k] = v
			if v == nil {
				delete(config, k)
			}
		}
		b, err := json.Marshal(map[string]any{"name": "Provedor", "kind": kind, "currency": "BRL", "precision": 100, "config": config})
		require.NoError(t, err)
		return b
	}
	for name, tc := range map[string]struct {
		kind   string
		change map[string]any
		kept   bool
	}{
		"another host":            {"http", map[string]any{"url": "https://evil.example/x", "allowed_hosts": []string{"evil.example"}}, false},
		"another port":            {"http", map[string]any{"url": "https://api.provedor.com:8443/v1/statement"}, false},
		"no TLS":                  {"http", map[string]any{"url": "http://api.provedor.com/v1/statement"}, false},
		"one more allowed host":   {"http", map[string]any{"allowed_hosts": []string{"api.provedor.com", "cdn.provedor.com", "evil.example"}}, false},
		"one allowed host less":   {"http", map[string]any{"allowed_hosts": []string{"api.provedor.com"}}, false},
		"another kind":            {"stripe", map[string]any{"url": nil}, false},
		"another path":            {"http", map[string]any{"url": "https://api.provedor.com/v2/statement?page=1"}, true},
		"the same, written apart": {"http", map[string]any{"url": "HTTPS://API.provedor.com:443/v1/statement", "allowed_hosts": []string{" CDN.provedor.com", "api.provedor.com"}}, true},
	} {
		t.Run(name, func(t *testing.T) {
			store := reconciliation.NewMemoryStore()
			router := reconMatchRouter(store, stubCandidates{})
			created := reconDo(t, router, http.MethodPost, "/reconciliation/sources", body("http", bearer(token), nil), "application/json")
			require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
			var out struct {
				SourceID string `json:"source_id"`
			}
			require.NoError(t, json.Unmarshal(created.Body.Bytes(), &out))
			path := "/reconciliation/sources/" + out.SourceID
			before, err := store.Source(t.Context(), out.SourceID)
			require.NoError(t, err)

			masked := reconDo(t, router, http.MethodPut, path, body(tc.kind, reconciliation.SecretMask, tc.change), "application/json")
			after, err := store.Source(t.Context(), out.SourceID)
			require.NoError(t, err)
			if tc.kept {
				require.Equal(t, http.StatusOK, masked.Code, masked.Body.String())
				assert.Equal(t, bearer(token), after.Config.Headers["Authorization"])
				return
			}
			require.Equal(t, http.StatusBadRequest, masked.Code, masked.Body.String())
			assert.Contains(t, masked.Body.String(), "Authorization", "it says what to send again")
			assert.Equal(t, before, after, "nothing was saved")

			// With the secret in hand the same change is allowed.
			again := reconDo(t, router, http.MethodPut, path, body(tc.kind, bearer(token), tc.change), "application/json")
			assert.Equal(t, http.StatusOK, again.Code, again.Body.String())
		})
	}
}
