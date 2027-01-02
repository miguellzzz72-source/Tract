package reconciliation

// Table rows for the local HTML report.
//
// Rendering them through html/template cost about a second on a 10k close for
// 24k rows of reflection; building the same safe markup with a strings.Builder
// and escaping every dynamic value once is an order of magnitude cheaper and
// lets the compact matched rows stay tiny.

import (
	"fmt"
	stdhtml "html"
	"html/template"
	"regexp"
	"strconv"
	"strings"
)

type htmlRowsBuilder struct {
	b strings.Builder
	l Language
}

func (w *htmlRowsBuilder) s(parts ...string) {
	for _, part := range parts {
		w.b.WriteString(part)
	}
}

func (w *htmlRowsBuilder) e(value string) {
	w.b.WriteString(stdhtml.EscapeString(value))
}

func (w *htmlRowsBuilder) n(value int) {
	w.b.WriteString(strconv.Itoa(value))
}

func (w *htmlRowsBuilder) html() template.HTML {
	return template.HTML(w.b.String())
}

func localAmountIsNegative(amount string) bool {
	return strings.HasPrefix(strings.TrimSpace(amount), "-")
}

// compactIDLine prefers the business reference; the derived external-id hash
// is only shown when there is no reference.
func compactIDLine(reference, externalID string) string {
	if ref := strings.TrimSpace(reference); ref != "" {
		return ref
	}
	return strings.TrimSpace(externalID)
}

func compactLocalEvidence(l Language, p LocalPair) string {
	parts := make([]string, 0, len(p.Signals)+2)
	for _, sig := range p.Signals {
		// A compact row shows which signals fired and their weight; the full
		// sentence is reserved for pairs that need review and for JSON.
		parts = append(parts, sig.Label+" "+strconv.Itoa(sig.Points))
	}
	if nonZeroAmount(p.AmountDiff) {
		parts = append(parts, l.T("dif.")+" "+l.Money(p.AmountDiff, p.Statement.Currency))
	}
	if p.TimeDiff != "" && p.TimeDiff != "0s" {
		parts = append(parts, l.T("data")+" "+l.window(p.TimeDiff))
	}
	return strings.Join(parts, " · ")
}

func renderCaseRows(l Language, cases []LocalCase) template.HTML {
	w := htmlRowsBuilder{l: l}
	w.b.Grow(len(cases) * 1000)
	for _, c := range cases {
		w.s(`<li class="case"><div><header><h3>`)
		w.e(c.Title)
		w.s(`</h3>`)
		for _, amount := range []string{c.Unrecorded, c.Unconfirmed} {
			if nonZeroAmount(amount) {
				w.s(`<b class="gap">`)
				w.e(w.l.Money(amount, c.Currency))
				w.s(`</b>`)
			}
		}
		w.s(`</header><p>`)
		w.e(c.Explanation)
		w.s(`</p>`)
		for _, cause := range c.Causes {
			w.cause(cause)
		}
		if len(c.Causes) == 0 {
			w.s(`<p class="suggest">`)
			w.e(c.Suggestion)
			w.s(`</p>`)
		}
		w.s(`</div><div class="sides"><span>`, l.T("No extrato"), `</span><span>`, l.T("No livro"), `</span><div class="rows">`)
		for _, line := range c.Statement {
			w.caseRow("paper", LocalEntry(line))
		}
		w.caseNone(len(c.Statement), l.T("Nada no extrato"))
		w.s(`</div><div class="rows">`)
		for _, entry := range c.Ledger {
			w.caseRow("carbon", entry)
		}
		w.caseNone(len(c.Ledger), l.T("Nada no livro"))
		w.s(`</div></div></li>`)
	}
	return w.html()
}

