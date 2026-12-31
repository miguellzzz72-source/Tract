package reconciliation

// The words and the totals of the cases, in the language of the report.

import (
	"fmt"
	"maps"
	"math/big"
	"slices"
	"strings"
)

// write fills the title, the explanation and the suggestion of a case.
func (b *caseBuilder) write(c *LocalCase, d *draftCase) {
	money := func(records []*Record) string {
		total := new(big.Int).Abs(sumRecordAmounts(records))
		return FormatLocalMoney(FormatAmount(total, b.precision), c.Currency)
	}
	day := func(r *Record) string { return r.OccurredAt.UTC().Format("02/01/2006") }
	ref := func(r *Record) string {
		if v := strings.TrimSpace(r.Reference); v != "" {
			return " com a referência " + v
		}
		return ""
	}
	moved, noun := "saiu", "saídas"
	if c.MoneyIn {
		moved, noun = "entrou", "entradas"
	}
	capital := strings.ToUpper(moved[:1]) + moved[1:]

	switch d.kind {
	case CaseAmountDiffers:
		c.Title = "Valor diferente"
		c.Explanation = fmt.Sprintf("O livro registra %s, e o extrato mostra %s%s.", money(d.ledger), money(d.statement), ref(d.statement[0]))
		c.Suggestion = "Confirme qual valor está certo. Se a diferença for taxa, lance a taxa."
	case CaseRepeatedInStatement:
		c.Title = capital + " mais de uma vez"
		c.Explanation = fmt.Sprintf("O extrato tem %d %s de %s%s, e o livro explica %d.",
			len(d.statement), noun, money(d.statement[:1]), ref(d.statement[0]), len(d.statement)-len(d.surplus))
		c.Suggestion = "Confirme se foi repetição. Se foi, peça o valor de volta ou devolva; se não foi, lance o que falta."
	case CaseRepeatedInLedger:
		c.Title = "Registrado mais de uma vez"
		c.Explanation = fmt.Sprintf("O livro tem %d registros de %s%s, e o extrato explica %d.",
			len(d.ledger), money(d.ledger[:1]), ref(d.ledger[0]), len(d.ledger)-len(d.surplus))
		c.Suggestion = "Confirme qual registro é o certo e desfaça o que sobra."
	case CaseNotInStatement:
		c.Title = "Registrado, mas não " + moved
		c.Explanation = fmt.Sprintf("O livro registra %s em %s%s, e o extrato não tem essa movimentação.", money(d.ledger), day(d.ledger[0]), ref(d.ledger[0]))
		c.Suggestion = "Confirme se o extrato é da conta e do período certos. Se for, o dinheiro não se moveu."
	case CaseNotInLedger:
		c.Title = capital + " sem registro"
		c.Explanation = fmt.Sprintf("O extrato mostra %s em %s%s, e o livro não tem esse registro.", money(d.statement), day(d.statement[0]), ref(d.statement[0]))
		c.Suggestion = "Descubra a origem e lance o registro que falta."
	case CaseAmbiguous:
		c.Title = "Mais de um registro possível"
		c.Explanation = fmt.Sprintf("O extrato mostra %s em %s, e %d registros do livro combinam igualmente bem.", money(d.statement), day(d.statement[0]), len(d.ledger))
		c.Suggestion = "Confirme qual registro é o certo."
	case CaseDatesApart:
		c.Title = "Datas distantes"
		c.Explanation = fmt.Sprintf("O extrato mostra %s em %s, e o livro registra em %s%s.", money(d.statement), day(d.statement[0]), day(d.ledger[0]), ref(d.statement[0]))
		c.Suggestion = "Confirme que é a mesma operação, e não duas de mesmo valor."
	}
	for _, exc := range d.findings {
		switch {
		case exc.Kind == ExcAmbiguousMatch && d.kind == CaseAmountDiffers:
			c.Explanation += " Outro registro do livro combina igualmente bem."
		case exc.Kind == ExcDateMismatch && d.kind != CaseDatesApart:
			c.Explanation += " As datas também estão distantes."
		}
	}
}

// caseSums adds the differences by direction and side.
type caseSums map[caseSum]*caseTally

type caseSum struct {
	in, unrecorded bool
	currency       string
}

type caseTally struct {
	total *big.Int
	cases int
}

func (s caseSums) add(c LocalCase, unrecorded, unconfirmed *big.Int) {
	for _, side := range []struct {
		amount         *big.Int
		in, unrecorded bool
	}{{unrecorded, c.MoneyIn, true}, {unconfirmed, c.claimedIn, false}} {
		s.count(caseSum{side.in, side.unrecorded, c.Currency}, side.amount, 1)
	}
}

func (s caseSums) count(key caseSum, amount *big.Int, cases int) {
	if amount.Sign() == 0 {
		return
	}
	if s[key] == nil {
		s[key] = &caseTally{total: new(big.Int)}
	}
	s[key].total.Add(s[key].total, amount)
	s[key].cases += cases
}

func (s caseSums) list(precision int) []LocalCaseTotal {
	out := make([]LocalCaseTotal, 0, len(s))
	currencies := map[string]bool{}
	for key := range s {
		currencies[key.currency] = true
	}
	for _, currency := range slices.Sorted(maps.Keys(currencies)) {
		for _, row := range []struct {
			in, unrecorded bool
			label          string
		}{
			{true, false, "Registrado, mas não entrou"},
			{true, true, "Entrou sem explicação no livro"},
			{false, true, "Saiu sem explicação no livro"},
			{false, false, "Registrado, mas não saiu"},
		} {
			if t := s[caseSum{row.in, row.unrecorded, currency}]; t != nil {
				out = append(out, LocalCaseTotal{row.label, FormatAmount(t.total, precision), currency, t.cases})
			}
		}
	}
	return out
}
