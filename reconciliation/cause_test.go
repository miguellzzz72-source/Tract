package reconciliation

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// causesOf runs two files written as "day amount reference description" through the whole
// reconciliation, and gives the causes of the case that has a row with a description.
func causesOf(t *testing.T, l Language, statement, ledger, about string) (*LocalCase, []Cause) {
	t.Helper()
	rows := func(text string) (out []*Record) {
		for i, line := range strings.Split(strings.TrimSpace(text), "\n") {
			part := strings.SplitN(strings.TrimSpace(line), " ", 4)
			require.Len(t, part, 4, line)
			amount, err := ParseAmount(part[1], 100, FormatPlain)
			require.NoError(t, err)
			at, err := time.Parse(time.DateOnly, "2026-12-"+part[0])
			require.NoError(t, err)
			out = append(out, &Record{ExternalID: fmt.Sprint(i), Reference: strings.Trim(part[2], "-"), Description: part[3],
				Amount: amount, Precision: 100, Currency: "BRL", OccurredAt: at})
		}
		return out
	}
	report, err := ReconcileLocal(LocalInput{Statement: rows(statement), Ledger: rows(ledger), Options: LocalOptions{Now: localNow(), Language: l}})
	require.NoError(t, err)
	for i, c := range report.Cases {
		for _, r := range c.Statement {
			if r.Description == about {
				return &report.Cases[i], c.Causes
			}
		}
		for _, r := range c.Ledger {
			if r.Description == about {
				return &report.Cases[i], c.Causes
			}
		}
	}
	return nil, nil
}

func TestCauses(t *testing.T) {
	const sales = `
01 100.37 A1 um
02 250.19 A2 dois
03 80.43 A3 tres
04 61.90 A4 quatro
05 99.11 A5 cinco`
	const paid = `
02 100.37 A1 pix
03 250.19 A2 pix
04 80.43 A3 pix
05 61.90 A4 pix
06 99.11 A5 pix`
	for _, tc := range []struct {
		name, statement, ledger, about string
		kind, certainty, says          string
	}{
		{"a fee the bank names", paid + "\n07 -29.90 - TARIFA PACOTE", sales, "TARIFA PACOTE", CauseFee, CauseProved,
			`O próprio extrato chama esta saída de "TARIFA PACOTE". Ela não está no livro.`},
		{"a word that only looks like a fee", paid + "\n07 -29.90 - Taxation Books", sales, "Taxation Books", "", "", ""},
		{"a refund, by amount", paid + "\n09 -250.19 - ESTORNO PIX", sales, "ESTORNO PIX", CauseRefund, CauseProved,
			"Devolve o pagamento A2, de R$ 250,19, recebido em 03/12/2026."},
		{"part of a sale given back, by reference", paid + "\n09 -50.00 A2 DEVOLUCAO", sales, "DEVOLUCAO", CauseRefund, CauseProved,
			"Devolve R$ 50,00 do pagamento A2, de R$ 250,19, recebido em 03/12/2026."},
		{"a refund of something else", paid + "\n09 -77.77 - ESTORNO PIX", sales, "ESTORNO PIX", CauseRefund, CauseLikely,
			`O próprio extrato chama esta saída de "ESTORNO PIX", mas não achei aqui um pagamento só que ela devolva.`},
		{"a transfer nobody recorded, given back", paid + "\n08 733.21 - TED\n10 -733.21 - DEVOLUCAO TED", sales, "DEVOLUCAO TED", CauseReturned, CauseProved,
			"O mesmo valor tinha entrado em 08/12/2026. Entrou e voltou."},
		{"money that came and went", paid + "\n08 733.21 - TED\n10 -733.21 - VOLTA", sales, "TED", CauseReturned, CauseProved,
			"O mesmo valor saiu em 10/12/2026. Entrou e voltou."},
		{"two days of sales in one deposit", paid + "\n12 731.58 - REPASSE", sales + "\n09 210.33 B1 x\n09 180.27 B2 y\n10 340.98 B3 z", "REPASSE",
			CausePaidTogether, CauseProved, "Este depósito paga 3 vendas de uma vez. Somadas, elas dão R$ 731,58."},
		{"all but one of them", paid + "\n12 731.58 - REPASSE", sales + "\n09 210.33 B1 x\n09 180.27 B2 y\n10 340.98 B3 z\n10 45.67 B4 fora", "REPASSE",
			CausePaidTogether, CauseProved, "Só a venda B4, de R$ 45,67, ficou de fora."},
		{"a sale paid with others", paid + "\n12 731.58 - REPASSE", sales + "\n09 210.33 B1 x\n09 180.27 B2 y\n10 340.98 B3 z", "z",
			CausePaidTogether, CauseProved, "O depósito de R$ 731,58 em 12/12/2026 paga esta venda e mais 2."},
		{"digits swapped", paid + "\n09 15847.31 - PIX GRANDE", sales + "\n08 18547.31 - venda grande", "PIX GRANDE", CauseTyping, CauseProved,
			"O livro tem R$ 18.547,31 em 08/12/2026, e o extrato tem R$ 15.847,31 em 09/12/2026. Dois algarismos estão trocados."},
		{"the comma in the wrong place", paid + "\n09 1847.31 - PIX GRANDE", sales + "\n08 18473.10 - venda grande", "PIX GRANDE", CauseTyping, CauseProved,
			"A vírgula está no lugar errado."},
		{"in the wrong direction", paid + "\n09 -1847.31 - PAGAMENTO", sales + "\n09 1847.31 - lancado errado", "PAGAMENTO", CauseOpposite, CauseProved,
			"O livro tem o mesmo valor no sentido oposto, em 09/12/2026."},
		{"two sales paid at once", paid + "\n09 731.28 C1 DUAS", sales + "\n08 400.11 C1 primeira\n08 331.17 C2 segunda", "DUAS", CausePaidTogether, CauseProved,
			"O que passa desta venda são R$ 331,17, o valor exato da venda C2."},
		{"one of three", paid + "\n09 411.11 C1 PARCELA", sales + "\n08 1233.33 C1 parcelada", "PARCELA", CauseInstallment, CauseProved,
			"O pagamento é a venda dividida em 3. Faltam R$ 822,22 das outras parcelas."},
		{"a fee kept from the sale", paid + "\n09 479.23 C1 CARTAO", sales + "\n08 499.99 C1 cartao", "CARTAO", CauseFeeWithheld, CauseLikely,
			"Chegaram R$ 20,76 a menos, que é 4,15% da venda."},
		{"nothing to say", paid + "\n09 612.45 - PIX RECEBIDO", sales, "PIX RECEBIDO", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			found, causes := causesOf(t, Portuguese, tc.statement, tc.ledger, tc.about)
			require.NotNil(t, found, "the case is there")
			if tc.kind == "" {
				assert.Empty(t, causes)
				return
			}
			require.NotEmpty(t, causes)
			assert.Equal(t, tc.kind, causes[0].Kind, causes[0].Explanation)
			assert.Equal(t, tc.certainty, causes[0].Certainty)
			assert.Contains(t, causes[0].Explanation, tc.says)
			assert.NotEmpty(t, causes[0].Title)
			assert.NotEmpty(t, causes[0].Suggestion)
		})
	}

	c, causes := causesOf(t, English, paid+"\n12 731.58 - REPASSE", sales+"\n09 210.33 B1 x\n09 180.27 B2 y\n10 340.98 B3 z", "REPASSE")
	require.NotEmpty(t, causes)
	assert.Equal(t, "This deposit pays 3 sales at once. Together they are R$731.58.", causes[0].Explanation)
	assert.Equal(t, 3, causes[0].LedgerCount)
	assert.Len(t, causes[0].Findings, 3, "deciding the deposit may close its three sales")
	assert.NotContains(t, causes[0].Findings, c.Findings[0])

	_, causes = causesOf(t, Portuguese, paid+"\n12 731.58 - REPASSE", sales+"\n09 210.33 B1 x\n09 180.27 B2 y\n10 340.98 B3 z", "z")
	require.NotEmpty(t, causes)
	assert.Empty(t, causes[0].Findings, "one sale does not close the deposit of the others")
}

