---
title: Registrar transações
lead: Registrar, reservar, dividir, simular e estornar.
---

```json corpo de POST /transactions
{
  "precise_amount": 15000,
  "precision": 100,
  "currency": "BRL",
  "source": "@clientes",
  "destination": "@caixa",
  "reference": "pedido-1001",
  "description": "Venda 1001",
  "allow_overdraft": true
}
```

## A referência vale uma vez

`reference` é o número que a sua empresa já usa: o pedido, a fatura, o pagamento. Repetir uma referência não move o dinheiro de novo:

```json resposta 409
{
  "error": "reference pedido-1001 has already been used",
  "error_detail": { "code": "TXN_DUPLICATE_REFERENCE" }
}
```

Se a internet cair no meio, envie a mesma transação outra vez. Ou ela entra agora, ou você descobre que já tinha entrado.

## Saldo negativo

Um saldo não fica negativo sem permissão. Sem dinheiro bastante, a resposta é `TXN_INSUFFICIENT_FUNDS`. Use `allow_overdraft` quando a origem representa o mundo de fora, como `@clientes`.

## Na hora ou pela fila

Por padrão a transação volta como `QUEUED` e é aplicada logo depois. Com `"skip_queue": true`, a resposta só chega quando ela já foi aplicada ou recusada. É o melhor quando você precisa saber na hora se havia saldo.

| `status` | Significa |
|---|---|
| `QUEUED` | está na fila |
| `APPLIED` | entrou no livro |
| `INFLIGHT` | o dinheiro está reservado |
| `SCHEDULED` | está marcada para uma data |
| `VOID` | a reserva foi cancelada |
| `REJECTED` | foi recusada |

## Reservar e confirmar depois

Com `inflight`, o dinheiro fica separado até você decidir. Serve para um pedido que ainda não saiu ou um pagamento que ainda não foi confirmado.

:::passos
### Reserve

```bash cURL
curl -X POST {{api}}/transactions \
  -H "X-Tract-Key: $TRACT_API_KEY" -H "Content-Type: application/json" \
  -d '{
    "precise_amount": 5000, "precision": 100, "currency": "BRL",
    "source": "@caixa", "destination": "@fornecedores",
    "reference": "compra-88", "description": "Reserva da compra 88",
    "inflight": true, "skip_queue": true
  }'
```

### Confirme, inteira ou em parte

```bash cURL
curl -X PUT {{api}}/transactions/inflight/$TRANSACAO \
  -H "X-Tract-Key: $TRACT_API_KEY" -H "Content-Type: application/json" \
  -d '{ "status": "commit", "precise_amount": 3000 }'
```

Sem `precise_amount`, confirma tudo.

### Ou cancele

```bash cURL
curl -X PUT {{api}}/transactions/inflight/$TRANSACAO \
  -H "X-Tract-Key: $TRACT_API_KEY" -H "Content-Type: application/json" \
  -d '{ "status": "void" }'
```
:::

`inflight_expiry_date` cancela sozinha uma reserva esquecida, e `inflight_commit_date` confirma numa data.

## Dividir entre vários

Troque `destination` por `destinations`. Cada parte é uma porcentagem, um valor fixo ou `left`, que é o que sobrar:

```json corpo
{
  "precise_amount": 15000, "precision": 100, "currency": "BRL",
  "source": "@clientes",
  "destinations": [
    { "identifier": "@taxas", "distribution": "3%" },
    { "identifier": "@caixa", "distribution": "left" }
  ],
  "reference": "pedido-1002", "description": "Venda 1002",
  "allow_overdraft": true
}
```

## Simular

Com `"dry_run": true` nada é gravado. A resposta diz se passaria e como cada saldo ficaria:

```json resposta 200
{
  "dry_run": true,
  "would_apply": true,
  "status": "APPLIED",
  "balances": [
    { "role": "source", "current_balance": "15000", "resulting_balance": "14900" }
  ]
}
```

## Estornar

O estorno é uma transação nova, no sentido contrário. A original continua no livro.

```bash cURL
curl -X POST {{api}}/refund-transaction/$TRANSACAO \
  -H "X-Tract-Key: $TRACT_API_KEY" -H "Content-Type: application/json" -d '{}'
```

## Buscar

Os filtros têm a forma `campo_operador=valor`:

```bash cURL
curl "{{api}}/transactions?status_eq=APPLIED&created_at_gte=2027-01-01&limit=50" \
  -H "X-Tract-Key: $TRACT_API_KEY"
```

Os operadores são `eq`, `ne`, `gt`, `gte`, `lt`, `lte`, `in`, `between`, `like`, `ilike`, `isnull` e `isnotnull`.
