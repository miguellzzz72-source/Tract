package assistant

import (
	"context"
	"errors"
	"strings"

	"github.com/miguellzzz72-source/tract/internal/mcpkit"
)

type paymentsIn struct {
	Search string `json:"busca,omitempty" jsonschema:"parte do identificador, da referência ou da descrição"`
	Status string `json:"situacao,omitempty" jsonschema:"paid (recebido), partially_refunded, refunded (devolvido), disputed (contestado), pending (a vencer), overdue (vencido), receivable (a receber), failed ou charges_only"`
	Method string `json:"metodo,omitempty" jsonschema:"pix, card ou boleto, como o meio de pagamento informou"`
	Source string `json:"fonte,omitempty" jsonschema:"nome ou identificador de uma fonte"`
	From   string `json:"de,omitempty" jsonschema:"primeiro dia, como 2027-01-01"`
	To     string `json:"ate,omitempty" jsonschema:"último dia, incluído, como 2027-01-31"`
	Limit  int    `json:"limite,omitempty" jsonschema:"quantos trazer, de 1 a 100; 20 quando não disser"`
	Page   int    `json:"pagina,omitempty" jsonschema:"a página, começando em 1"`
}

type feesIn struct {
	RunID string `json:"conciliacao_id" jsonschema:"a conferência, como veio no resumo"`
}

type pageIn struct {
	Limit int `json:"limite,omitempty" jsonschema:"quantos trazer, de 1 a 100"`
	Page  int `json:"pagina,omitempty" jsonschema:"a página, começando em 1"`
}

func (t tools) addMoney() {
	add(t, "buscar_pagamentos", "Pagamentos",
		"Os pagamentos que vieram dos meios de pagamento, com valor bruto, taxa, devoluções e líquido, e se cada um aparece no controle da empresa. Os totais são de tudo o que o filtro pega, e não só da página.",
		func(ctx context.Context, api reader, in paymentsIn) (any, error) {
			query, err := pageOf(in.Limit, in.Page, 20)
			if err != nil {
				return nil, err
			}
			id, err := api.sourceID(ctx, in.Source)
			if err != nil {
				return nil, err
			}
			filter := values("source_id", id, "status", strings.TrimSpace(in.Status), "method", strings.TrimSpace(in.Method),
				"search", strings.TrimSpace(in.Search), "from", strings.TrimSpace(in.From), "to", strings.TrimSpace(in.To))
			totals, err := api.raw(ctx, "/reconciliation/payments/summary", filter)
			if err != nil {
				return nil, err
			}
			for name, value := range filter {
				query[name] = value
			}
			list, err := api.raw(ctx, "/reconciliation/payments", query)
			if err != nil {
				return nil, err
			}
			return map[string]any{"totais_por_moeda": totals, "pagamentos": list}, nil
		})

	add(t, "conferir_taxas", "Taxas cobradas",
		"Compara a taxa que o meio de pagamento cobrou em cada linha de uma conferência com a taxa do contrato que a empresa cadastrou.",
		func(ctx context.Context, api reader, in feesIn) (any, error) {
			id, err := mcpkit.Segment("conciliacao_id", in.RunID)
			if err != nil {
				return nil, err
			}
			return api.raw(ctx, "/reconciliation/runs/"+id+"/fees", nil)
		})

	add(t, "saldos_do_livro", "Saldos do livro próprio",
		"Os saldos do livro que a empresa mantém no Tract. Só donos da conta veem. Os valores estão na menor unidade da moeda, como centavos.",
		func(ctx context.Context, api reader, in pageIn) (any, error) {
			return api.ledger(ctx, "/balances", in)
		})

	add(t, "lancamentos_do_livro", "Lançamentos do livro próprio",
		"Os lançamentos do livro que a empresa mantém no Tract, do mais novo para o mais antigo. Só donos da conta veem.",
		func(ctx context.Context, api reader, in pageIn) (any, error) {
			return api.ledger(ctx, "/transactions", in)
		})
}

func (r reader) ledger(ctx context.Context, path string, in pageIn) (any, error) {
	query, err := pageOf(in.Limit, in.Page, 20)
	if err != nil {
		return nil, err
	}
	list, err := r.raw(ctx, path, query)
	if errors.Is(err, errNotAllowed) {
		return nil, errors.New("só donos da conta veem o livro próprio")
	}
	return list, err
}
