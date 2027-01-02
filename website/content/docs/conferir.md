---
title: Conferir um extrato
lead: Envie os dois lados e receba só o que ficou sem par.
---

Uma conferência tem dois lados: o extrato, que é o que o banco diz, e as suas vendas, que é o que a sua empresa diz. O Tract procura o par de cada linha pelo valor, pela referência, pela data e pela descrição.

Um Pix no extrato quase nunca traz o número do pedido. Mesmo assim o par é aceito sozinho quando não há dúvida: o mesmo valor, com a mesma quantidade de linhas dos dois lados, no mesmo dia ou até três dias depois. Se a quantidade não é igual, o par espera por você. Para exigir sempre o número do pedido, mande `require_reference` ao conferir.

## De uma vez só

As bibliotecas juntam os passos numa chamada. A chave precisa da permissão **Enviar dados e conciliar**.

:::abas
```ts TypeScript
import { readFile } from 'node:fs/promises'

const { balanced, findings } = await tract.check({
  account: 'Itaú conta movimento',
  statement: { name: 'extrato.ofx', data: await readFile('extrato.ofx') },
  sales: { name: 'vendas.csv', data: await readFile('vendas.csv') },
  amountFormat: 'br', // 1.234,56
})
```
```python Python
result = tract.check("extrato.ofx", "vendas.csv", "Itaú conta movimento", amount_format="br")
```
```java Java
tract.check(Upload.of(Path.of("extrato.ofx")), Upload.of(Path.of("vendas.csv")),
    "Itaú conta movimento", "br");
```
```csharp C#
await tract.CheckAsync(Upload.From("extrato.ofx"), Upload.From("vendas.csv"),
    "Itaú conta movimento", "br");
```
```php PHP
$tract->check(Upload::from('extrato.ofx'), Upload::from('vendas.csv'), 'Itaú conta movimento', 'br');
```
:::

## Passo a passo

:::passos
### Crie a fonte

Uma fonte é uma conta do banco ou de um meio de pagamento. Você cria uma vez e usa todo mês.

```bash cURL
curl -X POST {{api}}/reconciliation/sources \
  -H "X-Tract-Key: $TRACT_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Itaú conta movimento",
    "kind": "file",
    "currency": "BRL",
    "precision": 100,
    "config": { "amount_format": "br" }
  }'
```

Guarde o `source_id` da resposta. `amount_format` diz como o arquivo escreve os valores: `br` para `1.234,56`, `us` para `1,234.56` e `plain` para `1234.56`.

### Envie o extrato

Vale CSV, OFX, Excel, JSON ou PDF. Um PDF só entra quando os lançamentos dele fecham com os saldos impressos.

```bash cURL
curl -X POST {{api}}/reconciliation/sources/$FONTE/upload \
  -H "X-Tract-Key: $TRACT_API_KEY" \
  -F file=@extrato.csv
```

```json resposta 201
{
  "ingest_id": "ing_8a4c48486e19b74e5595f95581748d5b",
  "status": "completed",
  "record_count": 3,
  "skipped_count": 0,
  "rejected_count": 0
}
```

Mandar o mesmo arquivo de novo não duplica nada: as linhas repetidas contam em `skipped_count`.

### Envie as vendas

```bash cURL
curl -X POST {{api}}/reconciliation/ledger/import \
  -H "X-Tract-Key: $TRACT_API_KEY" \
  -F file=@vendas.csv \
  -F currency=BRL -F precision=100 -F amount_format=br
```

O modelo mais simples tem quatro colunas. Saídas, tarifas e estornos vão com sinal de menos:

```text vendas.csv
data;valor;referencia;descricao
02/12/2026;184,90;2041;Venda 2041
04/12/2026;180,10;2044;Venda 2044
```

### Confira

```bash cURL
curl -X POST {{api}}/reconciliation/sources/$FONTE/match \
  -H "X-Tract-Key: $TRACT_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{}'
```

```json resposta 201
{
  "run_id": "run_12f10aa1e75a3395810c39e5a535e99f",
  "status": "completed",
  "record_count": 3,
  "matched": 1,
  "review": 0,
  "ambiguous": 0,
  "unmatched": 2
}
```

Com o `run_id` você [lê o que não bateu](/docs/resultado/).
:::

## Se você já registra as vendas no Tract

Não precisa de planilha. Crie a fonte com `config.balance_id`, que é o saldo do seu livro que representa aquela conta do banco, e envie só o extrato:

```json corpo
{
  "name": "Itaú conta movimento",
  "kind": "file",
  "currency": "BRL",
  "precision": 100,
  "config": { "balance_id": "@banco" }
}
```

## Mandar as linhas sem arquivo

Numa fonte com `"kind": "push"`, o seu sistema envia uma lista. Os valores vão com ponto. O `external_id` é o número da linha no seu sistema ou no banco, e impede que ela entre duas vezes:

```bash cURL
curl -X POST {{api}}/reconciliation/sources/$FONTE/records \
  -H "X-Tract-Key: $TRACT_API_KEY" \
  -H "Content-Type: application/json" \
  -d '[
    { "external_id": "pix-991", "date": "2026-12-06", "amount": "184.90",
      "reference": "2041", "description": "Pix pedido 2041" }
  ]'
```
