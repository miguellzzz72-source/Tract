package push

import (
	"fmt"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/reconciliation"
)

// The notice of the day goes out at 8 in the morning of Brazil, which has no summer time.
var brazil = time.FixedZone("BRT", -3*60*60)

// DailySchedule is when, as the scheduler reads it: 11:00 UTC wherever the server is.
const DailySchedule = "CRON_TZ=UTC 0 11 * * *"

// Day is the day a notice is about, and since is what counts as new in it.
func Day(now time.Time) (day string, since time.Time) {
	return now.In(brazil).Format(time.DateOnly), now.Add(-24 * time.Hour)
}

// DailyMessage says in two lines how the day stands. Ok is false when nothing happened: a notice
// that says nothing teaches people not to read the next one.
func DailyMessage(t *reconciliation.Today, showMoney bool) (m Message, ok bool) {
	if !t.Anything() {
		return Message{}, false
	}
	failed := ""
	if len(t.Failed) > 0 {
		failed = "Não deu para buscar " + join(t.Failed) + "."
	}
	if t.Lines == 0 {
		return Message{Title: failed, Body: "Veja a conexão em Fontes. Até voltar, essa conta não é conferida.", URL: "#/fontes"}, true
	}
	checked := count(t.Lines, "linha conferida", "linhas conferidas") + " desde ontem."
	var parts []string
	switch {
	case t.New.Cases > 0:
		m = Message{Title: count(t.New.Cases, "caso novo para ver", "casos novos para ver"), URL: "#/achados"}
		if money := amounts(t.New.Money, showMoney); money != "" {
			parts = append(parts, money+" fora do lugar.")
		}
		parts = append(parts, fmt.Sprintf("%d de %s com par.", t.Matched, count(t.Lines, "linha", "linhas")))
	case t.Open.Cases > 0:
		m = Message{Title: "O que chegou bateu", URL: "#/achados"}
		waiting := count(t.Open.Cases, "caso de antes ainda espera", "casos de antes ainda esperam")
		if money := amounts(t.Open.Money, showMoney); money != "" {
			waiting += ", " + money
		}
		parts = append(parts, checked, waiting+".")
	case t.Matched == t.Lines:
		m = Message{Title: "Tudo bateu", URL: "#/"}
		parts = append(parts, checked)
	default:
		m = Message{Title: "Nada em aberto", URL: "#/"}
		parts = append(parts, checked)
	}
	if failed != "" {
		parts = append(parts, failed)
	}
	m.Body = strings.Join(parts, " ")
	return m, true
}

// Welcome is what a test says while there is nothing to tell.
func Welcome() Message {
	return Message{Title: "Resumo do dia ligado", Body: "Ele chega às 8h, só quando houver novidade.", URL: "#/"}
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func join(names []string) string {
	if len(names) < 3 {
		return strings.Join(names, " e ")
	}
	return fmt.Sprintf("%s e mais %d", names[0], len(names)-1)
}

func amounts(list []reconciliation.Money, show bool) string {
	if !show {
		return ""
	}
	out := make([]string, 0, len(list))
	for _, m := range list {
		out = append(out, reconciliation.FormatLocalMoney(m.Amount, m.Currency))
	}
	return strings.Join(out, " e ")
}
