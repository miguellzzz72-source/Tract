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
	"fmt"
	"html/template"
	"slices"
	"strconv"
	"strings"
	"time"
)

//go:embed report_template.html
var localReportTemplateSource string

// localReportFont is Mona Sans (SIL Open Font License) cut to Latin-1 and to the weights
// and widths the template uses.
//
//go:embed report_font.woff2
var localReportFont []byte

var localReportTemplate = template.Must(template.New("local-report").Funcs(template.FuncMap{
	"money":      FormatLocalMoney,
	"date":       formatLocalDate,
	"dateTime":   formatLocalDateTime,
	"brDate":     formatBRDate,
	"window":     formatLocalWindow,
	"add":        func(a, b int) int { return a + b },
	"isNegative": func(amount string) bool { return strings.HasPrefix(strings.TrimSpace(amount), "-") },
	"nonZero":    nonZeroAmount,
	"count":      countLabel,
	"feeTable": func(rows []FeeFinding, currency string) feeTable {
		return feeTable{Rows: rows, Currency: currency}
	},
}).Parse(strings.Replace(localReportTemplateSource, "__REPORT_FONT__", base64.StdEncoding.EncodeToString(localReportFont), 1)))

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
	view := reportHTMLView{
		LocalReport:    report,
		MatchedCount:   len(matched),
		AttentionCount: len(attention),
		MatchedRows:    renderMatchedRows(matched),
		AttentionRows:  renderAttentionRows(attention),
		CaseRows:       renderCaseRows(report.Cases),
		FindingsRows:   renderFindingsRows(report.Findings),
		OrphanRows:     renderOrphanRows(report.Orphans),
		RejectedRows:   renderRejectedRows(report.Rejected),
	}
	if report.Contract != nil {
		view.UncheckedCounts = countUnchecked(report.Contract)
		view.UncheckedRows = renderUncheckedRows(report.Contract.Unchecked)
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
	if err := localReportTemplate.Execute(&buf, view); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// FormatLocalMoney renders a decimal amount string with pt-BR separators and
// the currency symbol. It works on the exact string FormatAmount produced, so
// no float ever touches the value.
func FormatLocalMoney(amount, currency string) string {
	amount = strings.TrimSpace(amount)
	if amount == "" {
		return "–"
	}
	negative := strings.HasPrefix(amount, "-")
	amount = strings.TrimPrefix(amount, "-")
	amount = strings.TrimPrefix(amount, "+")

	intPart, fracPart, _ := strings.Cut(amount, ".")
	var grouped strings.Builder
	for i := 0; i < len(intPart); i++ {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			grouped.WriteByte('.')
		}
		grouped.WriteByte(intPart[i])
	}
	out := grouped.String()
	if fracPart != "" {
		out += "," + fracPart
	}
	symbol := strings.ToUpper(strings.TrimSpace(currency))
	if symbol == "BRL" {
		symbol = "R$"
	}
	if symbol != "" {
		out = symbol + " " + out
	}
	if negative {
		out = "-" + out
	}
	return out
}

// formatLocalDate shows the calendar day, adding the time only when the file
// actually carried one. Date-only statement lines parse to midnight UTC.
func formatLocalDate(t time.Time) string {
	if t.IsZero() {
		return "–"
	}
	t = t.UTC()
	if t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 {
		return t.Format("02/01/2006")
	}
	return t.Format("02/01/2006 15:04")
}

func formatLocalDateTime(t time.Time) string {
	if t.IsZero() {
		return "–"
	}
	return t.UTC().Format("02/01/2006 15:04") + " UTC"
}

// formatBRDate turns a report's YYYY-MM-DD period boundary into dd/mm/yyyy.
func formatBRDate(value string) string {
	if t, err := time.Parse("2006-01-02", strings.TrimSpace(value)); err == nil {
		return t.Format("02/01/2006")
	}
	return value
}

// formatLocalWindow renders a Go duration as the window an operator set.
func formatLocalWindow(value string) string {
	d, err := time.ParseDuration(strings.TrimSpace(value))
	if err != nil || d <= 0 {
		return value
	}
	if d%(24*time.Hour) == 0 {
		days := int(d / (24 * time.Hour))
		if days == 1 {
			return "1 dia"
		}
		return fmt.Sprintf("%d dias", days)
	}
	return d.String()
}

// countLabel writes "1 caso" and "2 casos".
func countLabel(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func nonZeroAmount(amount string) bool {
	for _, r := range amount {
		if r >= '1' && r <= '9' {
			return true
		}
	}
	return false
}
