package reconciliation

// The local HTML report.
//
// It is one file with no scripts and no external assets, font included: an operator can open
// it offline, attach it to an e-mail, or commit it next to a close. The styling
// follows the site (website/DESIGN.md).

import (
	"bytes"
	"cmp"
	_ "embed"
	"encoding/base64"
	"html/template"
	"slices"
	"strings"
)

//go:embed report_template.html
var localReportTemplateSource string

// localReportFont is Mona Sans (SIL Open Font License) cut to Latin-1 and to the weights
// and widths the template uses.
//
//go:embed report_font.woff2
var localReportFont []byte

// localReportTemplates holds the same page in each language.
var localReportTemplates = map[Language]*template.Template{
	Portuguese: localReportTemplate(Portuguese),
	English:    localReportTemplate(English),
}

func localReportTemplate(l Language) *template.Template {
	return template.Must(template.New("local-report").Funcs(template.FuncMap{
		"t":          func(text string) template.HTML { return template.HTML(l.T(text)) },
		"money":      l.Money,
		"dateTime":   l.dateTime,
		"day":        l.calendarDay,
		"window":     l.window,
		"add":        func(a, b int) int { return a + b },
		"isNegative": func(amount string) bool { return strings.HasPrefix(strings.TrimSpace(amount), "-") },
		"nonZero":    nonZeroAmount,
		"count":      l.count,
		"explained":  l.explained,
		"feeTable": func(rows []FeeFinding, currency string) feeTable {
			return feeTable{Rows: rows, Currency: currency}
		},
	}).Parse(strings.Replace(localReportTemplateSource, "__REPORT_FONT__", base64.StdEncoding.EncodeToString(localReportFont), 1)))
}

// feeTable feeds the template shared by the over and undercharge tables.
type feeTable struct {
	Rows     []FeeFinding
	Currency string
}

// reportHTMLView keeps the page shell in the template and carries the large
// tables as prebuilt, already-escaped rows. Review and ambiguous pairs keep
// the full evidence prose; auto-confirmed pairs are by far the majority on a
// month-sized close and get a compact row instead. On a 10k-order close the
// pairs table was 88% of a 30MB report.
type reportHTMLView struct {
	*LocalReport
	MatchedCount   int
	AttentionCount int
	MatchedRows    template.HTML
	AttentionRows  template.HTML
	CaseRows       template.HTML
	FindingsRows   template.HTML
	OrphanRows     template.HTML
	RejectedRows   template.HTML
	// UncheckedCounts sums Contract.Unchecked; empty without a contract.
	UncheckedCounts []uncheckedCount
	UncheckedRows   template.HTML
}

// uncheckedCount is how many lines one check skipped for one reason.
type uncheckedCount struct {
	Check, Reason string
	Count         int
}

// countUnchecked groups by check and reason, never by line alone: the same line
// is listed once for its fee and once for its term.
func countUnchecked(contract *ContractReport) []uncheckedCount {
	var out []uncheckedCount
	at := map[uncheckedCount]int{}
	for _, line := range contract.Unchecked {
		key := uncheckedCount{Check: line.Check, Reason: line.Reason}
		i, seen := at[key]
		if !seen {
			i = len(out)
			at[key] = i
			out = append(out, key)
		}
		out[i].Count++
	}
	slices.SortStableFunc(out, func(a, b uncheckedCount) int {
		return cmp.Or(cmp.Compare(b.Check, a.Check), cmp.Compare(b.Count, a.Count))
	})
	return out
}

func buildReportHTMLView(report *LocalReport) reportHTMLView {
	attention := make([]LocalPair, 0, len(report.Pairs))
	matched := make([]LocalPair, 0, len(report.Pairs))
	for _, p := range report.Pairs {
		if p.Status == PairMatched {
			matched = append(matched, p)
		} else {
			attention = append(attention, p)
		}
	}
	l := report.Config.Language
	view := reportHTMLView{
		LocalReport:    report,
		MatchedCount:   len(matched),
		AttentionCount: len(attention),
		MatchedRows:    renderMatchedRows(l, matched),
		AttentionRows:  renderAttentionRows(l, attention),
		CaseRows:       renderCaseRows(l, report.Cases),
		FindingsRows:   renderFindingsRows(l, report.Findings),
		OrphanRows:     renderOrphanRows(l, report.Orphans),
		RejectedRows:   renderRejectedRows(l, report.Rejected),
	}
	if report.Contract != nil {
		view.UncheckedCounts = countUnchecked(report.Contract)
		view.UncheckedRows = renderUncheckedRows(l, report.Contract.Unchecked)
	}
	return view
}

// RenderLocalReportHTML renders the self-contained report.
func RenderLocalReportHTML(report *LocalReport) ([]byte, error) {
	if report == nil {
		return nil, ErrInvalidSource
	}
	view := buildReportHTMLView(report)
	var buf bytes.Buffer
	if err := localReportTemplates[report.Config.Language.known()].Execute(&buf, view); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func nonZeroAmount(amount string) bool {
	for _, r := range amount {
		if r >= '1' && r <= '9' {
			return true
		}
	}
	return false
}
