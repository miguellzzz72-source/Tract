package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/pager"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The operator hears of a new account and of a payment to check, once each, and the message,
// which passes through somebody else's server, says nothing about who it is.
func TestTheOperatorIsTold(t *testing.T) {
	var mu sync.Mutex
	var heard []string
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var m struct{ Title, Message string }
		_ = json.NewDecoder(r.Body).Decode(&m)
		mu.Lock()
		defer mu.Unlock()
		heard = append(heard, m.Title+": "+m.Message)
	}))
	t.Cleanup(server.Close)
	phone, err := pager.New(server.URL+"/tract-a8f3kq92mzx7", "", true)
	require.NoError(t, err)

	w := signupWorld(t)
	w.router = NewAPI(w.core).WithReconciliation(w.stores).WithConsole(w.console).WithBilling(billing.NewService(billing.NewMemoryStore(), billing.Config{
		SignupEnabled: true, Pix: &billing.PixReceiver{Key: "chave@exemplo.com", Name: "Joao", City: "Recife"}})).WithPager(phone).Router()

	customer := &browser{w: w, address: "10.7.0.9"}
	assert.NotEqual(t, http.StatusCreated, customer.do(http.MethodPost, consoleSignup, signupBody("bia@loja.com", "curta")).Code)
	rec := customer.do(http.MethodPost, consoleSignup, signupBody("bia@loja.com", consolePassword))
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	customer.adopt(t, rec)
	phone.Wait()
	assert.Equal(t, []string{"Conta nova no Tract: Uma empresa acabou de criar conta."}, heard, "a refused signup is not news")

	rec = customer.do(http.MethodPost, "/billing/checkout", `{"plan_id":"starter","interval":"monthly","payer":{"name":"Loja da Bia","email":"bia@loja.com"}}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var billed struct {
		Invoices []struct {
			ID string `json:"charge_id"`
		} `json:"invoices"`
	}
	require.NoError(t, json.Unmarshal(customer.do(http.MethodGet, "/billing/invoices", "").Body.Bytes(), &billed))
	require.Len(t, billed.Invoices, 1)
	for range 2 {
		assert.Equal(t, http.StatusNoContent, customer.do(http.MethodPost, "/billing/invoices/"+billed.Invoices[0].ID+"/claim", "").Code)
	}
	phone.Wait()
	require.Len(t, heard, 2, "saying it twice is one message")
	assert.Equal(t, "Pix para conferir: Um cliente diz que pagou R$ 497,00 pelo plano Starter. Veja no banco e confirme em Plano e uso.", heard[1])
}

func TestReais(t *testing.T) {
	for cents, want := range map[int64]string{49700: "R$ 497,00", 149705: "R$ 1.497,05", 123456789: "R$ 1.234.567,89", 7: "R$ 0,07"} {
		assert.Equal(t, want, reais(cents))
	}
}
