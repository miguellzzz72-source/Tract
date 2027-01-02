package reconciliation

// The searches behind cause.go. Each one returns nil when it has nothing to say.

import (
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"time"
)

// What the bank writes, folded by foldText. Whole words: "taxation" is not a fee.
var (
	feeWords    = regexp.MustCompile(`\b(tarifas?|taxas?|iof|fees?|encargos?|anuidade|cesta de servicos|manutencao de conta)\b`)
	refundWords = regexp.MustCompile(`\b(estornos?|estornad[oa]|devoluc(ao|oes)|devolvid[oa]|reembolsos?|chargebacks?|contestac(ao|oes)|refunds?|refunded|reversals?)\b`)
)

// findLumps looks for deposits that pay whole days of sales at once, whole or with the fee the
// other sales show, and with at most one sale of those days left out. Only whole days: a
// provider pays what was sold, and not a choice of it.
func (in *investigator) findLumps() {
	for _, line := range in.lines {
		if line.Amount.Sign() <= 0 {
			continue
		}
		hit := in.lumpOf(line)
		if hit == nil {
			continue
		}
		taken := false
		for _, e := range hit.sales {
			taken = taken || in.paidBy[e.ID] != nil
		}
		if taken {
			continue
		}
		in.payers[line.ID] = hit
		for _, e := range hit.sales {
			in.paidBy[e.ID] = hit
		}
	}
}

// lumpOf looks first among the sales nobody claimed, and then also among those that were paired
// by their amount alone.
func (in *investigator) lumpOf(line *Record) *lump {
	paying := func(entries []*Record) (sales []*Record) {
		for _, e := range entries {
			if days := daysBetween(e.OccurredAt, line.OccurredAt); e.Amount.Sign() > 0 && e.Currency == line.Currency && days >= 0 && days <= lumpDays {
				sales = append(sales, e)
			}
		}
		return sales
	}
	if !in.look(len(in.entries) + len(in.loose)) {
		return nil
	}
	free, loose := paying(in.entries), paying(in.loose)
	if len(free) == 0 {
		return nil
	}
	whole, partial := in.lumpsOf(line, free)
	if whole != nil {
		return whole
	}
	if len(loose) > 0 {
		all := append(slices.Clone(free), loose...)
		slices.SortStableFunc(all, func(x, y *Record) int { return dayOf(x.OccurredAt).Compare(dayOf(y.OccurredAt)) })
		if found, _ := in.lumpsOf(line, all); found != nil {
			for _, e := range found.sales {
				if slices.Contains(loose, e) {
					found.loose++
				}
			}
			if found.loose < len(found.sales) {
				return found
			}
		}
	}
	return partial
}

// lumpsOf finds the only run of whole days that adds up to a deposit, and the only one that
// does with a sale left out. Two ways to add up prove neither.
func (in *investigator) lumpsOf(line *Record, sales []*Record) (whole, partial *lump) {
	wholeTries, wholeHits, partialTries, partialHits := 0, 0, 0, 0
	newDay := func(i int) bool { return i == 0 || daysBetween(sales[i-1].OccurredAt, sales[i].OccurredAt) != 0 }
	for _, rate := range append([]int{0}, in.rates...) {
		net := make([]*big.Int, len(sales))
		for i, e := range sales {
			if net[i] = e.Amount; rate > 0 {
				net[i] = netOf(e.Amount, rate)
			}
		}
		for from := range sales {
			if !newDay(from) {
				continue
			}
			if !in.look(len(sales) - from) {
				return nil, nil
			}
			sum, biggest := new(big.Int), new(big.Int)
			for to := from; to < len(sales); to++ {
				sum.Add(sum, net[to])
				if net[to].Cmp(biggest) > 0 {
					biggest = net[to]
				}
				if to+1 < len(sales) && !newDay(to+1) {
					continue // The day is not over.
				}
				over := new(big.Int).Sub(sum, line.Amount)
				if over.Cmp(biggest) > 0 {
					break
				}
				wholeTries++
				if over.Sign() == 0 && to > from {
					wholeHits++
					whole = &lump{line: line, sales: sales[from : to+1], rate: rate}
				}
				if over.Sign() <= 0 || to-from < 2 {
					continue
				}
				partialTries += to - from + 1
				for i := from; i <= to; i++ {
					if net[i].Cmp(over) == 0 {
						partialHits++
						rest := append(append([]*Record{}, sales[from:i]...), sales[i+1:to+1]...)
						partial = &lump{line: line, sales: rest, rate: rate, left: sales[i]}
					}
				}
			}
		}
	}
	if wholeHits != 1 || !whole.judge(wholeTries) {
		whole = nil
	}
	if partialHits != 1 || !partial.judge(partialTries) {
		partial = nil
	}
	return whole, partial
}

