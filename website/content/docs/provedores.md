---
title: Ligar um meio de pagamento
lead: Cole a chave uma vez, e o Tract busca os pagamentos todo dia.
---

Em vez de baixar arquivo, ligue a conta direto. O Tract testa a chave antes de guardar, e guarda cifrada.

| Meio de pagamento | Endereço |
|---|---|
| Mercado Pago | `POST /reconciliation/connect/mercadopago` |
| Pagar.me | `POST /reconciliation/connect/pagarme` |
| Asaas | `POST /reconciliation/connect/asaas` |
| AbacatePay | `POST /reconciliation/connect/abacatepay` |
| Stripe | `POST /reconciliation/connect/stripe` |

```bash cURL
curl -X POST {{api}}/reconciliation/connect/stripe \
  -H "X-Tract-Key: $TRACT_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{ "token": "a-chave-do-provedor", "name": "Loja Centro" }'
```

A resposta traz a fonte criada e o resultado da primeira busca. Para comparar com o seu livro, mande também `balance_id`, por exemplo `"@stripe"`.

Seu sistema não está na lista? [Ligue qualquer API](/docs/outra-api/) que responda em JSON.

Use uma chave só de leitura quando o provedor oferecer. O Tract lê pagamentos, taxas, estornos e repasses, e não movimenta dinheiro.

## Quando a chave não serve

Nada é criado, e a resposta diz de quem é o problema:

| Código | O que fazer |
|---|---|
| `RECON_PROVIDER_REJECTED` | o provedor recusou a chave: confira no painel dele |
| `RECON_PROVIDER_UNREACHABLE` | o provedor não respondeu: tente de novo mais tarde |

## Ver os pagamentos

Os pagamentos de todos os provedores aparecem num formato só, do mais novo para o mais antigo:

```bash cURL
curl "{{api}}/reconciliation/payments?from=2026-12-01&to=2026-12-31&limit=50" \
  -H "X-Tract-Key: $TRACT_API_KEY"
```

Dá para filtrar por `source_id`, `status`, `method` e `search`.
