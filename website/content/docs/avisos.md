---
title: Receber avisos
lead: O Tract chama um endereço seu quando algo acontece na conta.
---

Para programadores, são webhooks. Um dono da conta cadastra o endereço em **Avisos ao sistema**, no aplicativo. Ele precisa ser público e começar com `https://`. Cada conta pode ter até 5.

:::passos
### Cadastre o endereço e guarde o segredo

O segredo começa com `whsec_` e aparece uma vez só.

### Confira a assinatura

Sem isso, qualquer pessoa que descobrir o endereço pode fingir que é o Tract. Use o corpo como chegou, antes de qualquer leitura de JSON:

:::abas
```ts TypeScript
import { verifyEvent } from 'tract-ledger'

app.post('/tract', express.raw({ type: 'application/json' }), async (req, res) => {
  const corpo = req.body.toString()
  const ok = await verifyEvent({
    payload: corpo,
    id: req.headers['webhook-id'],
    timestamp: req.headers['webhook-timestamp'],
    signature: req.headers['webhook-signature'],
    secret: process.env.TRACT_WEBHOOK_SECRET,
  })
  if (!ok) return res.sendStatus(401)
  res.sendStatus(204)
  fila.add(JSON.parse(corpo)) // o trabalho fica para depois da resposta
})
```
```js Sem biblioteca
// O formato é o Standard Webhooks, que já tem biblioteca em várias linguagens.
import { Webhook } from 'standardwebhooks'

const evento = new Webhook(process.env.TRACT_WEBHOOK_SECRET).verify(req.body, req.headers)
```
:::

Nas outras linguagens o nome é `verify_event` em Python, `VerifyEvent` em Go, e `verifyEvent` na classe `Webhooks` em Java, C# e PHP.

### Responda rápido

Qualquer `2xx` em até 10 segundos vale como recebido. Redirecionamento conta como falha.

### Mande um teste

O botão de teste, na mesma tela, envia um `webhook.test` e mostra a resposta do seu sistema.
:::

## O que chega

```json aviso
{
  "id": "evt_5CEOIYQW37OQYFR5RHK4GGWQAA",
  "type": "reconciliation.completed",
  "timestamp": "2027-01-04T12:00:00.000Z",
  "data": {
    "run_id": "run_29d7d11b",
    "source_name": "Banco",
    "period_start": "2026-12-01",
    "period_end": "2026-12-31",
    "lines": 412,
    "matched": 409,
    "open_cases": 2,
    "offsetting": false
  }
}
```

`offsetting` é `true` quando o saldo bate e o dinheiro não: há erros que se escondem na soma.

| Evento | Quando |
|---|---|
| `reconciliation.completed` | uma conferência terminou |
| `reconciliation.closed` | alguém assinou um período |
| `source.failed` | não deu para buscar um extrato |
| `transaction.applied` | uma transação entrou no livro |
| `transaction.inflight` | um dinheiro foi reservado |
| `transaction.void` | uma reserva foi cancelada |
| `transaction.rejected` | uma transação foi recusada |
| `transaction_batch.completed` | um lote em segundo plano terminou |
| `transaction_batch.failed` | um lote em segundo plano falhou |

Eventos novos podem aparecer. Ignore os que você não conhece.

## Com o que contar

- **Um aviso pode chegar duas vezes.** O `webhook-id` é o mesmo, então guarde os que você já viu.
- **A ordem pode trocar.** `timestamp` diz quando aconteceu, e a API diz como está agora.
- **O que falha é enviado de novo** depois de 10 segundos, 5 minutos, 30 minutos, 2, 5, 8 e 12 horas. Depois de cinco dias sem nenhum sucesso, o endereço é desligado e a tela avisa.
- **Tudo fica guardado por 30 dias**, com a resposta que recebeu, e pode ser reenviado pela tela.

Para dinheiro, confirme pela API antes de agir. Se o servidor parar no instante exato entre gravar e avisar, o aviso pode não sair.
