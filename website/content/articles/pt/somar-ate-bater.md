---
title: Somar até bater
lead: Com vinte vendas na planilha, o mesmo depósito fecha de quatro jeitos diferentes. Três deles são sorte.
date: 2027-01-02
---

Caiu um depósito de R$ 731,58 e não existe venda com esse valor. A primeira ideia é procurar vendas que, somadas, deem R$ 731,58. Funciona, e esse é o problema: quase sempre dá para achar.

Sorteamos listas de vendas, pagamos um terço delas num depósito só e contamos de quantos jeitos dava para chegar naquele valor exato, no centavo.

| Vendas na lista | Combinações possíveis | Jeitos de dar o valor exato |
|---|---|---|
| 8 | 256 | 1 |
| 12 | 4.096 | 1 |
| 16 | 65.536 | 1 |
| 20 | 1.048.576 | 4 |
| 24 | 16.777.216 | 55 |

O número da última coluna é o do meio, em 60 sorteios (30 no último caso). Com 24 vendas, nenhum sorteio teve uma resposta só. Uma loja com 24 vendas por semana não é grande.

Então um programa que soma até bater, e mostra o que achou com cara de certeza, vai errar. E erra do pior jeito, porque a conta que ele mostra fecha.

## O que fazemos no lugar

**Procurar menos.** Quem repassa dinheiro paga dias inteiros, e não uma escolha de vendas. Só testamos sequências de dias completos, com no máximo uma venda de fora. Os milhões de combinações viram algumas dezenas.

**Contar as tentativas.** Um valor como R$ 731,58 é um entre 73.158 possíveis. Se testamos 40 somas, a chance de uma delas bater por sorte é perto de 40 em 73.158. Abaixo de uma em 500, chamamos a causa de provada. Até uma em dez, de provável. Acima disso, não dizemos nada.

**Desconfiar de número redondo.** R$ 200,00 é um preço comum, e R$ 187,43 não é. O valor redondo prova muito menos, e a conta acima leva isso em consideração.

**Duas respostas são nenhuma.** Se dois períodos diferentes dão o mesmo valor, não escolhemos um.

## Quanto acerta

Inventamos 400 meses de uma loja, cada um com erros que nós mesmos colocamos: um repasse de dois dias, uma tarifa, uma devolução, um dinheiro que entrou e voltou, um valor digitado errado. Também colocamos diferenças sem explicação nenhuma. Depois comparamos o que o Tract disse com o que tinha sido feito.

| O que ele disse | Vezes | Erradas |
|---|---|---|
| Causa provada | 3.413 | 1 |
| Causa provável | 1.624 | 11 |
| Nada, quando não havia o que achar | 2.284 | |
| Alguma causa, quando não havia | 5 | 5 |

A primeira versão acertava 96% do que chamava de provado. Uma em cada 25 era invenção, e as explicações erradas eram tão bem escritas quanto as certas. Ela juntava um pagamento e uma venda de valores parecidos e chamava a diferença de taxa. Hoje uma taxa só é taxa se os dois lados tiverem a mesma referência.

O preço do cuidado é ficar quieto. O Tract explica 65% das linhas que fazem parte de um repasse, 76% dos valores digitados errado e 68% do que entrou e voltou. O resto continua na lista, sem causa, para uma pessoa olhar.

São meses inventados, e isso importa: um extrato de verdade tem erros que não pensamos em sortear. O teste roda de novo a cada mudança no código, e a mudança não entra se o acerto do que é provado ficar abaixo de 99,5%.

## Por que não pedir para uma IA

Um modelo de linguagem escreve uma explicação para qualquer par de números. Ele pode ajudar a ler, mas não sabe dizer quantas combinações tentou, e a resposta pode mudar se você perguntar de novo. Aqui a causa sai das linhas, a mesma toda vez, e qualquer pessoa confere com uma calculadora. Quem quiser conversar com um assistente recebe a causa já pronta, com as linhas que provam.

O código da medição está em `reconciliation/cause_measure_test.go`. Para rodar:

```bash Terminal
git clone https://github.com/miguellzzz72-source/Tract.git
cd Tract
go test ./reconciliation -run TestCausesAreRight -v
```
