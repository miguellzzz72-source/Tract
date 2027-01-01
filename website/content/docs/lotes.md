---
title: Enviar em lote
lead: Até 1.000 transações num pedido só.
---

```bash cURL
curl -X POST {{api}}/transactions/bulk \
  -H "X-Tract-Key: $TRACT_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "atomic": true,
    "transactions": [
      { "precise_amount": 10000, "precision": 100, "currency": "BRL",
        "source": "@clientes", "destination": "@caixa",
        "reference": "pedido-2001", "description": "Venda 2001", "allow_overdraft": true },
      { "precise_amount": 20000, "precision": 100, "currency": "BRL",
        "source": "@clientes", "destination": "@caixa",
        "reference": "pedido-2002", "description": "Venda 2002", "allow_overdraft": true }
    ]
  }'
```

```json resposta 201
{
  "batch_id": "bulk_44f0bfcb-9eb4-43f5-b480-d00bb3db28de",
  "status": "applied",
  "transaction_count": 2
}
```

Cada transação precisa de uma `reference` que a conta nunca usou. É isso que deixa seguro mandar o lote de novo quando a resposta se perde.

## Opções

| Opção | O que faz |
|---|---|
| `atomic` | ou entram todas, ou nenhuma: se uma falhar, as anteriores são desfeitas |
| `run_async` | responde na hora com o `batch_id` e trabalha em segundo plano, um lote por vez em cada conta |
| `inflight` | só reserva o dinheiro |
| `dry_run` | diz o que aconteceria, e não grava nada |

Com `run_async`, o [aviso](/docs/avisos/) `transaction_batch.completed` ou `transaction_batch.failed` conta como terminou.

## Confirmar ou cancelar várias reservas

`POST /transactions/inflight/bulk/commit` e `POST /transactions/inflight/bulk/void` resolvem até 100 reservas por pedido.
