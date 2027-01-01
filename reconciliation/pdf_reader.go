package reconciliation

import (
	"math"
	"regexp"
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
	dated    bool // It has a date of its own, and not the one above it.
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
	named   bool
	pages   []pdftext.Page
	columns []pdfColumn
	reading bool

	day     time.Time
	section int64 // The sign of the movements under "Total de entradas" and such.
	noYear  bool
	ended   bool // The last balance was read.
	// accounts are the numbers of the accounts the file names over its tables.
	accounts []string
	two      bool

	moves   []pdfMove
	between []pdfLine // Lines of text since the last movement.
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

// informs says whether a line with an amount is one of those a bank prints around the
// movements: what it would lend, what its money costs, what the year added up to.
func informs(l pdfLine) bool {
	words := strings.Fields(pdfPlain(pdftext.Line{Words: l.rest}.Text()))
	return slices.ContainsFunc(words, func(w string) bool { return pdfInforming[strings.Trim(w, ".,:;()-*%")] }) || len(words) == 0
}

var pdfInforming = wordSet("limite limites juros cet iof encargos taxa taxas tributos total totais subtotal saldo saldos ano mes a.m a.a contratado utilizado " +
	"rendimento rendimentos provisao garantia disponivel bloqueado vencimento cheque especial")

func (r *pdfReader) read(l pdfLine) {
	r.account(l)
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
	if len(l.rest) > 0 && pdfGlued.MatchString(l.rest[0].Text) {
		r.unclear = append(r.unclear, pdfPoint{page: l.Page})
	}
	if hasDay {
		r.day = day
		// A line of the table with something like an amount that is not understood.
		if slices.ContainsFunc(l.rest, func(w pdftext.Word) bool { return pdfLikeAmount.MatchString(w.Text) }) {
			r.unclear = append(r.unclear, pdfPoint{page: l.Page, day: day})
		}
	}
	if len(l.amounts) == 0 {
		if !hasDay && len(l.rest) > 0 {
			r.between = append(r.between, l)
		}
		return
	}
	if !hasDay && (r.ended || r.day.IsZero()) {
		// An amount and its balance with no day over them, or an amount under the last
		// balance, are a movement that would be lost, unless the bank is only informing.
		if (r.ended || r.named || len(l.amounts) > 1) && !informs(l) {
			r.unclear = append(r.unclear, pdfPoint{page: l.Page})
		}
		return
	}
	if !hasDay && len(l.rest) == 0 {
		return
	}
	r.move(l)
}

var pdfAccount = regexp.MustCompile(`(?:conta(?: corrente)?|c/c|cc)[:.\s|nº°]*(\d[\d.]{3,}(?:-?[\dx])?)`)

// account keeps the number of the account when a page or a table says it. The same one with
// and without its last digit is one account.
func (r *pdfReader) account(l pdfLine) {
	if len(l.amounts) > 0 || len(r.moves) > 0 && r.moves[len(r.moves)-1].page == l.Page && !r.ended && r.reading && l.Top-r.moves[len(r.moves)-1].bottom < 2*l.Size {
		return // It is part of a movement: a transfer says to which account it went.
	}
	m := pdfAccount.FindStringSubmatch(l.plain)
	if m == nil || strings.Contains(l.plain, "doac") || strings.Contains(l.plain, "poupanca") {
		return
	}
	number := strings.Map(func(c rune) rune {
		if c == '.' || c == '-' {
			return -1
		}
		return c
	}, m[1])
	for _, known := range r.accounts {
		if strings.HasPrefix(known, number) || strings.HasPrefix(number, known) {
			return
		}
	}
	r.accounts = append(r.accounts, number)
	r.two = r.two || len(r.accounts) > 1 && len(r.moves) > 0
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
		} else if *r.opening != cents { // The same again is the summary at the end.
			// The balance carried to the next page.
			r.points = append(r.points, pdfPoint{page: l.Page, after: len(r.moves), cents: cents})
		}
	case starts("saldo final", "saldo atual", "saldo de fechamento"):
		r.points, r.ended = append(r.points, pdfPoint{page: l.Page, last: true, cents: cents}), len(r.moves) > 0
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
	if !r.named || !r.reading || len(r.moves) == 0 || len(l.amounts) < 2 {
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
	m, money := pdfMove{page: l.Page, date: r.day, dated: len(l.days) > 0, bottom: l.Top}, false
	for i, a := range l.amounts {
		role := roleAmount
		if r.named {
			if role = r.column(a.left, a.right); role == roleText || role == roleDoc || role == roleDate {
				continue // "TARIFA 12,50 NO MES": it is only said.
			}
		} else if len(l.amounts) > 1 && i == len(l.amounts)-1 {
			role = roleBalance
		}
		sign := a.sign
		money = true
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
	if !money {
		if len(l.days) > 0 {
			r.unclear = append(r.unclear, pdfPoint{page: l.Page}) // A day and no amount in its place.
		} else {
			l.rest = l.Words // A piece of a description that says an amount.
			r.between = append(r.between, l)
		}
		return
	}
	if m.cents == 0 {
		// A line with a balance and no amount is a balance, whatever its name.
		if m.balance != nil {
			r.points = append(r.points, pdfPoint{page: l.Page, after: len(r.moves), cents: *m.balance})
		}
		return
	}
	var text, doc []string
	words := l.rest
	if r.named {
		words = slices.DeleteFunc(slices.Clone(l.Words), func(w pdftext.Word) bool {
			return !slices.Contains(l.rest, w) && !slices.ContainsFunc(l.amounts, func(a pdfAmount) bool {
				role := r.column(a.left, a.right)
				return w.Left >= a.left && w.Right <= a.right && (role == roleText || role == roleDoc)
			})
		})
	}
	for _, w := range words {
		if r.named && len(w.Text) > 2 && strings.ContainsAny(w.Text, "0123456789") && r.column(w.Left, w.Right) == roleDoc {
			doc = append(doc, w.Text)
			continue
		}
		if len(text) == 0 {
			m.left = w.Left
		}
		text = append(text, w.Text)
	}
	m.text, m.doc = strings.Join(text, " "), strings.Join(doc, " ")
	r.join(&m)
	r.moves = append(r.moves, m)
}

// join gives the lines with neither date nor amount to the movement they are nearer to. Some
// banks begin the description on the line of the date, and some put the date in the middle of
// it. next is the movement that comes after them, or nil at the end.
func (r *pdfReader) join(next *pdfMove) {
	var before []string
	for _, l := range r.between {
		text := pdftext.Line{Words: l.rest}.Text()
		if next != nil && next.page == l.Page && next.bottom-l.Top < 1.5*l.Size &&
			(len(r.moves) == 0 || r.moves[len(r.moves)-1].page != l.Page || next.bottom-l.Top < l.Top-r.moves[len(r.moves)-1].bottom-0.5) {
			before = append(before, text)
			continue
		}
		if len(before) > 0 || len(r.moves) == 0 {
			continue
		}
		m := &r.moves[len(r.moves)-1]
		if l.Page == m.page && l.Top-m.bottom <= 2*l.Size && l.rest[0].Left >= m.left-l.Size && len(m.text) <= 200 {
			m.text, m.bottom = strings.TrimSpace(m.text+" "+text), l.Top
		}
	}
	if next != nil && len(before) > 0 {
		next.text = strings.TrimSpace(strings.Join(before, " ") + " " + next.text)
		next.left = 0
	}
	r.between = nil
}
