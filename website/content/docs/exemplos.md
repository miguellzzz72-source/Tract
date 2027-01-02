---
title: Exemplos prontos
lead: Três casos comuns que sobem com um comando, num Tract só seu.
---

Você precisa do Docker. Cada exemplo liga um Tract novo na sua máquina, faz o que promete e confere o resultado no fim. Se algo não bater, ele para e diz.

```bash Terminal
git clone https://github.com/miguellzzz72-source/Tract.git
cd Tract/examples
```

## Carteira digital

```bash Terminal
docker compose run --rm wallet
```

Ana põe R$ 100 na carteira, o mesmo aviso de depósito chega duas vezes e só um vale. Depois ela reserva R$ 30 e paga R$ 27,50. No fim, vinte compras chegam no mesmo instante com dinheiro para sete, e sete passam.

Por que isso é difícil: [Vinte compras, dinheiro para sete](/artigos/vinte-compras/).

## Divisão de pagamento num marketplace

```bash Terminal
docker compose run --rm marketplace
```

Uma venda de R$ 250 é dividida entre quem vendeu, a plataforma e o meio de pagamento, sem sobrar centavo, nem quando a porcentagem não dá conta exata. Depois a vendedora recebe o que tem.

## Conciliação de Pix

```bash Terminal
docker compose run --rm pix
```

O banco e as vendas somam o mesmo total, e três coisas estão erradas: uma venda que não caiu, uma tarifa que ninguém lançou e um Pix sem dono.

## Mexa neles

Cada exemplo é um arquivo curto em Python, sem nada para instalar. Mude um valor e rode de novo. Para o seu sistema, use uma das [bibliotecas](/docs/bibliotecas/).

Quando terminar, apague tudo:

```bash Terminal
docker compose down -v
```

:::nota
As chaves desses exemplos são públicas, e o Tract deles só atende a sua máquina. Para um servidor de verdade, veja [No seu servidor](/docs/servidor-proprio/).
:::