// cause says why, and shows the rows that prove it in the colour of their file.
func (w *htmlRowsBuilder) cause(c Cause) {
	label := w.l.T("Causa provável")
	if c.Certainty == CauseProved {
		label = w.l.T("Causa provada")
	}
	w.s(`<div class="cause"><p><small>`, label, `</small><b>`)
	w.e(c.Title)
	w.s(`</b></p><p>`)
	w.e(c.Explanation)
	w.s(`</p><p class="suggest">`)
	w.e(c.Suggestion)
	w.s(`</p>`)
	if len(c.Statement)+len(c.Ledger) > 0 {
		w.s(`<div class="rows">`)
		for _, line := range c.Statement {
			w.caseRow("paper", LocalEntry(line))
		}
		for _, entry := range c.Ledger {
			w.caseRow("carbon", entry)
		}
		w.s(`</div>`)
		if more := c.StatementCount + c.LedgerCount - len(c.Statement) - len(c.Ledger); more > 0 {
			w.s(`<p class="suggest">`)
			w.e(fmt.Sprintf(w.l.T("e mais %d"), more))
			w.s(`</p>`)
		}
	}
	w.s(`</div>`)
}

func (w *htmlRowsBuilder) caseRow(ground string, entry LocalEntry) {
	w.s(`<div class="row `, ground, `"><div>`)
	title := entry.Description
	if title == "" {
		title = compactIDLine(entry.Reference, entry.ExternalID)
	}
	w.e(title)
	w.s(`<small>`)
	w.e(w.l.date(entry.OccurredAt))
	w.s(`</small><small>`)
	w.writeID(entry.Reference, givenID(entry.ExternalID))
	w.s(`</small></div><b>`)
	w.e(w.l.Money(entry.Amount, entry.Currency))
	w.s(`</b></div>`)
}

var derivedID = regexp.MustCompile(`^(derived_)?[0-9a-f]{32}$`)

// givenID leaves out an identifier the file did not have, which says nothing to a person.
func givenID(id string) string {
	if derivedID.MatchString(id) {
		return ""
	}
	return id
}

func (w *htmlRowsBuilder) caseNone(rows int, text string) {
	if rows == 0 {
		w.s(`<div class="none">`)
		w.e(text)
		w.s(`</div>`)
	}
}

func renderFindingsRows(l Language, findings []LocalFinding) template.HTML {
	w := htmlRowsBuilder{l: l}
	w.b.Grow(len(findings) * 420)
	for _, f := range findings {
		w.s(`<tr><td data-label="`, w.l.T("Gravidade"), `"><span class="chip `)
		w.e(f.Severity)
		w.s(`">`)
		w.e(f.SeverityLabel)
		w.s(`</span></td><td data-label="`, w.l.T("Tipo"), `"><div>`)
		w.e(f.KindLabel)
		w.s(`</div><div class="id">`)
		w.e(f.ID)
		if f.ExternalID != "" {
			w.s(` · `)
			w.e(f.ExternalID)
		}
		w.s(`</div></td><td data-label="`, w.l.T("Valor"), `"><div class="amt`)
		if localAmountIsNegative(f.Amount) {
			w.s(` negative`)
		}
		w.s(`">`)
		w.e(w.l.Money(f.Amount, f.Currency))
		w.s(`</div><div class="date">`)
		w.e(w.l.date(f.OccurredAt))
		w.s(`</div></td><td data-label="`, w.l.T("O que aconteceu"), `"><div>`)
		w.e(f.Explanation)
		w.s(`</div><div class="why suggest">`)
		w.e(f.Suggestion)
		w.s(`</div></td></tr>`)
	}
	return w.html()
}

