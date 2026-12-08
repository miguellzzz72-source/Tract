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
package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/miguellzzz72-source/tract/reconciliation"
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
