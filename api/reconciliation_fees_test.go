// Licensed under the Business Source License 1.1. See LICENSE.md.

package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSourceFeeContractIsValidatedAndSurvivesAnEdit(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router := reconTestRouter(store)
	src := &reconciliation.Source{Name: "psp", Kind: "file", Currency: "BRL", Precision: 100, Active: true}
	require.NoError(t, store.SaveSource(t.Context(), src))
	path := "/reconciliation/sources/" + src.ID
	put := func(path, body string) *httptest.ResponseRecorder {
		return reconDo(t, router, http.MethodPut, path, []byte(body), "application/json")
	}

	bad := put(path+"/fees", `{"termos_taxa":["taxa"],"meios":[{"nome":"Pix","reconhecer":["pix"],"percentual":"0,99"}]}`)
	assert.Equal(t, http.StatusBadRequest, bad.Code)
	assert.Contains(t, bad.Body.String(), "vírgula")

	good := put(path+"/fees", `{"termos_taxa":["taxa"],"meios":[{"nome":"Pix","reconhecer":["pix"],"percentual":"0.99"}]}`)
	require.Equal(t, http.StatusOK, good.Code, good.Body.String())

	edit := put(path, `{"name":"renamed","kind":"file","currency":"BRL","precision":100}`)
	require.Equal(t, http.StatusOK, edit.Code, edit.Body.String())
	assert.Contains(t, edit.Body.String(), `"percentual":"0.99"`)

	removed := put(path+"/fees", `{"meios":[]}`)
	require.Equal(t, http.StatusOK, removed.Code, removed.Body.String())
	assert.NotContains(t, removed.Body.String(), "fee_contract")
}
