---
title: Bibliotecas
lead: Seis linguagens, os mesmos nomes, nenhuma dependência.
---

Todas fazem a mesma coisa e são testadas a cada mudança contra um servidor de verdade. A licença é MIT: use, mude e distribua dentro do seu produto.

## Instalar

:::abas
```bash TypeScript
# Node 20.3 ou mais novo, Deno ou Bun
npm install https://github.com/miguellzzz72-source/Tract/releases/download/sdk-v{{sdk}}/tract-ledger-{{sdk}}.tgz
```
```bash Python
# Python 3.10 ou mais novo
pip install "tract-ledger @ git+https://github.com/miguellzzz72-source/Tract@sdk-v{{sdk}}#subdirectory=sdk/python"
```
```bash Go
# Go 1.24 ou mais novo
go get github.com/miguellzzz72-source/tract/sdk/go@v{{sdk}}
```
```bash Java
# Java 17 ou mais novo, com o arquivo da página de versões na pasta "pacotes"
mvn install:install-file -Dfile=pacotes/tract-ledger-{{sdk}}.jar
```
```bash C#
# .NET 8 ou mais novo, com o arquivo da página de versões na pasta "pacotes"
dotnet add package TractLedger --source "$PWD/pacotes"
```
```bash PHP
# PHP 8.2 ou mais novo, com o arquivo da página de versões na pasta "pacotes"
composer config repositories.tract artifact pacotes
composer require tract/ledger
```
:::

Os arquivos de Java, .NET e PHP estão na [página de versões](https://github.com/miguellzzz72-source/Tract/releases/tag/sdk-v{{sdk}}).

## Registrar uma venda

:::abas
```ts TypeScript
import { Tract, money } from 'tract-ledger'

const tract = new Tract()
await tract.transactions.create({
  ...money('150.00', 'BRL'),
  source: '@clientes',
  destination: '@caixa',
  reference: 'pedido-1001',
  description: 'Venda 1001',
  allow_overdraft: true,
})
```
```python Python
from tract import Tract, money

tract = Tract()
tract.transactions.create({
    **money("150.00", "BRL"),
    "source": "@clientes", "destination": "@caixa",
    "reference": "pedido-1001", "description": "Venda 1001",
    "allow_overdraft": True,
})
```
```go Go
client, err := tract.New(tract.Config{})
sale, err := client.Transactions.Create(ctx, tract.RecordTransaction{
	PreciseAmount: tract.Cents(15000), Precision: 100, Currency: "BRL",
	Source: "@clientes", Destination: "@caixa",
	Reference: "pedido-1001", Description: "Venda 1001",
	AllowOverdraft: true,
})
```
```java Java
import dev.pages.tractledger.*;
import dev.pages.tractledger.Model.*;

Tract tract = new Tract();
tract.transactions.create(new RecordTransaction()
    .preciseAmount(Money.minor("150.00", 100)).precision(100L).currency("BRL")
    .source("@clientes").destination("@caixa")
    .reference("pedido-1001").description("Venda 1001")
    .allowOverdraft(true));
```
```csharp C#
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
```php PHP
use Tract\{Money, Tract};

$tract = new Tract();
$tract->transactions->create([
    ...Money::of('150.00', 'BRL'),
    'source' => '@clientes', 'destination' => '@caixa',
    'reference' => 'pedido-1001', 'description' => 'Venda 1001',
    'allow_overdraft' => true,
]);
```
:::

Escreva os valores como texto, `"150.00"`. Número quebrado erra centavos: `0.1 + 0.2` não dá `0.3`.

## Percorrer uma lista

As páginas são pedidas conforme você avança.

:::abas
```ts TypeScript
for await (const t of tract.transactions.listAll({ status_eq: 'APPLIED', created_at_gte: '2027-01-01' })) {
  console.log(t.reference, t.precise_amount)
}
```
```python Python
for t in tract.transactions.list_all(status_eq="APPLIED"):
    print(t["reference"], t["precise_amount"])
```
```go Go
query := tract.TransactionsListQuery{Filters: map[string]string{"status_eq": "APPLIED"}}
for t, err := range client.Transactions.ListAll(ctx, query) {
	if err != nil {
		return err
	}
	fmt.Println(t.Reference)
}
```
:::

## O que elas fazem por você

- Enviam de novo, com espera, só o que pode ser repetido: consultas, transações com referência e pedidos que o servidor avisou não ter feito.
- Se a internet cair depois de uma transação com referência, devolvem a primeira em vez de criar outra.
- Não repetem sozinhas um estorno que ficou sem resposta. Consulte antes.
