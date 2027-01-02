package push

import (
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
)

func TestDailyMessage(t *testing.T) {
	cases := func(n int, amount string) reconciliation.CaseMoney {
		return reconciliation.CaseMoney{Cases: n, Money: []reconciliation.Money{{Amount: amount, Currency: "BRL"}}}
	}
	for name, c := range map[string]struct {
		today reconciliation.Today
		money bool
		want  Message
	}{
		"something new": {reconciliation.Today{Lines: 48, Matched: 46, New: cases(2, "1310.00"), Open: cases(5, "9000.00")}, true,
			Message{"2 casos novos para ver", "R$ 1.310,00 fora do lugar. 46 de 48 linhas com par.", "#/achados"}},
		"on a locked screen": {reconciliation.Today{Lines: 1, New: cases(1, "310.00"), Open: cases(1, "310.00")}, false,
			Message{"1 caso novo para ver", "0 de 1 linha com par.", "#/achados"}},
		"only what was there before": {reconciliation.Today{Lines: 48, Matched: 48, Open: cases(1, "90.00")}, true,
			Message{"O que chegou bateu", "48 linhas conferidas desde ontem. 1 caso de antes ainda espera, R$ 90,00.", "#/achados"}},
		"a good day":      {reconciliation.Today{Lines: 48, Matched: 48}, true, Message{"Tudo bateu", "48 linhas conferidas desde ontem.", "#/"}},
		"decided already": {reconciliation.Today{Lines: 48, Matched: 47}, true, Message{"Nada em aberto", "48 linhas conferidas desde ontem.", "#/"}},
		"a source that failed": {reconciliation.Today{Failed: []string{"Stripe"}, Open: cases(1, "90.00")}, true,
			Message{"Não deu para buscar Stripe.", "Veja a conexão em Fontes. Até voltar, essa conta não é conferida.", "#/fontes"}},
		"both": {reconciliation.Today{Lines: 2, Matched: 2, Failed: []string{"Stripe", "Asaas"}}, true,
			Message{"Tudo bateu", "2 linhas conferidas desde ontem. Não deu para buscar Stripe e Asaas.", "#/"}},
	} {
		got, ok := DailyMessage(&c.today, c.money)
		assert.True(t, ok, name)
		assert.Equal(t, c.want, got, name)
	}
	_, ok := DailyMessage(&reconciliation.Today{Open: cases(3, "90.00")}, true)
	assert.False(t, ok, "nothing happened since yesterday")
}

func TestDayIsTheOneInBrazil(t *testing.T) {
	day, since := Day(time.Date(2027, 1, 5, 2, 0, 0, 0, time.UTC))
	assert.Equal(t, "2027-01-04", day)
	assert.Equal(t, time.Date(2027, 1, 4, 2, 0, 0, 0, time.UTC), since)
}
