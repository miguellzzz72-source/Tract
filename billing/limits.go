package billing

import "fmt"

// Unlimited is the limit of a plan that has none.
const Unlimited = -1

// Limits is what a plan includes besides statement lines. The server refuses what goes over
// them, and never removes what is already there: somebody whose plan ends keeps their people
// and connections, and cannot add more.
type Limits struct {
	// Users counts the active ones.
	Users int `json:"users"`
	// Connections are the active sources that fetch statements by themselves.
	Connections int `json:"connections"`
	// Transactions is how many the account's own ledger keeps.
	Transactions int64 `json:"transactions"`
	// ActivityDays is how far back the activity log shows. Nothing is erased.
	ActivityDays int `json:"activity_days"`
	// CompanyLogin is sign-in through the company's own provider.
	CompanyLogin bool `json:"company_login"`
	// License is running Tract in production on one's own servers.
	License bool `json:"license"`
}

// Extras is what an account pays for on top of its plan, each month.
type Extras struct {
	Users       int `json:"users"`
	Connections int `json:"connections"`
}

// maxExtras bounds a form, not a sale: who needs more needs another plan.
const maxExtras = 100

func (e Extras) check(p Plan) error {
	if e.Users < 0 || e.Connections < 0 || e.Users > maxExtras || e.Connections > maxExtras {
		return fmt.Errorf("%w: extra users and connections go from 0 to %d", ErrInvalidRequest, maxExtras)
	}
	if e.Users > 0 && p.ExtraUserCents <= 0 || e.Connections > 0 && p.ExtraConnectionCents <= 0 {
		return fmt.Errorf("%w: the %s plan does not sell that extra", ErrInvalidRequest, p.Name)
	}
	return nil
}

// yearlyMonths is how many months a year costs.
const yearlyMonths = 10

// PriceCents is what one period of the plan costs with its extras.
func (p Plan) PriceCents(interval string, extras Extras) int64 {
	extra := int64(extras.Users)*p.ExtraUserCents + int64(extras.Connections)*p.ExtraConnectionCents
	if interval == IntervalYearly {
		return p.YearlyPriceCents + extra*yearlyMonths
	}
	return p.MonthlyPriceCents + extra
}

// with adds what was bought to what the plan includes.
func (l Limits) with(e Extras) Limits {
	if l.Users != Unlimited {
		l.Users += e.Users
	}
	if l.Connections != Unlimited {
		l.Connections += e.Connections
	}
	return l
}
