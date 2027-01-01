package api

import (
	"fmt"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/pager"
)

// WithPager tells the operator's phone what waits for them. Nil tells nothing.
func (a *Api) WithPager(p *pager.Pager) *Api {
	a.pager = p
	return a
}

// The messages pass through a server of somebody else, so they never say who it is.

func (a Api) pageSignup() {
	a.pager.Send("Conta nova no Tract", "Uma empresa acabou de criar conta.", "")
}

func (a Api) pageClaim(r *billing.Receipt) {
	plan := r.Recurrence.PlanID
	if p, ok := billing.PlanByID(plan); ok {
		plan = p.Name
	}
	what := "pelo plano " + plan
	if r.Kind == billing.KindLines {
		what = "pelas linhas acima do plano " + plan
	}
	a.pager.Send("Pix para conferir", fmt.Sprintf("Um cliente diz que pagou %s %s. Veja no banco e confirme em Plano e uso.", reais(r.AmountCents), what), "plano")
}

// reais writes the price of a plan as people read it: R$ 1.497,00.
func reais(cents int64) string {
	whole := fmt.Sprint(cents / 100)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "." + whole[i:]
	}
	return fmt.Sprintf("R$ %s,%02d", whole, cents%100)
}
