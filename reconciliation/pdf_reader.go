package reconciliation

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/internal/pdftext"
)

// pdfMove is a movement as it was read. balance is the one printed on its line.
type pdfMove struct {
	page     int
	date     time.Time
	text     string
	doc      string
	cents    int64
	unsigned bool
	balance  *int64
	// What is needed to join the lines of a description.
	bottom, left float64
}

// pdfPoint is a balance apart from the movements. after is how many were read before it, and
// day is set when it is the balance at the end of a day.
type pdfPoint struct {
	page  int
	after int
	day   time.Time
	cents int64
	last  bool
}

type pdfRole int

const (
	roleNone pdfRole = iota
	roleDate
	roleText
	roleDoc
	roleAmount
	roleCredit
	roleDebit
	roleBalance
)

var pdfColumnNames = map[string]pdfRole{
	"data": roleDate, "dia": roleDate, "dt": roleDate,
	"historico": roleText, "descricao": roleText, "lancamento": roleText, "lancamentos": roleText, "movimentacao": roleText, "detalhes": roleText, "transacao": roleText,
	"documento": roleDoc, "docto": roleDoc, "doc": roleDoc, "docto.": roleDoc, "doc.": roleDoc, "n.doc": roleDoc,
	"valor": roleAmount, "valores": roleAmount,
	"credito": roleCredit, "creditos": roleCredit, "entrada": roleCredit, "entradas": roleCredit,
	"debito": roleDebit, "debitos": roleDebit, "saida": roleDebit, "saidas": roleDebit,
	"saldo": roleBalance, "saldos": roleBalance,
}

type pdfColumn struct {
	role        pdfRole
	left, right float64
}

// pdfReader goes down the lines of a statement and keeps what it finds.
type pdfReader struct {
	period pdfRange
	// named is set to read only under the names of the columns.
	named bool
	// dated is set to read only the lines with a date of their own. Most banks write it on
	// every line, and some only on the first of the day.
	dated   bool
	columns []pdfColumn
	reading bool

	day     time.Time
	section int64 // The sign of the movements under "Total de entradas" and such.
	noYear  bool

	moves   []pdfMove
	points  []pdfPoint
	opening *int64
	// unclear are the lines with two amounts where there should be one.
	unclear []pdfPoint
	totals  [2]*int64 // What came in and what went out, when the file says.
	// groups are the totals above the movements of a day, which begin at after.
	groups []pdfPoint
}

// The parts of a statement that come after its movements, or have money that is not there yet.
var pdfOtherParts = []string{"lancamentos futuros", "lancamentos provisionados", "lancamentos programados", "lancamentos a debitar", "proximos lancamentos",
	"resumo ", "saldos por", "saldo por", "aplicacoes", "investimentos", "limites", "informacoes", "central de atendimento", "ouvidoria"}

func (r *pdfReader) read(l pdfLine) {
	if columns := pdfColumns(l); columns != nil && r.named {
		r.columns, r.reading = columns, true
		return
	}
	if slices.ContainsFunc(pdfOtherParts, func(p string) bool { return strings.HasPrefix(l.plain+" ", p) }) {
		r.reading = false
		if !r.named {
			r.day = time.Time{}
		}
		return
	}
	day, hasDay := r.dayOf(l)
	if r.balanceLine(l, day, hasDay) {
		return
	}
	if r.named && !r.reading {
		return
	}
	if hasDay {
		r.day = day
		// A line of the table with something like an amount that is not understood.
		if slices.ContainsFunc(l.rest, func(w pdftext.Word) bool { return pdfLikeAmount.MatchString(w.Text) }) {
			r.unclear = append(r.unclear, pdfPoint{page: l.Page, day: day})
		}
	}
	if len(l.amounts) == 0 {
		if !hasDay {
			r.join(l)
		}
		return
	}
	// An amount and its balance with no day over them are a movement that would be lost.
	if r.day.IsZero() && !r.dated && (r.named || len(l.amounts) > 1) {
		r.unclear = append(r.unclear, pdfPoint{page: l.Page})
	}
	if r.day.IsZero() || !hasDay && (r.dated || len(l.rest) == 0) {
		return
	}
	r.move(l)
}

func (r *pdfReader) dayOf(l pdfLine) (time.Time, bool) {
	// "01/12/2026 a 31/12/2026" is a period and not a day.
	if len(l.days) == 0 || len(l.mentions) > 1 && len(l.amounts) == 0 {
		return time.Time{}, false
	}
	at, ok := r.period.date(l.days[0])
	r.noYear = r.noYear || !ok
	return at, ok
}

