---
title: Vinte compras, dinheiro para sete
lead: Uma carteira com R$ 72,50 recebe vinte compras de R$ 10 no mesmo instante. Quantas passam depende de uma linha de SQL.
date: 2027-01-02
---

Sete deveriam passar. Medimos cinco jeitos de fazer isso no PostgreSQL 17, com vinte conexões ao mesmo tempo. Dois deles vendem dinheiro que não existe.

| Como desconta | Compras aceitas | Saldo no fim |
|---|---|---|
| Lê o saldo e grava o resultado | 20 | R$ 62,50 |
| Lê o saldo e subtrai no `UPDATE` | 19 ou 20 | −R$ 127,50 |
| `REPEATABLE READ` | 1 | R$ 62,50 |
| Tranca a linha antes de ler | 7 | R$ 2,50 |
| Um `UPDATE` com a condição dentro | 7 | R$ 2,50 |

## O jeito que todo mundo escreve primeiro

```sql Ler, decidir, gravar
BEGIN;
SELECT balance FROM wallets WHERE id = 1;      -- a aplicação recebe 7250
-- a aplicação confere: 7250 >= 1000, pode
UPDATE wallets SET balance = 6250 WHERE id = 1;
INSERT INTO purchases (wallet_id, amount) VALUES (1, 1000);
COMMIT;
```

Cada conexão leu 72,50, decidiu que podia e gravou 62,50. As vinte compras entraram e o saldo caiu uma vez só. Saíram R$ 200 em compras de uma carteira que tinha R$ 72,50, e ela ainda mostra dinheiro.

Esse é o pior dos erros, porque nada reclama. O saldo está positivo, nenhuma transação falhou e um `CHECK (balance >= 0)` teria deixado passar.

## Subtrair no banco não resolve

```sql Melhor, e ainda errado
UPDATE wallets SET balance = balance - 1000 WHERE id = 1;
```

Agora cada compra desconta de verdade, e o saldo vai a −127,50. A conta está certa, mas a decisão de deixar passar continua sendo tomada com um número velho. Aqui o `CHECK` ajudaria.

## Subir o isolamento muda o problema de lugar

Com `REPEATABLE READ`, o PostgreSQL percebe que a linha mudou depois da leitura e derruba a transação. Uma compra passou e dezenove voltaram com erro. Nenhum centavo foi inventado, mas seis clientes com saldo ouviram um não.

É uma escolha honesta se a sua aplicação repete a transação inteira quando recebe o erro `40001`. Sem isso, ela troca dinheiro errado por venda perdida.

## Os dois que funcionam

Trancar a linha antes de ler faz as outras compras esperarem a vez:

```sql Trancar
SELECT balance FROM wallets WHERE id = 1 FOR UPDATE;
```

Ou a decisão vai para dentro do comando que move o dinheiro:

```sql Decidir e gravar juntos
WITH paid AS (
  UPDATE wallets SET balance = balance - 1000
  WHERE id = 1 AND balance >= 1000
  RETURNING id
)
INSERT INTO purchases (wallet_id, amount)
SELECT id, 1000 FROM paid;
```

Quando a linha está ocupada, o PostgreSQL espera e confere a condição de novo com o valor novo. Nos dois casos, sete passaram em todas as medições.

O segundo é mais curto e serve para uma carteira só. Uma transferência mexe em duas linhas, e aí aparece outra armadilha: se uma compra tranca A e depois B, e outra tranca B e depois A, as duas ficam paradas. Tranque sempre na mesma ordem.

## O pedido que chega duas vezes

Nada disso protege do cliente que aperta o botão de novo, nem do aviso que o meio de pagamento manda outra vez. São dois pedidos válidos, um depois do outro. Para eles, o que resolve é uma referência que só vale uma vez:

```sql Uma referência, uma compra
ALTER TABLE purchases ADD COLUMN reference text UNIQUE;
```

## Como o Tract faz

No livro do Tract, os saldos de uma transação são trancados sempre na mesma ordem. Cada saldo tem um número de versão, e a gravação só vale se ele ainda for o que foi lido. A referência é única. São três barreiras, porque cada uma segura um erro diferente.

Você pode ver isso acontecendo. O exemplo abaixo sobe um Tract na sua máquina e dispara as vinte compras:

```bash Terminal
git clone https://github.com/miguellzzz72-source/Tract.git
cd Tract/examples
docker compose run --rm wallet
```

```text O que aparece
4. Twenty purchases of R$ 10.00 at the same instant, and money for seven
  ok   seven are paid
  ok   thirteen are refused for lack of money
  ok   Ana has R$ 2.50, and never less than zero
```

As medições são do `pgbench`, com vinte conexões e uma compra em cada, repetidas de duas a três vezes por jeito. O primeiro jeito deu vinte em todas.