func (h *lump) judge(tries int) bool {
	h.certainty = certaintyOf(chance(tries, h.line.Amount))
	return h.certainty != ""
}

func (in *investigator) lumpOfLine(line *Record) *Cause {
	hit, l := in.payers[line.ID], in.b.l
	if hit == nil {
		return nil
	}
	total := sumRecordAmounts(hit.sales)
	text := fmt.Sprintf(l.T("Este depósito paga %d vendas de uma vez. Somadas, elas dão %s."), len(hit.sales), in.money(total, line))
	if hit.rate > 0 {
		text = fmt.Sprintf(l.T("Este depósito paga %d vendas de uma vez. Somadas, elas dão %s, e %s é a taxa de %s que as outras vendas também pagaram."),
			len(hit.sales), in.money(total, line), in.money(new(big.Int).Sub(total, line.Amount), line), l.percent(hit.rate))
	}
	if hit.left != nil {
		text += " " + fmt.Sprintf(l.T("Só a venda %s, de %s, ficou de fora."), in.name(hit.left), in.money(hit.left.Amount, line))
	}
	if hit.loose > 0 {
		text += " " + l.T("Uma ou mais delas estavam ligadas a outra linha só pelo valor: confira esses pares.")
	}
	return in.closes(in.cause(CausePaidTogether, hit.certainty, l.T("Várias vendas num depósito só"), text,
		l.T("Ligue as vendas a este depósito. Nada está faltando."), nil, hit.sales), hit.sales...)
}

func (in *investigator) lumpOfEntry(entry *Record) *Cause {
	hit, l := in.paidBy[entry.ID], in.b.l
	if hit == nil {
		return nil
	}
	return in.cause(CausePaidTogether, hit.certainty, l.T("Foi paga junto com outras"),
		fmt.Sprintf(l.T("O depósito de %s em %s paga esta venda e mais %d."), in.money(hit.line.Amount, entry), in.day(hit.line), len(hit.sales)-1),
		l.T("Ligue as vendas a este depósito. Nada está faltando."), []*Record{hit.line}, nil)
}

// fee believes the bank when it names a fee.
func (in *investigator) fee(line *Record) *Cause {
	text, l := foldText(line.Description), in.b.l
	if line.Amount.Sign() >= 0 || !feeWords.MatchString(text) || refundWords.MatchString(text) {
		return nil
	}
	return in.cause(CauseFee, CauseProved, l.T("Tarifa do banco ou do meio de pagamento"),
		fmt.Sprintf(l.T("O próprio extrato chama esta saída de %q. Ela não está no livro."), strings.TrimSpace(line.Description)),
		l.T("Lance a tarifa nas despesas."), nil, nil)
}

