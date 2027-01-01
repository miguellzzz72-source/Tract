---
title: Primeiros passos
lead: Crie a chave, registre uma venda e veja o saldo mudar.
---

O Tract guarda os lançamentos da sua empresa num livro de partidas dobradas e compara esse livro com o extrato do banco. Tudo o que você faz pela tela de conferência e pelo livro também dá para fazer pela API.

## Do zero ao primeiro saldo

:::passos
### Crie a conta e a chave

[Crie uma conta grátis](signup:), abra **Chaves de API** e crie uma chave com a permissão **Registrar no livro próprio**. Ela aparece uma vez só. Guarde numa variável do seu sistema:

```bash Terminal
export TRACT_API_KEY="cole-a-chave-aqui"
```

### Instale a biblioteca

Pule este passo se for usar só `curl`.

:::abas
```bash TypeScript
npm install https://github.com/miguellzzz72-source/Tract/releases/download/sdk-v{{sdk}}/tract-ledger-{{sdk}}.tgz
```
```bash Python
pip install "tract-ledger @ git+https://github.com/miguellzzz72-source/Tract@sdk-v{{sdk}}#subdirectory=sdk/python"
```
```bash Go
go get github.com/miguellzzz72-source/tract/sdk/go@v{{sdk}}
```
:::

Java, .NET e PHP estão em [Bibliotecas](/docs/bibliotecas/).

### Registre uma venda

O dinheiro sempre sai de um lugar e entra em outro. Aqui, R$ 150,00 saem de `@clientes` e entram em `@caixa`. Os dois saldos são criados na primeira vez que aparecem.

:::abas
```bash cURL
curl -X POST {{api}}/transactions \
  -H "X-Tract-Key: $TRACT_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "precise_amount": 15000,
    "precision": 100,
    "currency": "BRL",
    "source": "@clientes",
    "destination": "@caixa",
    "reference": "pedido-1001",
    "description": "Venda 1001",
    "allow_overdraft": true
  }'
```
```ts TypeScript
import { Tract, money } from 'tract-ledger'

const tract = new Tract() // lê TRACT_API_KEY

await tract.transactions.create({
  ...money('150.00', 'BRL'),
  source: '@clientes',
  destination: '@caixa',
  reference: 'pedido-1001',
  description: 'Venda 1001',
  allow_overdraft: true, // o dinheiro vem de fora
})
```
```python Python
from tract import Tract, money

tract = Tract()  # lê TRACT_API_KEY

tract.transactions.create({
    **money("150.00", "BRL"),
    "source": "@clientes",
    "destination": "@caixa",
    "reference": "pedido-1001",
    "description": "Venda 1001",
    "allow_overdraft": True,  # o dinheiro vem de fora
})
```
```go Go
client, err := tract.New(tract.Config{}) // lê TRACT_API_KEY

sale, err := client.Transactions.Create(ctx, tract.RecordTransaction{
	PreciseAmount: tract.Cents(15000), Precision: 100, Currency: "BRL",
	Source: "@clientes", Destination: "@caixa",
	Reference: "pedido-1001", Description: "Venda 1001",
	AllowOverdraft: true, // o dinheiro vem de fora
})
```
:::

```json resposta 201
{
  "transaction_id": "txn_7e4d15f0-166a-471a-870a-fd1899505c05",
  "status": "QUEUED",
  "precise_amount": 15000,
  "precision": 100,
  "currency": "BRL",
  "source": "@clientes",
  "destination": "@caixa",
  "reference": "pedido-1001"
}
```

`QUEUED` quer dizer que ela entrou na fila. Costuma ser aplicada em instantes.

### Veja o saldo

:::abas
```bash cURL
curl {{api}}/balances/indicator/@caixa/currency/BRL \
  -H "X-Tract-Key: $TRACT_API_KEY"
```
```ts TypeScript
const caixa = await tract.balances.byName('@caixa', 'BRL')
```
```python Python
caixa = tract.balances.by_name("@caixa", "BRL")
```
```go Go
caixa, err := client.Balances.ByName(ctx, "@caixa", "BRL")
```
:::

```json resposta 200
{
  "balance_id": "bln_032412df-a3bc-44c0-9c18-e60684c227fb",
  "indicator": "@caixa",
  "currency": "BRL",
  "balance": 15000,
  "credit_balance": 15000,
  "debit_balance": 0
}
```

Os valores vêm em centavos: `15000` são R$ 150,00.
:::

## Para onde ir agora

- [Confira um extrato](/docs/conferir/) e veja o que não bateu.
- [Receba um aviso](/docs/avisos/) quando uma conferência terminar.
- [Ligue o Claude](/docs/assistentes/) e pergunte sobre a conta.

:::nota
O endereço público é uma versão de teste. Depois de um tempo sem uso, a primeira resposta pode demorar perto de um minuto. Use dados inventados enquanto testa.
:::
