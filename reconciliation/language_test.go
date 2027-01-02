package reconciliation

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// literal joins a string written in one piece or added up from several.
func literal(e ast.Expr) (string, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		text, err := strconv.Unquote(e.Value)
		return text, err == nil && e.Kind == token.STRING
	case *ast.BinaryExpr:
		left, a := literal(e.X)
		right, b := literal(e.Y)
		return left + right, a && b && e.Op == token.ADD
	}
	return "", false
}

// reportSentences are the texts the code and the template ask to be translated.
func reportSentences(t *testing.T) map[string]bool {
	t.Helper()
	found := map[string]bool{}
	for _, file := range []string{"local.go", "cases.go", "cases_text.go", "localfile.go", "dates.go", "cause.go", "cause_rules.go", "pdf.go", "provider_export.go", "report_html_rows.go", "language.go"} {
		tree, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		require.NoError(t, err)
		ast.Inspect(tree, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			name := ""
			switch f := call.Fun.(type) {
			case *ast.SelectorExpr:
				name = f.Sel.Name
			case *ast.Ident:
				name = f.Name
			}
			if name != "T" && name != "in" && name != "count" {
				return true
			}
			for _, arg := range call.Args {
				if text, ok := literal(arg); ok {
					found[text] = true
				}
			}
			return true
		})
	}
	for _, m := range regexp.MustCompile("\\{\\{t (?:\"([^\"]+)\"|`([^`]+)`)\\}\\}").FindAllStringSubmatch(localReportTemplateSource, -1) {
		found[m[1]+m[2]] = true
	}
	for _, m := range regexp.MustCompile(`\{\{count [^"}]+"([^"]+)" "([^"]+)"\}\}`).FindAllStringSubmatch(localReportTemplateSource, -1) {
		found[m[1]], found[m[2]] = true, true
	}
	// Texts that reach T from a function or a constant.
	for _, kind := range []string{ExcMissingInLedger, ExcOrphanInLedger, ExcAmbiguousMatch, ExcAmountMismatch, ExcDateMismatch} {
		found[LocalKindLabel(kind)], found[localSuggestion(kind)] = true, true
	}
	for _, severity := range []string{SeverityHigh, SeverityMedium, SeverityLow} {
		found[LocalSeverityLabel(severity)] = true
	}
	for _, status := range []string{PairMatched, PairReview, PairAmbiguous} {
		found[localPairStatusLabel(status)] = true
	}
	for _, signal := range []string{SignalReference, SignalAmount, SignalDate, SignalDescription, SignalGroup, SignalOnly, SignalAmbiguity} {
		found[LocalSignalLabel(signal)] = true
	}
	for _, file := range []string{"contract_check.go", "contract_versions.go"} {
		tree, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		require.NoError(t, err)
		ast.Inspect(tree, func(n ast.Node) bool {
			spec, ok := n.(*ast.ValueSpec)
			if ok && (strings.HasPrefix(spec.Names[0].Name, "reason") || strings.HasPrefix(spec.Names[0].Name, "check")) {
				if text, ok := literal(spec.Values[0]); ok {
					found[text] = true
				}
			}
			return true
		})
	}
	for _, text := range []string{"extrato", "livro", "valor", "data", "Registrado, mas não entrou", "Entrou sem explicação", "Saiu sem explicação", "Registrado, mas não saiu"} {
		found[text] = true
	}
	return found
}

func TestEverySentenceHasEnglish(t *testing.T) {
	verbs := regexp.MustCompile(`%[a-z]`)
	sentences := reportSentences(t)
	assert.Greater(t, len(sentences), 150)
	for text := range sentences {
		translated, ok := english[text]
		if !ok {
			t.Errorf("no English for %q", text)
			continue
		}
		assert.Equal(t, verbs.FindAllString(text, -1), verbs.FindAllString(translated, -1), text)
	}
	for text := range english {
		assert.True(t, sentences[text], "nothing says %q any more", text)
	}
}
