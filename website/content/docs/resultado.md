---
title: Ler o que não bateu
lead: Cada diferença vira um caso, com o motivo escrito em português.
---

Uma conferência separa as linhas em quatro grupos: `matched` tem par certo, `review` tem um par provável que pede confirmação, `ambiguous` tem mais de um par possível e `unmatched` ficou sem par.

## Os casos

Um caso junta tudo o que o mesmo erro deixou no extrato e nas vendas. É o que a tela mostra, e é o melhor jeito de ler pela API:

```bash cURL
curl {{api}}/reconciliation/runs/$CONFERENCIA/cases \
  -H "X-Tract-Key: $TRACT_API_KEY"
```

```json resposta 200
[
  {
    "case_id": "caso_0001",
    "kind": "not_in_statement",
    "status": "open",
    "severity": "high",
    "title": "Registrado, mas não entrou",
    "explanation": "O livro registra R$ 180,10 em 04/12/2026 com a referência 2044, e o extrato não tem essa movimentação.",
    "suggestion": "Confirme se o extrato é da conta e do período certos. Se for, o dinheiro não se moveu.",
    "unrecorded": "0.00",
    "unconfirmed": "180.10",
    "currency": "BRL",
    "exception_ids": ["exc_b5498662a0deb167c23c62537d6477ea"]
  }
]
```

`unrecorded` é o dinheiro que o banco moveu e as vendas não explicam. `unconfirmed` é o que as vendas dizem e o banco não mostra.

| `kind` | O que aconteceu |
|---|---|
| `not_in_statement` | está nas vendas e não caiu |
| `not_in_ledger` | entrou ou saiu do banco e ninguém registrou |
| `amount_differs` | caiu com outro valor, quase sempre por causa de uma taxa |
| `dates_apart` | o valor é igual, mas os dias estão longe |
| `ambiguous` | mais de um registro serve para a mesma linha |
| `repeated_in_statement` | a mesma linha aparece duas vezes no extrato |
| `repeated_in_ledger` | a mesma venda foi registrada duas vezes |

## Por que não bateu

Quando as linhas bastam para explicar a diferença, o caso traz `causes`, com a mais certa primeiro. A conta usa só o extrato e as vendas, então os mesmos arquivos dão sempre a mesma resposta.

```json dentro de um caso
"causes": [
  {
    "kind": "paid_together",
    "certainty": "proved",
    "title": "Várias vendas num depósito só",
    "explanation": "Este depósito paga 3 vendas de uma vez. Somadas, elas dão R$ 731,58.",
    "suggestion": "Ligue as vendas a este depósito. Nada está faltando.",
    "ledger": [{ "reference": "PED-201", "amount": "210.33" }],
    "ledger_count": 3,
    "exception_ids": ["exc_62b1", "exc_90fe", "exc_c417"]
  }
]
```

`proved` quer dizer que o próprio extrato diz, ou que a conta fecharia por sorte menos de uma vez em 500. `likely` é o que vale a pena conferir. Sem causa, a lista vem vazia: o Tract não chuta.

`statement` e `ledger` são as linhas que provam. `exception_ids` são os achados dos outros casos que a mesma causa explica: junte com os do caso e decida tudo num pedido só.

| `kind` | A causa |
|---|---|
| `paid_together` | um depósito pagou várias vendas |
| `fee` | o banco cobrou uma tarifa |
| `fee_withheld` | a taxa foi descontada da venda |
| `refund` | o dinheiro foi devolvido a quem pagou |
| `returned` | entrou e voltou, sem nenhum registro |
| `typing_error` | dois algarismos trocados, um a menos ou a vírgula no lugar errado |
| `opposite_direction` | uma entrada foi lançada como saída, ou o contrário |
| `installment` | o pagamento é uma parcela da venda |
| `still_to_come` | o extrato terminou antes do prazo em que as vendas costumam cair |

## Registrar a decisão

Uma decisão vale para todos os achados do caso. O texto é obrigatório, porque é o que alguém vai ler meses depois:

```bash cURL
curl -X POST {{api}}/reconciliation/runs/$CONFERENCIA/exceptions/resolve \
  -H "X-Tract-Key: $TRACT_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "status": "resolved",
    "resolution": "Era o pedido 2044, pago com a entrega junto.",
    "exception_ids": ["exc_b5498662a0deb167c23c62537d6477ea"]
  }'
```

Use `resolved` para o que foi corrigido e `ignored` para o que não era problema. O nome da chave fica guardado como quem decidiu. O que já estava decidido não muda: compare `changed` com `requested` na resposta.

## Fechar o período

O fechamento guarda os totais dos dois lados e quem assinou. Ele não pode ser editado depois.

Antes, decida todos os achados graves. Se sobrar algum, a resposta é `409` com `RECON_CLOSE_BLOCKED`, e a mensagem diz quais são.

```bash cURL
curl -X POST {{api}}/reconciliation/runs/$CONFERENCIA/close \
  -H "X-Tract-Key: $TRACT_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{ "note": "Três diferenças explicadas." }'
```

```json resposta 201
{
  "close_id": "cls_a37ec71094fe5f8fa755aab98a2fbe2b",
  "period_start": "2026-12-02",
  "period_end": "2026-12-05",
  "statement_total": "365.00",
  "ledger_total": "184.90",
  "difference": "180.10",
  "balanced": false,
  "exceptions_open": 0,
  "status": "closed"
}
```

Se ainda sobrar diferença, `note` é obrigatória.