func renderAttentionRows(l Language, pairs []LocalPair) template.HTML {
	w := htmlRowsBuilder{l: l}
	w.b.Grow(len(pairs) * 1200)
	for _, p := range pairs {
		w.s(`<tr><td data-label="`, w.l.T("Status"), `"><span class="chip `)
		w.e(p.Status)
		w.s(`">`)
		w.e(p.StatusLabel)
		w.s(`</span><div class="score">score `)
		w.n(p.Score)
		w.s(`</div>`)
		if p.Grouped {
			w.s(`<div class="score">`)
			w.n(len(p.Ledger))
			w.s(` `, l.T("lançamentos"), `</div>`)
		}
		w.s(`</td><td data-label="`, w.l.T("Extrato"), `"><div class="amt`)
		if localAmountIsNegative(p.Statement.Amount) {
			w.s(` negative`)
		}
		w.s(`">`)
		w.e(w.l.Money(p.Statement.Amount, p.Statement.Currency))
		w.s(`</div><div class="date">`)
		w.e(w.l.date(p.Statement.OccurredAt))
		w.s(`</div>`)
		if p.Statement.Description != "" {
			w.s(`<div class="desc">`)
			w.e(p.Statement.Description)
			w.s(`</div>`)
		}
		w.s(`<div class="id">`)
		w.writeID(p.Statement.Reference, p.Statement.ExternalID)
		w.s(`</div></td><td data-label="`, w.l.T("Livro"), `">`)
		for _, entry := range p.Ledger {
			w.s(`<div class="entry"><div class="amt`)
			if localAmountIsNegative(entry.Amount) {
				w.s(` negative`)
			}
			w.s(`">`)
			w.e(w.l.Money(entry.Amount, entry.Currency))
			w.s(`</div><div class="date">`)
			w.e(w.l.date(entry.OccurredAt))
			w.s(`</div>`)
			if entry.Description != "" {
				w.s(`<div class="desc">`)
				w.e(entry.Description)
				w.s(`</div>`)
			}
			w.s(`<div class="id">`)
			w.writeID(entry.Reference, entry.ExternalID)
			w.s(`</div></div>`)
		}
		w.s(`</td><td data-label="`, w.l.T("Evidências"), `"><ul class="signals">`)
		for _, sig := range p.Signals {
			w.s(`<li><span class="lbl">`)
			w.e(sig.Label)
			w.s(`</span> <span class="pts">`)
			if sig.Points > 0 {
				w.s(`+`)
			}
			w.n(sig.Points)
			w.s(`</span> — `)
			w.e(sig.Detail)
			w.s(`</li>`)
		}
		w.s(`</ul>`)
		if len(p.Alternatives) > 0 {
			w.s(`<div class="alt-title">`, l.T("Também pontuou:"), `</div><ul class="alts">`)
			for _, alt := range p.Alternatives {
				w.s(`<li><b>`)
				w.e(w.l.Money(alt.Ledger.Amount, alt.Ledger.Currency))
				w.s(`</b> `)
				w.e(w.l.date(alt.Ledger.OccurredAt))
				if alt.Ledger.Description != "" {
					w.s(` `)
					w.e(alt.Ledger.Description)
				}
				if idLine := compactIDLine(alt.Ledger.Reference, alt.Ledger.ExternalID); idLine != "" {
					w.s(` <span class="id">`)
					w.e(idLine)
					w.s(`</span>`)
				}
				w.s(` <span class="pts">score `)
				w.n(alt.Score)
				w.s(`</span></li>`)
			}
			w.s(`</ul>`)
		}
		if nonZeroAmount(p.AmountDiff) {
			w.s(`<div class="why">`, l.T("Diferença de valor:"), ` `)
			w.e(w.l.Money(p.AmountDiff, p.Statement.Currency))
			w.s(`</div>`)
		}
		if p.TimeDiff != "0s" {
			w.s(`<div class="why">`, l.T("Diferença de data:"), ` `)
			w.e(w.l.window(p.TimeDiff))
			w.s(`</div>`)
		}
		w.s(`</td></tr>`)
	}
	return w.html()
}

func (w *htmlRowsBuilder) writeID(reference, externalID string) {
	if reference != "" {
		w.e(reference)
		if externalID != "" {
			w.s(` · `)
		}
	}
	w.e(externalID)
}

