package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/audit"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (b *browser) sendFile(t *testing.T, path, name, content string) (int, string) {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", name)
	require.NoError(t, err)
	_, _ = part.Write([]byte(content))
	require.NoError(t, form.Close())
	rec := b.request(http.MethodPost, path, body.String(), map[string]string{"Content-Type": form.FormDataContentType()})
	return rec.Code, rec.Body.String()
}

func TestStatementConfirmsPayments(t *testing.T) {
	log := &audit.MemoryStore{}
	w := auditedWorld(t, log)
	operator := w.signIn(t, reconciliation.DefaultOwner, "eu@tract.com", consoleauth.RoleOwner)
	customer := w.signIn(t, "acct_a", "dona@loja.com", consoleauth.RoleOwner)
	require.Equal(t, http.StatusCreated, customer.do(http.MethodPost, "/billing/checkout", `{"plan_id":"starter","payer":{"name":"Padaria Central","email":"f@loja.com"}}`).Code)
	var billed struct {
		Invoices []struct {
			ID  string `json:"charge_id"`
			Due string `json:"due"`
		} `json:"invoices"`
	}
	require.NoError(t, json.Unmarshal(customer.do(http.MethodGet, "/billing/invoices", "").Body.Bytes(), &billed))
	id, today := billed.Invoices[0].ID, billed.Invoices[0].Due[:10]
	y, m, d := today[:4], today[5:7], today[8:10]

	type answer struct {
		Suggestions []struct {
			Confidence string
			Line       struct{ ID, Text string }
			Receipt    struct {
				ID string `json:"charge_id"`
			}
		}
		Deposits, Unread int
	}
	read := func(name, content string) (out answer) {
		t.Helper()
		code, body := operator.sendFile(t, "/billing/receipts/statement", name, content)
		require.Equal(t, http.StatusOK, code, "%s: %s", name, body)
		require.NoError(t, json.Unmarshal([]byte(body), &out))
		return out
	}
	files := map[string]string{
		"extrato.ofx": fmt.Sprintf("OFXHEADER:100\nDATA:OFXSGML\nCHARSET:1252\n\n<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>BRL<BANKTRANLIST>"+
			"<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>%s%s%s120000[-3:BRT]<TRNAMT>497.00<FITID>1<MEMO>PIX RECEBIDO %s</STMTTRN>"+
			"<STMTTRN><TRNTYPE>DEBIT<DTPOSTED>%s%s%s<TRNAMT>-80.10<FITID>2<MEMO>Conta de luz SEGREDO</STMTTRN>"+
			"</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>", y, m, d, id, y, m, d),
		"extrato.csv": fmt.Sprintf("Extrato conta corrente\nPeríodo: hoje\n\nData;Histórico;Valor;Saldo\n%s/%s/%s;Pix recebido de PADARIA CENTRAL;1.000,00;1.000,00\n"+
			"%s/%s/%s;Pix recebido %s;497,00;1.497,00\n%s/%s/%s;Tarifa SEGREDO;-12,90;1.484,10\n", d, m, y, d, m, y, id, d, m, y),
	}
	var line string
	for name, content := range files {
		got := read(name, content)
		require.Len(t, got.Suggestions, 1, name)
		assert.Equal(t, "certain", got.Suggestions[0].Confidence, name)
		assert.Equal(t, id, got.Suggestions[0].Receipt.ID, name)
		line = got.Suggestions[0].Line.ID
		_, body := operator.sendFile(t, "/billing/receipts/statement", name, content)
		assert.NotContains(t, body, "SEGREDO", "lines that pay no charge stay out of the answer")
	}
	assert.Equal(t, "likely", read("x.csv", fmt.Sprintf("data;descricao;valor\n%s/%s/%s;PIX PADARIA CENTRAL;497,00\n", d, m, y)).Suggestions[0].Confidence)

	for name, content := range map[string]string{"foto.png": "\x89PNG\r\n\x1a\n\x00\x00", "vazio.csv": "", "x.csv": "a;b\n1;2\n", "x.ofx": "OFXHEADER:100"} {
		code, body := operator.sendFile(t, "/billing/receipts/statement", name, content)
		assert.Equal(t, http.StatusBadRequest, code, name)
		assert.Contains(t, body, string(apierror.ErrBillStatementUnreadable), name)
	}
	code, _ := operator.sendFile(t, "/billing/receipts/statement", "x.csv", strings.Repeat("x", statementLimit+10))
	assert.Equal(t, http.StatusRequestEntityTooLarge, code)

	pay := fmt.Sprintf(`{"payments":[{"charge_id":%q,"line":%q},{"charge_id":"TRACTX","line":%q}]}`, id, line, line)
	code, _ = customer.sendFile(t, "/billing/receipts/statement", "x.csv", files["extrato.csv"])
	assert.Equal(t, http.StatusForbidden, code)
	assert.Equal(t, http.StatusForbidden, customer.do(http.MethodPost, "/billing/receipts/confirm", pay).Code)
	assert.Equal(t, http.StatusForbidden, operator.request(http.MethodPost, "/billing/receipts/confirm", pay, map[string]string{middleware.CSRFHeader: ""}).Code)

	rec := operator.do(http.MethodPost, "/billing/receipts/confirm", pay)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, fmt.Sprintf(`{"confirmed":[%q],"refused":[{"charge_id":"TRACTX","reason":"not_open"}]}`, id), rec.Body.String())
	assert.Contains(t, customer.do(http.MethodGet, "/billing/subscription", "").Body.String(), `"status":"active"`)
	assert.Equal(t, http.StatusBadRequest, operator.do(http.MethodPost, "/billing/receipts/confirm", `{"payments":[]}`).Code)
	// Nothing was confirmed the second time, so there is nothing to write down.
	require.Equal(t, http.StatusOK, operator.do(http.MethodPost, "/billing/receipts/confirm", pay).Code)

	events := activityOf(t, operator, "?kind=billing").Events
	require.Len(t, events, 1)
	assert.Equal(t, "billing.payments_confirmed", events[0].Action)
	assert.Equal(t, map[string]string{"payments": "1"}, events[0].Details)
	mine := activityOf(t, customer, "?kind=billing").Events
	assert.Equal(t, audit.Operator, mine[0].Actor.Kind)
}