// balanceLine keeps a line that says a balance or a total, and is not a movement.
func (r *pdfReader) balanceLine(l pdfLine, day time.Time, hasDay bool) bool {
	words := pdfPlain(pdftext.Line{Words: l.rest}.Text())
	label := strings.Trim(words, " .:-*=")
	if strings.ReplaceAll(label, " ", "") == "saldo" { // Some print it as S A L D O.
		label = "saldo do dia"
	}
	if sign := totalLabel(label); sign != 0 {
		r.total(l, sign, day, hasDay)
		return true
	}
	if !hasDay && (label == "total" || strings.HasPrefix(label, "total ") || strings.HasPrefix(label, "subtotal") || strings.HasPrefix(label, "totais")) {
		r.totalOfColumns(l)
		return true
	}
	if !hasDay && strings.HasPrefix(label, "limite") {
		return true // What the bank would lend. It is in no balance.
	}
	at := strings.Index(label, "saldo")
	if at < 0 || at > 0 && !hasDay {
		return false
	}
	label = label[at:]
	if len(l.amounts) == 0 {
		return at == 0 && !r.reading
	}
	a := l.amounts[len(l.amounts)-1]
	if first := l.amounts[0]; slices.ContainsFunc(l.rest, func(w pdftext.Word) bool { return w.Left > first.right && w.Right < a.left }) {
		a = first // "Saldo inicial 100,00    Entradas 50,00": two things on one line.
	}
	cents := a.cents
	if a.sign < 0 {
		cents = -cents
	}
	starts := func(prefixes ...string) bool {
		return slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(label, p) })
	}
	switch {
	case starts("saldo anterior", "saldo inicial", "saldo de abertura", "saldo do periodo anterior", "saldo do mes anterior"):
		if r.opening == nil {
			r.opening = &cents
		} else {
			// The balance carried to the next page.
			r.points = append(r.points, pdfPoint{page: l.Page, after: len(r.moves), cents: cents})
		}
	case starts("saldo final", "saldo atual", "saldo de fechamento"):
		r.points = append(r.points, pdfPoint{page: l.Page, last: true, cents: cents})
	case starts("saldo do dia", "saldo no dia", "saldo dia", "saldo final do dia", "saldo em", "saldo total do dia", "saldo total disponivel dia", "saldo total disponivel do dia"):
		if label == "saldo em conta" || strings.HasPrefix(label, "saldo em conta ") && len(l.mentions) == 0 {
			r.points = append(r.points, pdfPoint{page: l.Page, last: true, cents: cents})
			break
		}
		if !hasDay && len(l.mentions) > 0 {
			day, hasDay = r.period.date(l.mentions[0])
		}
		if !hasDay {
			day = r.day
		}
		if day.IsZero() {
			return true
		}
		if r.day = day; !isPDFBalanceOnly(label) {
			return false
		}
		r.points = append(r.points, pdfPoint{page: l.Page, after: len(r.moves), day: day, cents: cents})
	default:
		// Blocked money, limits and the like. It is not a movement either, unless there is
		// more to it, like "Saldo devedor cliente X".
		return isPDFBalanceOnly(label)
	}
	return true
}

// total keeps how much came in or went out: of the whole statement when no day was read yet,
// and of the movements that follow when one was.
func (r *pdfReader) total(l pdfLine, sign int64, day time.Time, hasDay bool) {
	if hasDay && !r.named {
		r.day = day
	}
	if len(l.amounts) == 0 {
		return
	}
	cents := l.amounts[len(l.amounts)-1].cents
	if r.named || r.day.IsZero() {
		if which := (1 - sign) / 2; r.totals[which] == nil {
			r.totals[which] = &cents
		}
		return
	}
	r.section = sign
	r.groups = append(r.groups, pdfPoint{page: l.Page, after: len(r.moves), day: r.day, cents: sign * cents})
}

// totalOfColumns keeps the line under the movements that adds each column up.
func (r *pdfReader) totalOfColumns(l pdfLine) {
	if !r.named || !r.reading || len(r.moves) == 0 {
		return
	}
	for _, a := range l.amounts {
		switch cents := a.cents; r.column(a.left, a.right, roleAmount, roleCredit, roleDebit, roleBalance) {
		case roleCredit:
			r.totals[0] = &cents
		case roleDebit:
			r.totals[1] = &cents
		case roleBalance:
			if a.sign < 0 {
				cents = -cents
			}
			r.points = append(r.points, pdfPoint{page: l.Page, last: true, cents: cents})
		}
	}
}

var pdfBalanceWords = wordSet("saldo saldos do no dia em de da e a o final total disponivel bloqueado limite conta corrente poupanca " +
	"cheque especial credito contratado aplicacao automatica investimento investimentos movimentacao provisorio r$ +")

