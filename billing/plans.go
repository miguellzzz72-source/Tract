// Package billing is the commercial layer around reconciliation: plans,
// entitlements, monthly usage metering, subscription checkout/webhook handling
// and signed offline licenses for self-hosted deployments.
//
// It depends on nothing else in the repository. The hosted API attaches it as
// an optional module (WithBilling) and a deployment that never enables it keeps
// behaving exactly as before, with no quota and no plan.
package billing

import "fmt"

// Plan identifiers. They are stable strings because they travel inside webhook
// custom_data, license tokens and usage rows; renaming one would orphan every
// subscription already created under it.
const (
	PlanFree       = "free"
	PlanStarter    = "starter"
	PlanPro        = "pro"
	PlanEnterprise = "enterprise"
)

const (
	CurrencyBRL = "BRL"

	// TrialDays is how long the cardless trial runs. It grants the trial plan
	// (Pro by default) so the evaluation sees the product at full strength.
	TrialDays = 14
	// DefaultTrialPlan is the plan a trial unlocks.
	DefaultTrialPlan = PlanPro

	IntervalMonthly = "monthly"
	IntervalYearly  = "yearly"
)

// Plan is one row of the pricing table.
//
// Prices are integer cents. IncludedLines is the monthly quota of unique
// statement lines; when Unlimited is true it is reported as -1. Overage is
// only billed on self-serve paid plans with a positive per-line price.
type Plan struct {
	ID                  string   `json:"id"`
	Name                string   `json:"name"`
	Description         string   `json:"description"`
	Currency            string   `json:"currency"`
	MonthlyPriceCents   int64    `json:"monthly_price_cents"`
	YearlyPriceCents    int64    `json:"yearly_price_cents"`
	IncludedLines       int64    `json:"included_lines"`
	Unlimited           bool     `json:"unlimited,omitempty"`
	OveragePerLineCents int64    `json:"overage_per_line_cents"`
	SelfServe           bool     `json:"self_serve"`
	ContactSales        bool     `json:"contact_sales,omitempty"`
	Features            []string `json:"features"`
}

// YearlyMonthlyCents is the effective monthly price when paying yearly. It is
// what the pricing page shows under "billed annually"; zero when there is no
// yearly price.
func (p Plan) YearlyMonthlyCents() int64 {
	if p.YearlyPriceCents <= 0 {
		return 0
	}
	return p.YearlyPriceCents / 12
}

// catalog is the single source of truth for what each plan grants. The API,
// the console and the pricing page all read from here, so a price change is a
// one-line edit that cannot drift between surfaces.
var catalog = []Plan{
	{
		ID:                  PlanFree,
		Name:                "Free",
		Description:         "Para provar o valor com o seu próprio extrato.",
		Currency:            CurrencyBRL,
		MonthlyPriceCents:   0,
		YearlyPriceCents:    0,
		IncludedLines:       300,
		OveragePerLineCents: 0,
		SelfServe:           true,
		Features: []string{
			"300 linhas de extrato únicas por mês",
			"Conciliação completa: matching, exceções e fechamento",
			"CLI e conciliador no navegador ilimitados",
			"Relatório explicável em HTML e JSON",
		},
	},
	{
		ID:                  PlanStarter,
		Name:                "Starter",
		Description:         "Para times financeiros que fecham o mês na mão.",
		Currency:            CurrencyBRL,
		MonthlyPriceCents:   49700,
		YearlyPriceCents:    497000,
		IncludedLines:       5000,
		OveragePerLineCents: 5,
		SelfServe:           true,
		Features: []string{
			"5.000 linhas de extrato por mês",
			"Excedente a R$ 0,05 por linha",
			"Conectores de PSP e bancos",
			"Fechamento assinado e trilha de auditoria",
			"Suporte por e-mail em até 1 dia útil",
		},
	},
	{
		ID:                  PlanPro,
		Name:                "Pro",
		Description:         "Para marketplaces e PSPs com volume recorrente.",
		Currency:            CurrencyBRL,
		MonthlyPriceCents:   149700,
		YearlyPriceCents:    1497000,
		IncludedLines:       50000,
		OveragePerLineCents: 3,
		SelfServe:           true,
		Features: []string{
			"50.000 linhas de extrato por mês",
			"Excedente a R$ 0,03 por linha",
			"Tudo do Starter",
			"Suporte prioritário em até 4 horas úteis",
			"Licença self-hosted incluída",
		},
	},
	{
		ID:                  PlanEnterprise,
		Name:                "Enterprise",
		Description:         "Para operações reguladas, auditoria e volume ilimitado.",
		Currency:            CurrencyBRL,
		MonthlyPriceCents:   0,
		YearlyPriceCents:    0,
		IncludedLines:       0,
		Unlimited:           true,
		OveragePerLineCents: 0,
		SelfServe:           false,
		ContactSales:        true,
		Features: []string{
			"Volume ilimitado de linhas",
			"SSO, RBAC e retenção estendida",
			"SLA de 99,9% com plantão",
			"Deploy dedicado ou self-hosted licenciado",
			"Onboarding e migração assistidos",
		},
	},
}

// Catalog returns a copy of the plan list in display order. Copying keeps a
// caller from mutating the package-level catalog.
func Catalog() []Plan {
	out := make([]Plan, len(catalog))
	for i, p := range catalog {
		out[i] = p
		out[i].Features = append([]string(nil), p.Features...)
	}
	return out
}

// PlanByID looks up a plan in the catalog.
func PlanByID(id string) (Plan, bool) {
	for _, p := range catalog {
		if p.ID == id {
			p.Features = append([]string(nil), p.Features...)
			return p, true
		}
	}
	return Plan{}, false
}

// MustPlan is PlanByID for code paths that already validated the identifier.
func MustPlan(id string) Plan {
	p, ok := PlanByID(id)
	if !ok {
		panic(fmt.Sprintf("billing: unknown plan %q", id))
	}
	return p
}

// NormalizeInterval maps empty to monthly and rejects anything else.
func NormalizeInterval(interval string) (string, error) {
	switch interval {
	case "", IntervalMonthly:
		return IntervalMonthly, nil
	case IntervalYearly:
		return IntervalYearly, nil
	default:
		return "", fmt.Errorf("%w: interval must be monthly or yearly", ErrInvalidRequest)
	}
}
