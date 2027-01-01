---
title: Erros e novas tentativas
lead: Decida pelo código, que não muda, e não pela mensagem.
---

Todo erro tem a mesma forma:

```json resposta 400
{
  "error": "failed to apply transaction to balances: insufficient funds in source balance",
  "error_detail": {
    "code": "TXN_INSUFFICIENT_FUNDS",
    "message": "failed to apply transaction to balances: insufficient funds in source balance"
  }
}
```

As mensagens são em inglês e podem mudar. O `code` fica igual entre versões.

:::abas
```ts TypeScript
import { TractError } from 'tract-ledger'

try {
  await tract.transactions.create(venda)
} catch (e) {
  if (e instanceof TractError && e.code === 'TXN_INSUFFICIENT_FUNDS') avisarCliente()
  else throw e
}
```
```go Go
_, err := client.Transactions.Create(ctx, venda)
if tract.IsCode(err, "TXN_INSUFFICIENT_FUNDS") {
	avisarCliente()
}
```
:::

Em Python a exceção é `TractError`. Em Java, C# e PHP é `TractException`, com o código em `code()`, `Code` e `errorCode`.

## Os mais comuns

| Código | HTTP | O que fazer |
|---|---|---|
| `AUTH_MISSING_API_KEY` | 401 | mande a chave em `X-Tract-Key` |
| `AUTH_INVALID_API_KEY` | 401 | a chave está errada ou foi revogada |
| `AUTH_EXPIRED_API_KEY` | 401 | a validade passou: crie outra |
| `AUTH_INSUFFICIENT_PERMISSIONS` | 403 | a chave não tem essa permissão |
| `GEN_VALIDATION_ERROR` | 400 | falta um campo ou ele está errado |
| `GEN_RATE_LIMITED` | 429 | espere e tente de novo |
| `TXN_DUPLICATE_REFERENCE` | 409 | essa referência já foi usada |
| `TXN_INSUFFICIENT_FUNDS` | 400 | a origem não tem saldo |
| `RECON_NOT_FOUND` | 404 | a conferência não existe nesta conta |
| `RECON_ALREADY_CLOSED` | 409 | o período já foi assinado |
| `RECON_CLOSE_BLOCKED` | 409 | ainda há achados graves para decidir |
| `RECON_CLOSE_NEEDS_NOTE` | 422 | sobrou diferença: escreva a nota |
| `BILL_QUOTA_EXCEEDED` | 402 | as linhas do plano acabaram |
| `BILL_PLAN_LIMIT` | 402 | o plano não inclui mais um desses |

A lista inteira está [no código](https://github.com/miguellzzz72-source/Tract/blob/main/internal/apierror/codes.go).

## O que pode ser repetido

- **Consultas:** sempre.
- **Transações com referência:** sempre. A segunda volta como `TXN_DUPLICATE_REFERENCE`, e o dinheiro não anda de novo.
- **Envio de extrato:** sempre. As linhas repetidas são puladas.
- **Estorno sem resposta:** consulte antes. Um segundo pedido pode ser outro estorno.

Espere um pouco mais a cada tentativa: 1 segundo, 2, 4, 8. As [bibliotecas](/docs/bibliotecas/) já fazem isso.