// refund looks for the payment that a line gives back.
func (in *investigator) refund(line *Record) *Cause {
	l := in.b.l
	if line.Amount.Sign() >= 0 {
		return nil
	}
	named, back := refundWords.MatchString(foldText(line.Description)), new(big.Int).Neg(line.Amount)
	var original *Record
	hits, tries, sameRef := 0, 0, false
	if !in.look(len(in.statement)) {
		return nil
	}
	for _, r := range in.statement {
		days := daysBetween(r.OccurredAt, line.OccurredAt)
		if r.Amount.Sign() <= 0 || r.Currency != line.Currency || days < 0 || days > returnDays {
			continue
		}
		tries++
		ref := r.Reference != "" && strings.EqualFold(strings.TrimSpace(r.Reference), strings.TrimSpace(line.Reference))
		if ref && r.Amount.Cmp(back) >= 0 {
			if !sameRef {
				hits = 0
			}
			original, sameRef = r, true
			hits++
		} else if named && !sameRef && r.Amount.Cmp(back) == 0 {
			original = r
			hits++
		}
	}
	title := l.T("Dinheiro devolvido a quem pagou")
	if hits != 1 {
		if !named {
			return nil
		}
		return in.cause(CauseRefund, CauseLikely, title,
			fmt.Sprintf(l.T("O próprio extrato chama esta saída de %q, mas não achei aqui um pagamento só que ela devolva."), strings.TrimSpace(line.Description)),
			l.T("Procure a venda em outro período e registre a devolução."), nil, nil)
	}
	if d := in.b.draftOf[original.ID]; d != nil && d.kind == CaseNotInLedger && original.Amount.Cmp(back) == 0 && original.Reference == "" &&
		in.payers[original.ID] == nil && in.slipOfLine(original) == nil {
		// The payment was not recorded either, so there is no sale to link a refund to.
		return in.undone(line, original, CauseProved)
	}
	certainty := CauseProved
	if !sameRef {
		if certainty = certaintyOf(chance(tries, back)); certainty == "" {
			certainty = CauseLikely // The bank says it is a refund, and one payment has its amount.
		}
	}
	text := fmt.Sprintf(l.T("Devolve o pagamento %s, de %s, recebido em %s."), in.name(original), in.money(original.Amount, line), in.day(original))
	if strings.TrimSpace(original.Reference) == "" {
		text = fmt.Sprintf(l.T("Devolve o pagamento de %s recebido em %s."), in.money(original.Amount, line), in.day(original))
	}
	if original.Amount.Cmp(back) > 0 {
		text = fmt.Sprintf(l.T("Devolve %s do pagamento %s, de %s, recebido em %s."), in.money(back, line), in.name(original), in.money(original.Amount, line), in.day(original))
	}
	var entries []*Record
	if pair := in.b.pairs[original.ID]; pair != nil {
		for _, id := range pair.InternalIDs {
			if e := in.b.entries[id]; e != nil {
				entries = append(entries, e)
			}
		}
	}
	return in.cause(CauseRefund, certainty, title, text, l.T("Registre a devolução no livro, ligada a essa venda."), []*Record{original}, entries)
}

// returned looks for money nobody expected that left again.
func (in *investigator) returned(line *Record) *Cause {
	var other *Record
	hits, tries := 0, 0
	if refundWords.MatchString(foldText(line.Description)) {
		return nil // The bank already said what it is.
	}
	if !in.look(len(in.lines)) {
		return nil
	}
	for _, r := range in.lines {
		if r == line || r.Currency != line.Currency || r.Amount.Sign()*line.Amount.Sign() >= 0 {
			continue
		}
		came, left := line, r
		if line.Amount.Sign() < 0 {
			came, left = r, line
		}
		if days := daysBetween(came.OccurredAt, left.OccurredAt); days < 0 || days > nearDays {
			continue
		}
		tries++
		if r.Amount.CmpAbs(line.Amount) == 0 {
			other = r
			hits++
		}
	}
	if hits != 1 {
		return nil
	}
	return in.undone(line, other, certaintyOf(chance(tries, line.Amount)))
}

// undone says that two lines of the statement cancel each other.
func (in *investigator) undone(line, other *Record, certainty string) *Cause {
	l := in.b.l
	text := l.T("O mesmo valor saiu em %s. Entrou e voltou.")
	if line.Amount.Sign() < 0 {
		text = l.T("O mesmo valor tinha entrado em %s. Entrou e voltou.")
	}
	return in.closes(in.cause(CauseReturned, certainty, l.T("Entrou e voltou"),
		fmt.Sprintf(text, in.day(other)), l.T("Confirme que uma linha desfaz a outra. Juntas, elas não mudam o saldo."), []*Record{other}, nil), other)
}

