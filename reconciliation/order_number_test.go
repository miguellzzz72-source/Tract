package reconciliation

import (
	"strings"
	"testing"
)

// A small shop numbers its orders 1, 2, 3, and calls the column "Pedido".

func TestShortOrderNumberTiesTheStatementToTheSale(t *testing.T) {
	cases := []struct {
		text, order string
		ties        bool
	}{
		{"PIX PEDIDO 1001", "1001", true},
		{"PIX PEDIDO 1001", "PED-1001", true},
		{"Pix recebido - Pedido nº 57", "57", true},
		{"Pix recebido - Pedido #57", "PED-0057", true},
		{"PIX PEDIDO 57", "157", false},
		{"PIX PEDIDO 57", "570", false},
		{"PIX PEDIDO 100", "PED-1001", false},
		{"Pix de janeiro de 2026", "2026", false},
		{"Recebimento 1001", "1001", false},
	}
	for _, c := range cases {
		points, _, _ := referenceEvidence(featuresFor("", c.text), featuresFor(c.order, "Venda"))
		if (points > 0) != c.ties {
			t.Errorf("%q against %q scored %d, want a tie: %v", c.text, c.order, points, c.ties)
		}
		points, _, _ = referenceEvidence(featuresFor(c.order, "Venda"), featuresFor("", c.text))
		if (points > 0) != c.ties {
			t.Errorf("%q against %q scored %d, want a tie: %v", c.order, c.text, points, c.ties)
		}
	}
}

func TestSameOrderSameDaySameAmountNeedsNoReview(t *testing.T) {
	result := Match(
		[]*Record{record(t, "r1", "150.00", "", "PIX PEDIDO 1001", day0), record(t, "r2", "150.00", "", "PIX PEDIDO 1002", day0)},
		[]*Candidate{candidate(t, "c2", "150.00", "1002", "", day0), candidate(t, "c1", "150.00", "1001", "", day0)},
		MatchConfig{})
	if len(result.Pairs) != 2 {
		t.Fatalf("got %d pairs, want 2", len(result.Pairs))
	}
	for _, p := range result.Pairs {
		if p.Status != PairMatched || p.InternalIDs[0] != strings.Replace(p.ExternalID, "r", "c", 1) {
			t.Errorf("%s was tied to %v as %s, want its own order, matched", p.ExternalID, p.InternalIDs, p.Status)
		}
	}
}

func TestOrderColumnIsTheReference(t *testing.T) {
	for _, header := range []string{"Pedido", "Nº do pedido", "Número do Pedido", "Nº Pedido", "ID do pedido", "Order ID"} {
		index := mapCSVHeader([]string{"Data", header, "Valor"}, nil)
		if i, ok := index[FieldReference]; !ok || i != 1 {
			t.Errorf("%q was not read as the reference", header)
		}
	}
	if index := mapCSVHeader([]string{"Data", "Pedido", "Documento", "Valor"}, nil); index[FieldReference] != 2 {
		t.Error("the document column lost its place to the order")
	}
}
