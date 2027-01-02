---
title: Ligar qualquer API
lead: Dê o endereço e a chave. O Tract descobre os campos, mostra o que viria e só guarda quando você concordar.
---

Serve para o sistema que não está na lista de [meios de pagamento](/docs/provedores/): o seu próprio, um banco digital, um marketplace. Ele precisa responder a um `GET` com JSON.

No aplicativo, abra **Fontes**, **Nova fonte**, **Outro sistema**. Para experimentar sem chave nenhuma, use este endereço, com dados inventados:

```text Endereço de teste
https://tractledger.pages.dev/exemplo/pagamentos.json
```

## Experimentar

Nada é guardado neste passo. Com `detect`, o Tract sugere o que você não disse:

```bash cURL
curl -X POST {{api}}/reconciliation/sources/preview \
  -H "X-Tract-Key: $TRACT_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "detect": true,
    "config": {
      "url": "https://tractledger.pages.dev/exemplo/pagamentos.json"
    }
  }'
```

```json resposta 200
{
  "config": {
    "url": "https://tractledger.pages.dev/exemplo/pagamentos.json",
    "records_path": "data",
    "field_map": {
      "amount": "amount", "date": "paid_at", "external_id": "id",
      "reference": "order", "description": "description", "direction": "type"
    },
    "amount_format": "minor",
    "outgoing": ["fee", "refund"],
    "allowed_hosts": ["tractledger.pages.dev"]
  },
  "count": 27,
  "records": [
    { "external_id": "mov_0001", "reference": "PED-100", "amount": "241.22", "occurred_at": "2026-12-01T09:15:00-03:00" }
  ],
  "ask_cents": true,
  "second_page": null,
  "may_have_more": false
}
```

Confira duas coisas, que nenhum programa consegue saber sozinho:

- **`ask_cents`**: nenhum valor tem vírgula. `24122` é R$ 241,22 com `amount_format` em `minor`, e R$ 24.122,00 com `plain`.
- **`outgoing`**: quais tipos de movimento são dinheiro que sai. Os outros entram.

## Guardar e buscar

Mande a mesma `config` de volta, agora com nome:

```bash cURL
curl -X POST {{api}}/reconciliation/sources \
  -H "X-Tract-Key: $TRACT_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Meu sistema", "kind": "http", "currency": "BRL", "precision": 100,
    "config": {
      "url": "https://tractledger.pages.dev/exemplo/pagamentos.json",
      "allowed_hosts": ["tractledger.pages.dev"],
      "records_path": "data",
      "field_map": { "date": "paid_at", "external_id": "id", "reference": "order", "direction": "type" },
      "amount_format": "minor",
      "outgoing": ["fee", "refund"]
    }
  }'

curl -X POST {{api}}/reconciliation/sources/$FONTE/pull \
  -H "X-Tract-Key: $TRACT_API_KEY"
```

Depois disso a busca roda todo dia. A chave vai em `headers`, por exemplo `{ "Authorization": "Bearer ..." }`. Ela é guardada cifrada e volta escondida nas leituras. Não ponha a chave no endereço: ele aparece.

## Páginas

Um extrato pela metade parece um extrato inteiro. Por isso o Tract lê até a última página, e a busca falha por completo se uma delas falhar, se repetir ou se a lista não acabar.

| `pages.by` | Como a API pede | Exemplo |
|---|---|---|
| `page` | número da página | `{ "by": "page", "param": "page" }` |
| `offset` | quantas linhas pular | `{ "by": "offset", "param": "offset" }` |
| `cursor` | um código que vem na resposta | `{ "by": "cursor", "param": "cursor", "next": "meta.next" }` |
| `last_id` | o identificador da última linha | `{ "by": "last_id", "param": "starting_after", "next": "id" }` |
| `link` | um endereço que vem na resposta | `{ "by": "link", "next": "links.next" }` |

Sem `next`, `link` lê o cabeçalho `Link`. Quando a primeira página é a zero, mande `"start": 0`.

Na experiência, `second_page` diz quantas linhas a segunda página trouxe. `total` aparece quando a própria API diz ter mais linhas do que vieram.

## Período

Com `period`, cada busca pede só os últimos dias, em `window_days`, de 1 a 90:

```json dentro de config
"period": { "from": "start_date", "to": "end_date", "format": "date" },
"window_days": 7
```

`format` pode ser `date` (2027-01-31), `br` (31/01/2027), `datetime`, `unix` ou `unix_ms`. Se o endereço já tiver duas datas, `detect` reconhece os dois parâmetros.

## Quando não dá

APIs que pedem login por OAuth, ou que só respondem a `POST`, ainda não servem. Nesse caso, [envie as linhas](/docs/conferir/) do seu lado.