// slip says how one amount becomes the other by a mistake of whoever typed it. tries is how
// many amounts are one such mistake away.
func slip(a, b *big.Int) (kind string, tries int) {
	x, y := new(big.Int).Abs(a).String(), new(big.Int).Abs(b).String()
	tries = 3*len(x) + 4
	if x == y || len(x) < 3 || len(y) < 3 {
		return "", tries
	}
	if len(x) == len(y) {
		for i := 0; i+1 < len(x); i++ {
			if x[i] != x[i+1] && x[:i]+string(x[i+1])+string(x[i])+x[i+2:] == y {
				return "swapped", tries
			}
		}
		return "", tries
	}
	long, short := x, y
	if len(long) < len(short) {
		long, short = short, long
	}
	if long == short+"0" || long == short+"00" {
		return "decimal", tries
	}
	if len(long) == len(short)+1 {
		for i := range len(long) {
			if long[:i]+long[i+1:] == short {
				return "missing", tries
			}
		}
	}
	return "", tries
}

func (in *investigator) slipText(kind string) string {
	l := in.b.l
	return map[string]string{
		"swapped": l.T("Dois algarismos estão trocados."),
		"decimal": l.T("A vírgula está no lugar errado."),
		"missing": l.T("Falta um algarismo num dos lados."),
	}[kind]
}

func (in *investigator) slipOfPair(line, entry *Record) *Cause {
	l := in.b.l
	if kind, tries := slip(line.Amount, entry.Amount); kind != "" {
		return in.cause(CauseTyping, certaintyOf(chance(tries, entry.Amount)), l.T("Valor digitado errado"),
			fmt.Sprintf(l.T("O livro tem %s e o extrato, %s."), in.money(entry.Amount, entry), in.money(line.Amount, line))+" "+in.slipText(kind),
			l.T("Corrija o valor no livro pelo do extrato."), nil, nil)
	}
	return nil
}

// slipOfLine looks in the other side for the same event with a wrong amount or direction.
func (in *investigator) slipOfLine(line *Record) *Cause { return in.slipOf(line, in.entries, true) }

func (in *investigator) slipOfEntry(entry *Record) *Cause { return in.slipOf(entry, in.lines, false) }

func (in *investigator) slipOf(r *Record, others []*Record, isLine bool) *Cause {
	l := in.b.l
	if !in.look(4 * len(others)) {
		return nil
	}
	var found *Record
	var how string
	hits, tries := 0, 0
	for _, o := range others {
		if o.Currency != r.Currency || in.payers[o.ID] != nil || in.paidBy[o.ID] != nil {
			continue
		}
		if days := daysBetween(o.OccurredAt, r.OccurredAt); days > slipDays || days < -slipDays {
			continue
		}
		kind, n := slip(r.Amount, o.Amount)
		tries += n
		if r.Amount.Sign()*o.Amount.Sign() < 0 {
			if kind = ""; r.Amount.CmpAbs(o.Amount) == 0 {
				kind = "opposite"
			}
		}
		if kind != "" {
			found, how = o, kind
			hits++
		}
	}
	if hits != 1 {
		return nil
	}
	certainty := certaintyOf(chance(tries, r.Amount))
	var lines, entries []*Record
	line, entry := r, found
	if isLine {
		entries = []*Record{found}
	} else {
		line, entry, lines = found, r, []*Record{found}
	}
	if how == "opposite" {
		return in.closes(in.cause(CauseOpposite, certainty, l.T("Registrado ao contrário"),
			fmt.Sprintf(l.T("O livro tem o mesmo valor no sentido oposto, em %s. Uma entrada virou saída, ou o contrário."), in.day(entry)),
			l.T("Desfaça o registro e lance de novo no sentido certo."), lines, entries), found)
	}
	return in.closes(in.cause(CauseTyping, certainty, l.T("Valor digitado errado"),
		fmt.Sprintf(l.T("O livro tem %s em %s, e o extrato tem %s em %s."), in.money(entry.Amount, entry), in.day(entry), in.money(line.Amount, line), in.day(line))+" "+in.slipText(how),
		l.T("Corrija o valor no livro pelo do extrato."), lines, entries), found)
}

