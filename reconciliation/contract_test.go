package reconciliation

import (
	"errors"
	"math/big"
	"strings"
	"testing"
)

const testContract = `{
  "termos_taxa": ["taxa", "tarifa"],
  "feriados": ["2026-11-02", "2026-11-20"],
  "meios": [
    {"nome": "Pix", "reconhecer": ["pix recebido"], "percentual": "0.99",
     "fixo": "0.00", "minimo": "0.49", "prazo_dias": 1, "dias": "corridos"},
    {"nome": "Cartão de crédito", "reconhecer": ["cartão de crédito"],
     "percentual": "3.99", "fixo": "0.39", "prazo_dias": 30, "dias": "corridos"}
  ]
}`

func mustContract(t *testing.T, data string) *Contract {
	t.Helper()
	c, err := ParseContract([]byte(data), 100)
	if err != nil {
		t.Fatalf("ParseContract: %v", err)
	}
	return c
}

func TestParseContractFields(t *testing.T) {
	c := mustContract(t, `{
	  "termos_taxa": [" Tarifá "],
	  "feriados": ["2026-11-02"],
	  "meios": [
	    {"nome": "Boleto", "reconhecer": ["BOLETO"], "percentual": "0", "dias": "uteis", "prazo_dias": 2},
	    {"nome": "TED", "reconhecer": ["ted"], "percentual": "1"}
	  ]
	}`)
	if len(c.FeeTerms) != 1 || c.FeeTerms[0] != "tarifa" {
		t.Errorf("FeeTerms = %q", c.FeeTerms)
	}
	if !c.Holidays["2026-11-02"] {
		t.Errorf("Holidays = %v", c.Holidays)
	}
	boleto, ted := c.Methods[0], c.Methods[1]
	if boleto.Terms[0] != "boleto" || !boleto.BusinessDays || boleto.TermDays == nil || *boleto.TermDays != 2 {
		t.Errorf("boleto = %+v", boleto)
	}
	if ted.BusinessDays || ted.TermDays != nil || ted.Fixed.Sign() != 0 || ted.Min.Sign() != 0 || ted.RateBps != 100 {
		t.Errorf("ted = %+v", ted)
	}
}

func TestExpectedFee(t *testing.T) {
	c := mustContract(t, testContract)
	half := mustContract(t, `{"termos_taxa":["taxa"],"meios":[{"nome":"x","reconhecer":["x"],"percentual":"1.00"}]}`)
	for _, tc := range []struct {
		method      ContractMethod
		gross, want int64
	}{
		{c.Methods[0], 9900, 98},
		{c.Methods[0], 990, 49},
		{c.Methods[1], 19990, 837},
		{half.Methods[0], 150, 2},
	} {
		got := tc.method.ExpectedFee(big.NewInt(tc.gross))
		if got.Int64() != tc.want {
			t.Errorf("%s ExpectedFee(%d) = %s, want %d", tc.method.Name, tc.gross, got, tc.want)
		}
	}
}

func TestMethodFor(t *testing.T) {
	c := mustContract(t, testContract)
	for description, want := range map[string]string{
		"PIX RECEBIDO - Pedido #1":      "Pix",
		"Cartao de Credito - Pedido #2": "Cartão de crédito",
		"Transferência":                 "",
	} {
		m, ok := c.MethodFor(description)
		if ok != (want != "") || m.Name != want {
			t.Errorf("MethodFor(%q) = %q, %v; want %q", description, m.Name, ok, want)
		}
	}

	overlap := mustContract(t, `{"termos_taxa":["taxa"],"meios":[
	  {"nome":"A","reconhecer":["cartão"],"percentual":"1"},
	  {"nome":"B","reconhecer":["cartão de crédito"],"percentual":"2"}]}`)
	if m, ok := overlap.MethodFor("Cartão de crédito"); !ok || m.Name != "B" {
		t.Errorf("longest term: got %q, %v; want B", m.Name, ok)
	}

	tie := mustContract(t, `{"termos_taxa":["taxa"],"meios":[
	  {"nome":"A","reconhecer":["pix"],"percentual":"1"},
	  {"nome":"B","reconhecer":["PIX"],"percentual":"2"}]}`)
	if m, ok := tie.MethodFor("pix recebido"); ok {
		t.Errorf("same term in two methods: got %q, want none", m.Name)
	}
}

