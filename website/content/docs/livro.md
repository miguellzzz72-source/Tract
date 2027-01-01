---
title: Como o livro funciona
lead: Três ideias bastam: livro, saldo e transação.
---

**Transação** é dinheiro que sai de um saldo e entra em outro. Não existe transação de um lado só, e por isso a soma de tudo sempre dá zero.

**Saldo** é quanto há em algum lugar: o caixa, um cliente, uma conta no banco, uma receita.

**Livro** agrupa saldos. Toda conta já começa com o livro geral.

## Nomes que começam com @

No livro geral, um saldo pode ter nome, como `@caixa`. Ele é criado na primeira transação que o usa, e cada empresa tem os seus: o `@caixa` de uma não é o da outra.

Um jeito simples de começar:

| Saldo | O que guarda |
|---|---|
| `@clientes` | de onde vem o dinheiro das vendas |
| `@caixa` | o que está disponível |
| `@banco` | a conta que aparece no extrato |
| `@taxas` | o que os meios de pagamento cobram |
| `@fornecedores` | para onde vão os pagamentos |

Uma venda de R$ 150,00 com taxa de R$ 4,50 são duas transações: `@clientes` para `@banco` com 150,00, e `@banco` para `@taxas` com 4,50.

## Saldos sem nome

Para ter um saldo por cliente ou por loja, crie um livro e um saldo dentro dele. Nesse caso, o saldo é chamado pelo `balance_id`:

```bash cURL
curl -X POST {{api}}/ledgers \
  -H "X-Tract-Key: $TRACT_API_KEY" -H "Content-Type: application/json" \
  -d '{ "name": "Carteiras" }'

curl -X POST {{api}}/balances \
  -H "X-Tract-Key: $TRACT_API_KEY" -H "Content-Type: application/json" \
  -d '{ "ledger_id": "ldg_…", "currency": "BRL", "precision": 100 }'
```

Cada conta pode ter até 100 livros.

## O que um saldo mostra

| Campo | O que é |
|---|---|
| `balance` | o que entrou menos o que saiu |
| `credit_balance` | tudo o que já entrou |
| `debit_balance` | tudo o que já saiu |
| `inflight_balance` | o que está reservado e ainda não foi confirmado |

Para saber quanto havia num dia, peça o saldo daquele momento:

```bash cURL
curl "{{api}}/balances/$SALDO/at?timestamp=2026-12-31T23:59:59Z" \
  -H "X-Tract-Key: $TRACT_API_KEY"
```

## Centavos e precisão

`precise_amount` é um número inteiro na menor unidade da moeda, e `precision` diz quantas delas formam uma unidade. Em reais, `precision` é `100` e R$ 150,00 é `15000`. Assim nenhum centavo se perde em conta com vírgula.