// twoSales looks for a second sale inside a payment that is bigger than the first.
func (in *investigator) twoSales(line, entry *Record) *Cause {
	l, rest := in.b.l, new(big.Int).Sub(line.Amount, entry.Amount)
	if line.Amount.Sign() <= 0 || rest.Sign() <= 0 || !sameReference(line, entry) {
		return nil
	}
	var second *Record
	hits, tries := 0, 0
	for _, e := range in.entries {
		if days := daysBetween(e.OccurredAt, line.OccurredAt); e == entry || e.Currency != line.Currency || days < -nearDays || days > nearDays {
			continue
		}
		tries++
		if e.Amount.Cmp(rest) == 0 {
			second = e
			hits++
		}
	}
	if hits != 1 {
		return nil
	}
	return in.closes(in.cause(CausePaidTogether, certaintyOf(chance(tries, rest)), l.T("Um pagamento para duas vendas"),
		fmt.Sprintf(l.T("O que passa desta venda são %s, o valor exato da venda %s."), in.money(rest, line), in.name(second)),
		l.T("Ligue as duas vendas a este pagamento."), nil, []*Record{second}), second)
}

func (in *investigator) installment(line, entry *Record) *Cause {
	l := in.b.l
	if line.Amount.Sign() <= 0 || entry.Amount.Cmp(line.Amount) <= 0 || !sameReference(line, entry) {
		return nil
	}
	for n := int64(2); n <= 12; n++ {
		off := new(big.Int).Sub(entry.Amount, new(big.Int).Mul(line.Amount, big.NewInt(n)))
		if off.CmpAbs(big.NewInt(n)) < 0 { // The cents that do not divide go to one of them.
			return in.cause(CauseInstallment, certaintyOf(chance(11, line.Amount)), l.T("Parcela da venda"),
				fmt.Sprintf(l.T("O pagamento é a venda dividida em %d. Faltam %s das outras parcelas."), n, in.money(new(big.Int).Sub(entry.Amount, line.Amount), line)),
				l.T("Registre a venda em parcelas, ou espere as próximas."), nil, nil)
		}
	}
	return nil
}

// withheld reads the gap between a sale and its payment as a fee.
func (in *investigator) withheld(line, entry *Record) *Cause {
	l, bps := in.b.l, rateOf(line.Amount, entry.Amount)
	// Without a reference in common the two may be different sales with close amounts.
	if bps == 0 || !sameReference(line, entry) {
		return nil
	}
	gap := new(big.Int).Sub(entry.Amount, line.Amount)
	title, next := l.T("Taxa descontada da venda"), l.T("Lance a diferença como taxa. Se for maior que a do contrato, cobre do meio de pagamento.")
	for _, rate := range in.rates {
		if netOf(entry.Amount, rate).Cmp(line.Amount) == 0 {
			return in.cause(CauseFeeWithheld, certaintyOf(chance(len(in.rates), new(big.Int).Div(entry.Amount, big.NewInt(7)))), title,
				fmt.Sprintf(l.T("Chegaram %s a menos, que é %s da venda. Outras vendas deste extrato pagaram a mesma taxa."), in.money(gap, line), l.percent(rate)), next, nil, nil)
		}
	}
	if bps > 800 {
		return nil
	}
	return in.cause(CauseFeeWithheld, CauseLikely, title,
		fmt.Sprintf(l.T("Chegaram %s a menos, que é %s da venda."), in.money(gap, line), l.percent(bps)), next, nil, nil)
}

// stillToCome reminds that the statement ends before the sale had time to be paid.
func (in *investigator) stillToCome(entry *Record) *Cause {
	l := in.b.l
	if entry.Amount.Sign() <= 0 || in.waits < 5 || in.wait < 1 || in.wait > lumpDays || entry.OccurredAt.After(in.last.Add(24*time.Hour)) {
		return nil
	}
	if daysBetween(entry.OccurredAt, in.last) >= in.wait {
		return nil
	}
	return in.cause(CauseStillToCome, CauseLikely, l.T("Ainda pode cair"),
		fmt.Sprintf(l.T("O extrato termina em %s, e as outras vendas levaram até %s para cair."), l.day(in.last), l.count(in.wait, "dia", "dias")),
		l.T("Confira de novo com o próximo extrato antes de cobrar alguém."), nil, nil)
}