func renderMatchedRows(l Language, pairs []LocalPair) template.HTML {
	w := htmlRowsBuilder{l: l}
	w.b.Grow(len(pairs) * 320)
	for _, p := range pairs {
		stmtRef := strings.TrimSpace(p.Statement.Reference)
		w.s(`<tr><td>`)
		w.e(w.l.date(p.Statement.OccurredAt))
		w.s(`</td><td><b`)
		if localAmountIsNegative(p.Statement.Amount) {
			w.s(` class="neg"`)
		}
		w.s(`>`)
		w.e(w.l.Money(p.Statement.Amount, p.Statement.Currency))
		w.s(`</b>`)
		if p.Statement.Description != "" {
			w.s(` `)
			w.e(p.Statement.Description)
		}
		if idLine := compactIDLine(p.Statement.Reference, p.Statement.ExternalID); idLine != "" {
			w.s(`<br><small>`)
			w.e(idLine)
			w.s(`</small>`)
		}
		w.s(`</td><td>`)
		for _, entry := range p.Ledger {
			w.s(`<div><b`)
			if localAmountIsNegative(entry.Amount) {
				w.s(` class="neg"`)
			}
			w.s(`>`)
			w.e(w.l.Money(entry.Amount, entry.Currency))
			w.s(`</b>`)
			if entry.Description != "" {
				w.s(` `)
				w.e(entry.Description)
			}
			w.s(` <small>`)
			w.e(w.l.date(entry.OccurredAt))
			idLine := compactIDLine(entry.Reference, entry.ExternalID)
			if stmtRef != "" && idLine == stmtRef {
				// Same document reference already shown on the statement side.
				idLine = ""
			}
			if idLine != "" {
				w.s(` · `)
				w.e(idLine)
			}
			w.s(`</small></div>`)
		}
		w.s(`</td><td><span class="chip matched">`, l.T("Conciliado"), `</span> <span class="score">score `)
		w.n(p.Score)
		w.s(`</span>`)
		if p.Grouped {
			w.s(` <small>`)
			w.n(len(p.Ledger))
			w.s(` `, l.T("lançamentos"), `</small>`)
		}
		w.s(`<div class="ev">`)
		w.e(compactLocalEvidence(l, p))
		w.s(`</div></td></tr>`)
	}
	return w.html()
}

func renderOrphanRows(l Language, orphans []LocalEntry) template.HTML {
	w := htmlRowsBuilder{l: l}
	w.b.Grow(len(orphans) * 200)
	for _, entry := range orphans {
		w.s(`<tr><td data-label="`, w.l.T("Data"), `" class="date">`)
		w.e(w.l.date(entry.OccurredAt))
		w.s(`</td><td data-label="`, w.l.T("Identificação"), `"><div class="id">`)
		w.e(entry.ExternalID)
		w.s(`</div>`)
		if entry.Reference != "" {
			w.s(`<div class="id">`)
			w.e(entry.Reference)
			w.s(`</div>`)
		}
		w.s(`</td><td data-label="`, w.l.T("Descrição"), `">`)
		if entry.Description != "" {
			w.e(entry.Description)
		} else {
			w.s(`<span class="muted">–</span>`)
		}
		w.s(`</td><td data-label="`, w.l.T("Valor"), `" class="amt`)
		if localAmountIsNegative(entry.Amount) {
			w.s(` negative`)
		}
		w.s(`">`)
		w.e(w.l.Money(entry.Amount, entry.Currency))
		w.s(`</td></tr>`)
	}
	return w.html()
}

func renderRejectedRows(l Language, rows []RejectedRow) template.HTML {
	w := htmlRowsBuilder{l: l}
	w.b.Grow(len(rows) * 160)
	for _, row := range rows {
		w.s(`<tr><td data-label="`, w.l.T("Lado"), `">`)
		if row.Side == "statement" {
			w.s(l.T("Extrato"))
		} else {
			w.s(l.T("Livro"))
		}
		w.s(`</td><td data-label="`, w.l.T("Motivo"), `" class="rejected-msg">`)
		w.e(row.Message)
		w.s(`</td></tr>`)
	}
	return w.html()
}

func renderUncheckedRows(l Language, lines []UncheckedLine) template.HTML {
	w := htmlRowsBuilder{l: l}
	for _, line := range lines {
		w.s(`<tr><td data-label="`, w.l.T("Referência"), `">`)
		if line.Reference != "" {
			w.e(line.Reference)
		} else {
			w.s(`<span class="id">`)
			w.e(line.RecordID)
			w.s(`</span>`)
		}
		w.s(`</td><td data-label="`, w.l.T("Descrição"), `">`)
		w.e(line.Description)
		w.s(`</td><td data-label="`, w.l.T("Conferência"), `">`)
		w.e(l.T(line.Check))
		w.s(`</td><td data-label="`, w.l.T("Motivo"), `">`)
		w.e(l.T(line.Reason))
		w.s("</td></tr>\n")
	}
	return w.html()
}
