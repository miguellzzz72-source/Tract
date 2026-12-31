package billing

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func bankLine(day string, reais int64, text string) BankLine {
	at, err := time.Parse(time.DateOnly, day)
	if err != nil {
		panic(err)
	}
	return BankLine{Day: at, AmountCents: reais * 100, Text: text}
}

func (w *billingWorld) suggest(lines ...BankLine) (found []Suggestion, unsure []Receipt) {
	w.t.Helper()
	found, unsure, err := w.SuggestPayments(w.t.Context(), lines)
	if err != nil {
		w.t.Fatal(err)
	}
	return found, unsure
}

func (w *billingWorld) buyAs(owner, plan, name string) Charge {
	w.t.Helper()
	if _, err := w.CreateCheckout(w.t.Context(), owner, plan, IntervalMonthly, "", Extras{}, Payer{Name: name, Email: "f@loja.com"}); err != nil {
		w.t.Fatal(err)
	}
	return w.newest(owner, "2027-01-31")
}

func TestStatementSuggestions(t *testing.T) {
	eachBillingWorld(t, func(w *billingWorld) {
		a := w.buyAs("acct_a", PlanStarter, "Padaria São João Ltda")
		b := w.buyAs("acct_b", PlanStarter, "Marcos Vinícius Teles")
		c := w.buyAs("acct_paid", PlanPro, "Loja Digital Ltda")
		d := w.buyAs("acct_never", PlanPro, "Outra Empresa")

		found, unsure := w.suggest(
			bankLine("2027-01-31", -497, "PIX ENVIADO "+a.ID),
			bankLine("2027-01-31", 497, "Pix recebido MARCOS VINICIUS TELES"),
			bankLine("2027-02-01", 497, "PIX REC txid "+strings.ToLower(a.ID)+" fulano"),
			bankLine("2027-01-30", 1497, "Antes de a cobrança existir"),
			bankLine("2027-02-01", 1497, "Pix recebido"),
			bankLine("2027-02-01", 30, "Outro depósito"))
		got := map[string]Confidence{}
		for _, s := range found {
			got[s.Receipt.ID] = s.Confidence
		}
		if len(found) != 2 || got[a.ID] != Certain || got[b.ID] != Likely {
			t.Fatalf("got %v", got)
		}
		// One deposit for two charges of the same amount: nobody can tell.
		if len(unsure) != 2 || countOf(unsure, "acct_paid") != 1 || countOf(unsure, "acct_never") != 1 {
			t.Fatalf("unsure = %+v", unsure)
		}

		w.settle(c, ChargePaid)
		found, unsure = w.suggest(bankLine("2027-02-01", 1497, "Pix recebido"), bankLine("2027-02-01", 400, "x "+a.ID))
		if len(found) != 2 || found[0].Confidence != WrongAmount || found[1].Confidence != Possible || found[1].Receipt.ID != d.ID || len(unsure) != 0 {
			t.Fatalf("%+v %+v", found, unsure)
		}
		// Two deposits for one charge: the same doubt the other way round.
		if found, unsure = w.suggest(bankLine("2027-02-01", 1497, "Um"), bankLine("2027-02-02", 1497, "Dois")); len(found) != 0 || len(unsure) != 1 {
			t.Fatalf("%+v %+v", found, unsure)
		}
	})
}

func TestStatementLinePaysOnce(t *testing.T) {
	eachBillingWorld(t, func(w *billingWorld) {
		a := w.buyAs("acct_a", PlanStarter, "Ana Prado")
		twins := []BankLine{bankLine("2027-02-01", 497, "Pix recebido Ana Prado"), bankLine("2027-02-01", 497, "Pix recebido Ana Prado")}
		found, _ := w.suggest(twins[0])
		if len(found) != 1 {
			t.Fatalf("%+v", found)
		}
		line := found[0].Line.ID
		confirm := func(charge, line string) error {
			t.Helper()
			done, err := w.ConfirmPayments(t.Context(), []Confirmation{{ChargeID: charge, Line: line}}, "usr_x")
			if err != nil {
				t.Fatal(err)
			}
			return done[0].Error
		}
		if err := confirm(a.ID, line); err != nil {
			t.Fatal(err)
		}
		w.expect("acct_a", PlanStarter, EffectiveActive, "2027-02-28")
		if err := confirm(a.ID, line); !errors.Is(err, ErrNoCharge) {
			t.Fatalf("confirmed twice: %v", err)
		}

		// The same statement again, after somebody else owes the same amount.
		b := w.buyAs("acct_b", PlanStarter, "Ana Prado")
		if found, unsure := w.suggest(twins[0]); len(found)+len(unsure) != 0 {
			t.Fatalf("a used line came back: %+v %+v", found, unsure)
		}
		if err := confirm(b.ID, line); !errors.Is(err, ErrLineUsed) {
			t.Fatalf("one deposit paid two charges: %v", err)
		}
		w.expect("acct_b", PlanFree, EffectiveFree, "")
		// Two equal deposits of a day are two, and only the second is left.
		found, _ = w.suggest(twins...)
		if len(found) != 1 || found[0].Line.ID == line {
			t.Fatalf("%+v", found)
		}

		// Undoing frees the line. Giving the money back does not.
		w.settle(a, ChargeOpen)
		if found, unsure := w.suggest(twins[0]); len(found) != 0 || len(unsure) != 2 {
			t.Fatalf("%+v", found)
		}
		if err := confirm(b.ID, line); err != nil {
			t.Fatal(err)
		}
		w.settle(b, ChargeReturned)
		if err := confirm(a.ID, line); !errors.Is(err, ErrLineUsed) {
			t.Fatalf("err = %v", err)
		}
		for _, bad := range []string{"", "x", strings.Repeat("0", 63)} {
			if err := confirm(a.ID, bad); !errors.Is(err, ErrInvalidRequest) {
				t.Fatalf("%q: %v", bad, err)
			}
		}
		if _, err := w.ConfirmPayments(t.Context(), nil, "x"); !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestSameName(t *testing.T) {
	for _, c := range []struct {
		line, name string
		want       bool
	}{
		{"PIX RECEBIDO - JOAO DA SILVA", "João da Silva", true},
		{"TRANSF PIX MARIA SOUZA LI", "Maria Souza Lima", true},
		{"PIX MARIANA SOUZA", "Maria Souza", false},
		{"PIX MARIA APARECIDA", "Maria Souza", false},
		{"PIX LOJA DIGITAL LTDA", "Loja Digital Ltda", false},
		{"PIX RECEBIDO", "", false},
	} {
		if got := sameName(c.line, c.name); got != c.want {
			t.Errorf("%q and %q = %v", c.line, c.name, got)
		}
	}
}

func TestStatementDay(t *testing.T) {
	for at, want := range map[string]string{"2027-01-31T00:00:00Z": "2027-01-31", "2027-02-01T01:30:00Z": "2027-01-31", "2027-01-31T15:00:00Z": "2027-01-31"} {
		when, _ := time.Parse(time.RFC3339, at)
		if got := StatementDay(when).Format(time.DateOnly); got != want {
			t.Errorf("%s = %s, want %s", at, got, want)
		}
	}
}
