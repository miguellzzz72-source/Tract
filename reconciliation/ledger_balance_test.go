package reconciliation

import (
	"context"
	"errors"
	"math/big"
	"testing"
	"time"
)

type askedBalance struct{ to time.Time }

func (a *askedBalance) CandidatesForBalance(_ context.Context, _, currency string, _ int, _, to time.Time) ([]*Candidate, error) {
	a.to = to
	return []*Candidate{{ID: "t", Amount: big.NewInt(1), Currency: currency, OccurredAt: time.Date(2027, 1, 11, 1, 0, 0, 0, time.UTC)}}, nil
}

func TestLedgerPoolOfABalance(t *testing.T) {
	day := time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)
	days, timed := []*Record{{OccurredAt: day}}, []*Record{{OccurredAt: day.Add(13 * time.Hour)}}
	src := func(kind string) *Source {
		return &Source{Kind: kind, Currency: "BRL", Config: SourceConfig{BalanceID: "bln_1"}}
	}
	for name, c := range map[string]struct {
		src     *Source
		records []*Record
		want    int
	}{
		"a file has days, whatever its hours":      {src(KindFile), timed, 10},
		"a system that sends days":                 {src(KindPush), days, 10},
		"a provider that says when it was, in UTC": {src(KindStripe), timed, 11},
	} {
		asked := &askedBalance{}
		pool, err := (&Service{Balances: asked}).ledgerPool(t.Context(), c.src, nil, c.records, 100, day, day.Add(24*time.Hour))
		if err != nil || len(pool) != 1 || pool[0].OccurredAt.Day() != c.want || pool[0].LedgerID != DefaultLedgerID {
			t.Errorf("%s: %+v, %v", name, pool, err)
		}
		if late := asked.to.After(day.Add(24 * time.Hour)); late != (c.want == 10) {
			t.Errorf("%s: asked until %v", name, asked.to)
		}
	}
	// Without the ledger it must not fall back to something else.
	if _, err := (&Service{}).ledgerPool(t.Context(), src(KindFile), ERPCandidates{}, days, 100, day, day); !errors.Is(err, ErrInvalidSource) {
		t.Errorf("compared with what? %v", err)
	}
	if got := DayAtTheBank(day); !got.Equal(day) {
		t.Errorf("a day moved to %v", got)
	}
}
