package reconciliation

// The local HTML report.
//
// It is one file with no scripts and no external assets: an operator can open
// it offline, attach it to an e-mail, or commit it next to a close. The styling
// follows the reconciliation panel so the two feel like one product.

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"strings"
	"time"
)

//go:embed report_template.html
var localReportTemplateSource string

var localReportTemplate = template.Must(template.New("local-report").Funcs(template.FuncMap{
	"money":      FormatLocalMoney,
	"date":       formatLocalDate,
	"dateTime":   formatLocalDateTime,
	"brDate":     formatBRDate,
	"window":     formatLocalWindow,
	"add":        func(a, b int) int { return a + b },
	"isNegative": func(amount string) bool { return strings.HasPrefix(strings.TrimSpace(amount), "-") },
	"nonZero":    nonZeroAmount,
}).Parse(localReportTemplateSource))

// RenderLocalReportHTML renders the self-contained report.
func RenderLocalReportHTML(report *LocalReport) ([]byte, error) {
	if report == nil {
		return nil, ErrInvalidSource
	}
	var buf bytes.Buffer
	if err := localReportTemplate.Execute(&buf, report); err != nil {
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

func nonZeroAmount(amount string) bool {
	for _, r := range amount {
		if r >= '1' && r <= '9' {
			return true
		}
	}
	return false
}
