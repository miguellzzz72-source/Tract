package reconciliation

// The lines of a statement that say how much was in the account. They carry a date and
// often an amount, and are not movements: matched, a large balance would pair with an
// unrelated entry. A movement taken for one is lost without a word, so a description
// that says anything else is a movement.

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// balanceSummaryPrefixes are the labels banks give a balance line, normalized.
var balanceSummaryPrefixes = []string{
	"saldo anterior",
	"saldo inicial",
	"saldo final",
	"saldo atual",
	"saldo do dia",
	"saldo disponivel",
	"saldo bloqueado",
	"saldo em conta",
	"saldo total",
	"saldo consolidado",
	"saldo de abertura",
	"saldo de fechamento",
	"saldo em ",
}

// balanceLabelWords are the only words a balance line may have, besides dates and the
// number of the account.
var balanceLabelWords = wordSet("saldo anterior inicial final atual disponivel bloqueado total consolidado " +
	"abertura fechamento dia mes periodo data r$ a ao o ate da de do em na no")

// accountWords are the ones a number may follow.
var accountWords = wordSet("agencia ag conta cc c/c corrente poupanca")

// writtenDate is a date with the month in words: "31 de outubro de 2026", "out/2026".
var writtenDate = regexp.MustCompile(`(^|\s)(\d{1,2}º?\s+(de\s+)?)?` +
	`(janeiro|fevereiro|marco|abril|maio|junho|julho|agosto|setembro|outubro|novembro|dezembro|` +
	`jan|fev|mar|abr|mai|jun|jul|ago|set|out|nov|dez)` +
	`(/\d{2}(\d{2})?|\s+(de\s+)?\d{4})?([\s.,;:)]|$)`)

var accountNumber = regexp.MustCompile(`^\d[\d./-]*x?$`)

var balanceDateLayouts = []string{
	"2/1/2006", "2/1/06", "2/1", "1/2006", "2-1-2006", "2.1.2006", "2006-01-02", "15:04", "15:04:05",
}

var balanceAccentReplacer = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c",
)

func wordSet(words string) map[string]bool {
	set := map[string]bool{}
	for _, word := range strings.Fields(words) {
		set[word] = true
	}
	return set
}

// isBalanceSummary reports whether a statement description is the label of a balance
// line ("Saldo anterior", "SALDO FINAL 30/11/2026", "Saldo em conta corrente 123-4") and
// nothing else. "Saldo em atraso cliente X" is a movement.
func isBalanceSummary(description string) bool {
	desc := balanceAccentReplacer.Replace(strings.ToLower(strings.TrimSpace(description)))
	desc = strings.Trim(strings.Join(strings.Fields(desc), " "), ".-:* ")
	if desc == "saldo" {
		return true
	}
	if !slices.ContainsFunc(balanceSummaryPrefixes, func(prefix string) bool { return strings.HasPrefix(desc, prefix) }) {
		return false
	}

	account := false
	for _, word := range strings.Fields(writtenDate.ReplaceAllString(desc, " ")) {
		word = strings.Trim(word, ".,;:-–—·|*()[]")
		switch {
		case word == "":
		case accountWords[word]:
			account = true
		case balanceLabelWords[word], isBalanceDate(word):
			account = false
		case account && accountNumber.MatchString(word):
			account = false
		default:
			return false
		}
	}
	return true
}

func isBalanceDate(word string) bool {
	return slices.ContainsFunc(balanceDateLayouts, func(layout string) bool {
		_, err := time.Parse(layout, word)
		return err == nil
	})
}

// isEmptyBalance reports whether a row is a balance line with nothing, or a dash, where
// the amount goes. Without an amount there is no movement to lose, so any description
// that opens with the word is enough.
func isEmptyBalance(description string, amounts ...string) bool {
	for _, raw := range amounts {
		if strings.Trim(sanitizeNumeric(raw), "-–— ") != "" {
			return false
		}
	}
	words := strings.FieldsFunc(strings.ToLower(description), func(r rune) bool { return !unicode.IsLetter(r) })
	return len(words) > 0 && (words[0] == "saldo" || words[0] == "saldos")
}