func TestParseContractRejects(t *testing.T) {
	const method = `{"nome":"Pix","reconhecer":["pix"],"percentual":"0.99"}`
	wrap := func(m string) string { return `{"termos_taxa":["taxa"],"meios":[` + m + `]}` }
	for name, tc := range map[string]struct {
		data string
		want []string
	}{
		"unknown field":    {wrap(`{"nome":"Pix","reconhecer":["pix"],"percentual":"1","taxa":"1"}`), []string{"taxa"}},
		"comma decimal":    {wrap(`{"nome":"Pix","reconhecer":["pix"],"percentual":"0,99"}`), []string{"percentual", "ponto"}},
		"comma fixed":      {wrap(`{"nome":"Pix","reconhecer":["pix"],"percentual":"1","fixo":"0,39"}`), []string{"fixo", "ponto"}},
		"missing rate":     {wrap(`{"nome":"Pix","reconhecer":["pix"]}`), []string{"percentual"}},
		"negative rate":    {wrap(`{"nome":"Pix","reconhecer":["pix"],"percentual":"-1"}`), []string{"percentual"}},
		"negative fixed":   {wrap(`{"nome":"Pix","reconhecer":["pix"],"percentual":"1","fixo":"-0.01"}`), []string{"fixo"}},
		"negative minimum": {wrap(`{"nome":"Pix","reconhecer":["pix"],"percentual":"1","minimo":"-1"}`), []string{"minimo"}},
		"negative term":    {wrap(`{"nome":"Pix","reconhecer":["pix"],"percentual":"1","prazo_dias":-1}`), []string{"prazo_dias"}},
		"no name":          {wrap(`{"reconhecer":["pix"],"percentual":"1"}`), []string{"nome"}},
		"no terms":         {wrap(`{"nome":"Pix","percentual":"1"}`), []string{"reconhecer"}},
		"blank term":       {wrap(`{"nome":"Pix","reconhecer":[" "],"percentual":"1"}`), []string{"reconhecer"}},
		"no methods":       {`{"termos_taxa":["taxa"],"meios":[]}`, []string{"meios"}},
		"bad day kind":     {wrap(`{"nome":"Pix","reconhecer":["pix"],"percentual":"1","dias":"semanas"}`), []string{"dias"}},
		"bad holiday":      {`{"termos_taxa":["taxa"],"feriados":["02/11/2026"],"meios":[` + method + `]}`, []string{"feriados"}},
		"no fee terms":     {`{"meios":[` + method + `]}`, []string{"termos_taxa"}},
		"blank fee term":   {`{"termos_taxa":[""],"meios":[` + method + `]}`, []string{"termos_taxa"}},
		"trailing data":    {wrap(method) + `{}`, nil},
		"not json":         {`nope`, nil},
	} {
		c, err := ParseContract([]byte(tc.data), 100)
		if err == nil || c != nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if !errors.Is(err, ErrInvalidSource) {
			t.Errorf("%s: %v does not wrap ErrInvalidSource", name, err)
		}
		for _, w := range tc.want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: %q does not mention %q", name, err, w)
			}
		}
	}
}

func TestParseContractBOM(t *testing.T) {
	mustContract(t, "\ufeff"+testContract)
}

// An absurd term would walk the calendar one day at a time, apparently forever.
func TestParseContractCapsTerm(t *testing.T) {
	contract := func(days string) []byte {
		return []byte(`{"termos_taxa":["taxa"],"meios":[{"nome":"Pix","reconhecer":["pix"],"percentual":"1","prazo_dias":` + days + `}]}`)
	}
	if _, err := ParseContract(contract("3650"), 100); err != nil {
		t.Errorf("3650: %v", err)
	}
	for _, days := range []string{"3651", "2000000000"} {
		_, err := ParseContract(contract(days), 100)
		if !errors.Is(err, ErrInvalidSource) || !strings.Contains(err.Error(), "prazo_dias não pode passar de 3650") {
			t.Errorf("%s: err = %v", days, err)
		}
	}
}

// The person writing the contract reads Portuguese, not Go's decoder.
func TestParseContractErrorsInPortuguese(t *testing.T) {
	for name, tc := range map[string]struct{ rate, want string }{
		"number":         {`,"percentual":0.99`, `meios.percentual: deve ser um texto entre aspas`},
		"missing":        {``, `meio "Pix": percentual é obrigatório`},
		"empty":          {`,"percentual":""`, `meio "Pix": percentual é obrigatório`},
		"three decimals": {`,"percentual":"0.999"`, `meio "Pix": percentual: use um número de 0 a 100 com no máximo duas casas decimais`},
		"negative":       {`,"percentual":"-1"`, `meio "Pix": percentual: use um número de 0 a 100`},
	} {
		_, err := ParseContract([]byte(`{"termos_taxa":["taxa"],"meios":[{"nome":"Pix","reconhecer":["pix"]`+tc.rate+`}]}`), 100)
		if !errors.Is(err, ErrInvalidSource) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want it to mention %q", name, err, tc.want)
		}
	}
}