// The report shows the cause with the rows that prove it, in place of the general advice.
func TestReportShowsTheCause(t *testing.T) {
	c := LocalCase{Title: "No extrato, não no livro", Suggestion: "Descubra a origem.", Causes: []Cause{{
		Certainty: CauseProved, Title: "Várias vendas", Explanation: "Paga <3> vendas.", Suggestion: "Ligue.",
		Ledger: []LocalEntry{{Reference: "B1", Amount: "10.00", Currency: "BRL"}}, LedgerCount: 30}}}
	html := string(renderCaseRows(Portuguese, []LocalCase{c}))
	for _, want := range []string{"Causa provada", "Paga &lt;3&gt; vendas.", "Ligue.", "B1", "e mais 29"} {
		assert.Contains(t, html, want)
	}
	assert.NotContains(t, html, "Descubra a origem.")
	c.Causes[0].Certainty = CauseLikely
	assert.Contains(t, string(renderCaseRows(English, []LocalCase{c})), "Likely cause")
	c.Causes = nil
	assert.Contains(t, string(renderCaseRows(Portuguese, []LocalCase{c})), "Descubra a origem.")
}

// The end of the statement is not proof that a sale will not be paid.
func TestASaleThatMayStillArrive(t *testing.T) {
	const sales, paid = `
01 100.37 A1 um
02 250.19 A2 dois
03 80.43 A3 tres
04 61.90 A4 quatro
05 99.11 A5 cinco
06 512.77 A6 recente
02 318.55 A7 antiga`, `
03 100.37 A1 pix
04 250.19 A2 pix
05 80.43 A3 pix
06 61.90 A4 pix
07 99.11 A5 pix`
	_, recent := causesOf(t, Portuguese, paid, sales, "recente")
	require.Len(t, recent, 1)
	assert.Equal(t, CauseStillToCome, recent[0].Kind)
	assert.Equal(t, "O extrato termina em 07/12/2026, e as outras vendas levaram até 2 dias para cair.", recent[0].Explanation)
	_, old := causesOf(t, Portuguese, paid, sales, "antiga")
	assert.Empty(t, old)
}

// Files where nothing matches must not take forever.
func TestCausesGiveUpOnAHopelessFile(t *testing.T) {
	m := &invented{rng: newRand(1), truth: map[string]string{}, start: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}
	for i := range 15_000 {
		m.sale(i%28, m.price(), fmt.Sprintf("V%d", i), "")
		m.line(i%28, m.price(), fmt.Sprintf("E%d", i), "PIX", "")
	}
	b := draftCases(m.statement, m.ledger, nil, nil, 100)
	for _, r := range append(append([]*Record{}, m.statement...), m.ledger...) {
		r.ID = r.ExternalID
	}
	started := time.Now()
	in := newInvestigator(b, m.statement, m.ledger)
	for _, line := range m.statement[:3000] {
		in.of(&draftCase{kind: CaseNotInLedger, statement: []*Record{line}})
	}
	assert.Less(t, time.Since(started), 20*time.Second)
}
