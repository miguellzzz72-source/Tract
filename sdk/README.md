# Bibliotecas do Tract

Para o seu sistema registrar dinheiro e conferir extratos em TypeScript, Python, Go, Java, .NET ou PHP. Todas fazem o mesmo, não dependem de nenhum outro pacote e são testadas a cada mudança contra um servidor de verdade.

Crie uma chave em **Chaves de API** no aplicativo e guarde em `TRACT_API_KEY`. Sem outro endereço em `TRACT_URL`, as bibliotecas falam com https://tractledger.onrender.com.

## Instalar

```sh
# TypeScript ou JavaScript: Node 20.3 ou mais novo, Deno, Bun
npm install https://github.com/miguellzzz72-source/Tract/releases/download/sdk-v0.2.0/tract-ledger-0.2.0.tgz

# Python 3.10 ou mais novo
pip install "tract-ledger @ git+https://github.com/miguellzzz72-source/Tract@sdk-v0.2.0#subdirectory=sdk/python"

# Go 1.24 ou mais novo
go get github.com/miguellzzz72-source/tract/sdk/go@v0.2.0
```

As outras três são um arquivo da [página de versões](https://github.com/miguellzzz72-source/Tract/releases/tag/sdk-v0.2.0). Baixe para uma pasta do seu projeto, aqui chamada `pacotes`:

```sh
# Java 17 ou mais novo: tract-ledger-0.2.0.jar. Com Maven:
mvn install:install-file -Dfile=pacotes/tract-ledger-0.2.0.jar

# .NET 8 ou mais novo: TractLedger.0.2.0.nupkg
dotnet add package TractLedger --source "$PWD/pacotes"

# PHP 8.2 ou mais novo: tract-ledger-php-0.2.0.zip
composer config repositories.tract artifact pacotes
composer require tract/ledger
```

## Registrar uma venda

```ts
import { Tract, money } from 'tract-ledger'

const tract = new Tract()
await tract.transactions.create({
  ...money('150.00', 'BRL'),
  source: '@clientes',
  destination: '@caixa',
  reference: 'pedido-1001',
  description: 'Venda 1001',
  allow_overdraft: true, // o dinheiro vem de fora
})
```

```python
from tract import Tract, money

tract = Tract()
tract.transactions.create({
    **money("150.00", "BRL"),
    "source": "@clientes", "destination": "@caixa",
    "reference": "pedido-1001", "description": "Venda 1001",
    "allow_overdraft": True,
})
```

```go
client, err := tract.New(tract.Config{})
sale, err := client.Transactions.Create(ctx, tract.RecordTransaction{
	PreciseAmount: tract.Cents(15000), Precision: 100, Currency: "BRL",
	Source: "@clientes", Destination: "@caixa",
	Reference: "pedido-1001", Description: "Venda 1001",
	AllowOverdraft: true,
})
```

```java
import dev.pages.tractledger.*;
import dev.pages.tractledger.Model.*;

Tract tract = new Tract();
tract.transactions.create(new RecordTransaction()
    .preciseAmount(Money.minor("150.00", 100)).precision(100L).currency("BRL")
    .source("@clientes").destination("@caixa")
    .reference("pedido-1001").description("Venda 1001")
    .allowOverdraft(true));
```

```csharp
using TractLedger;

var tract = new TractClient();
await tract.Transactions.CreateAsync(new RecordTransaction
{
    PreciseAmount = Money.Minor("150.00"), Precision = 100, Currency = "BRL",
    Source = "@clientes", Destination = "@caixa",
    Reference = "pedido-1001", Description = "Venda 1001",
    AllowOverdraft = true,
});
```

```php
use Tract\{Money, Tract};

$tract = new Tract();
$tract->transactions->create([
    ...Money::of('150.00', 'BRL'),
    'source' => '@clientes', 'destination' => '@caixa',
    'reference' => 'pedido-1001', 'description' => 'Venda 1001',
    'allow_overdraft' => true,
]);
```

**A mesma referência só entra uma vez.** Se a internet cair no meio, a biblioteca envia de novo; se a primeira já tinha chegado, ela devolve a primeira. O dinheiro não anda duas vezes.

**Use texto para valores**, como `"150.00"`. Um número quebrado erra centavos: `0.1 + 0.2` não dá `0.3`.

## Conferir um extrato

```ts
const { balanced, findings } = await tract.check({
  account: 'Itaú conta movimento',
  statement: { name: 'extrato.ofx', data: await readFile('extrato.ofx') },
  sales: { name: 'vendas.csv', data: await readFile('vendas.csv') },
  amountFormat: 'br', // 1.234,56
})
for (const f of findings) console.log(f.severity, f.amount, f.explanation)
```

Em Python, `tract.check("extrato.ofx", "vendas.csv", "Itaú conta movimento", amount_format="br")`. Em Go, `client.Check(ctx, tract.CheckInput{...})`. Em Java, `tract.check(Upload.of(Path.of("extrato.ofx")), Upload.of(Path.of("vendas.csv")), "Itaú conta movimento", "br")`. Em C#, `await tract.CheckAsync(Upload.From("extrato.ofx"), Upload.From("vendas.csv"), "Itaú conta movimento", "br")`. Em PHP, `$tract->check(Upload::from('extrato.ofx'), Upload::from('vendas.csv'), 'Itaú conta movimento', 'br')`.

Se você já registra as vendas no Tract, não envie planilha: crie a fonte com `config.balance_id`, o saldo que é aquela conta do banco, e mande só o extrato com `sources.upload` e `sources.match`. Enviar os mesmos arquivos de novo não duplica nada.

## Percorrer uma lista

```ts
for await (const t of tract.transactions.listAll({ status_eq: 'APPLIED', created_at_gte: '2027-01-01' })) { }
```

```python
for t in tract.transactions.list_all(status_eq="APPLIED"): ...
```

```go
for t, err := range client.Transactions.ListAll(ctx, tract.TransactionsListQuery{Filters: map[string]string{"status_eq": "APPLIED"}}) { }
```

Em Java, `tract.transactions.listAll(new TransactionsListQuery().filter("status_eq", "APPLIED"))`. Em C#, `await foreach` sobre `tract.Transactions.ListAllAsync(...)`. Em PHP, `foreach` sobre `$tract->transactions->listAll(['status_eq' => 'APPLIED'])`. As páginas são pedidas conforme você avança.

## Quando algo dá errado

O erro tem um `code` que não muda entre versões, como `TXN_INSUFFICIENT_FUNDS`. Decida por ele, e não pela mensagem.

```ts
try { … } catch (e) {
  if (e instanceof TractError && e.code === 'TXN_INSUFFICIENT_FUNDS') avisarCliente()
  else throw e
}
```

Em Java e C#, a exceção é `TractException`, com `code()` e `Code`. Em PHP, `TractException` com `errorCode`. Em Go, `tract.IsCode(err, "...")`.

As bibliotecas tentam de novo, com espera, só o que pode ser repetido: consultas, transações com referência, e qualquer pedido que o servidor avisou não ter feito. Um estorno que ficou sem resposta não é repetido: consulte antes.

## Receber avisos

Quando algo acontece na conta, o Tract chama um endereço seu. Crie o endereço com `tract.webhookEndpoints.create(...)` ou na tela **Avisos ao sistema**, guarde o segredo e confira cada aviso antes de agir:

```ts
const ok = await verifyEvent({
  payload: corpoComoChegou,
  id: req.headers['webhook-id'],
  timestamp: req.headers['webhook-timestamp'],
  signature: req.headers['webhook-signature'],
  secret: process.env.TRACT_WEBHOOK_SECRET, // começa com whsec_
})
```

`verify_event(...)` em Python, `VerifyEvent(...)` em Go, `Webhooks.verifyEvent(...)` em Java, `Webhooks.VerifyEvent(...)` em C# e `Webhooks::verifyEvent(...)` em PHP fazem o mesmo. O formato é o do [Standard Webhooks](https://www.standardwebhooks.com). Os eventos estão em [docs/webhooks.md](../docs/webhooks.md).

Quem roda o próprio servidor também recebe os avisos do operador, com outro formato e a chave do servidor. Para esses, use `verifyWebhook`, com os cabeçalhos `x-tract-signature` e `x-tract-timestamp`.

## Licença

As bibliotecas têm licença MIT: use, mude e distribua dentro do seu produto. O servidor do Tract, que é o resto deste repositório, continua com a [licença dele](../LICENSE.md).

## Mudar as bibliotecas

`openapi/tract.yaml` descreve a API, e `sdk/gen/operations.txt` diz o nome de cada operação. Depois de mudar um deles, rode `go run ./sdk/gen`. O que está em `generated.*` não é editado à mão. Uma rota nova sem nome em `operations.txt` faz a verificação falhar.