func isPDFBalanceOnly(label string) bool {
	for _, w := range strings.Fields(label) {
		if w = strings.Trim(w, ".,:;()-*=/"); w != "" && !pdfBalanceWords[w] && !isBalanceDate(w) && !accountNumber.MatchString(w) && pdfMonths[w] == 0 {
			return false
		}
	}
	return true
}

// totalLabel is 1 for what came in, -1 for what went out and 0 for anything else.
func totalLabel(label string) int64 {
	rest, ok := strings.CutPrefix(label, "total de ")
	if !ok {
		if rest, ok = strings.CutPrefix(label, "total "); !ok {
			return 0
		}
	}
	for _, in := range []string{"entradas", "creditos"} {
		if strings.HasPrefix(rest, in) {
			return 1
		}
	}
	for _, out := range []string{"saidas", "debitos"} {
		if strings.HasPrefix(rest, out) {
			return -1
		}
	}
	return 0
}

// pdfColumns reads a line as the names of the columns, or answers nil.
func pdfColumns(l pdfLine) []pdfColumn {
	if len(l.amounts) > 0 || len(l.mentions) > 0 {
		return nil
	}
	var out []pdfColumn
	has := map[pdfRole]bool{}
	for _, w := range l.Words {
		text := strings.Trim(pdfPlain(w.Text), ".:()*")
		role := pdfColumnNames[text]
		if role == roleNone {
			if n := len(out); n > 0 { // "Data Mov.", "Valor (R$)": more of the same name.
				if w.Left-out[n-1].right < 0.8*l.Size {
					out[n-1].right = w.Right
				}
			}
			continue
		}
		if has[role] && role != roleDate && role != roleText {
			return nil // A sentence that has these words, and not a row of names.
		}
		has[role] = true
		out = append(out, pdfColumn{role, w.Left, w.Right})
	}
	money := has[roleAmount] || has[roleCredit] && has[roleDebit]
	if !money || !has[roleDate] && !has[roleText] || len(l.Words) > 4*len(out) {
		return nil
	}
	return out
}

// column is the one an amount is under: the nearest by an edge or by the middle, since each
// bank lines them up in its own way.
func (r *pdfReader) column(left, right float64, roles ...pdfRole) pdfRole {
	best, distance := roleNone, math.MaxFloat64
	for _, c := range r.columns {
		if len(roles) > 0 && !slices.Contains(roles, c.role) {
			continue
		}
		d := min(math.Abs(c.right-right), math.Abs(c.left-left), math.Abs(c.left+c.right-left-right)/2)
		if d < distance {
			best, distance = c.role, d
		}
	}
	return best
}

func (r *pdfReader) move(l pdfLine) {
	m := pdfMove{page: l.Page, date: r.day, bottom: l.Top}
	for i, a := range l.amounts {
		role := roleAmount
		if r.named {
			role = r.column(a.left, a.right, roleAmount, roleCredit, roleDebit, roleBalance)
		} else if len(l.amounts) > 1 && i == len(l.amounts)-1 {
			role = roleBalance
		}
		sign := a.sign
		switch role {
		case roleBalance:
			cents := a.cents
			if sign < 0 {
				cents = -cents
			}
			m.balance = &cents
			continue
		case roleCredit:
			sign = 1
		case roleDebit:
			sign = -1
		default:
			if sign == 0 {
				sign = r.section
			}
			if sign == 0 {
				m.unsigned, sign = true, 1
			}
		}
		if a.cents != 0 && m.cents != 0 {
			r.unclear = append(r.unclear, pdfPoint{page: l.Page, day: r.day})
			return
		}
		m.cents += sign * a.cents
	}
	if m.cents == 0 {
		// A line with a balance and no amount is a balance, whatever its name.
		if m.balance != nil {
			r.points = append(r.points, pdfPoint{page: l.Page, after: len(r.moves), cents: *m.balance})
		}
		return
	}
	var text, doc []string
	for i, w := range l.rest {
		if i == 0 {
			m.left = w.Left
		}
		if r.named && len(w.Text) > 2 && strings.ContainsAny(w.Text, "0123456789") && r.column(w.Left, w.Right) == roleDoc {
			doc = append(doc, w.Text)
			continue
		}
		text = append(text, w.Text)
	}
	m.text, m.doc = strings.Join(text, " "), strings.Join(doc, " ")
	r.moves = append(r.moves, m)
}

// join adds a line with neither date nor amount to the description above it.
func (r *pdfReader) join(l pdfLine) {
	if len(r.moves) == 0 || len(l.rest) == 0 {
		return
	}
	m := &r.moves[len(r.moves)-1]
	if l.Page != m.page || l.Top-m.bottom > 2*l.Size || l.rest[0].Left < m.left-l.Size || len(m.text) > 200 {
		return
	}
	m.text, m.bottom = strings.TrimSpace(m.text+" "+pdftext.Line{Words: l.rest}.Text()), l.Top
}
