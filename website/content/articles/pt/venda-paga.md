---
title: A venda estava paga. A conferência dizia que não.
lead: Um defeito nosso, como ele passou pelos testes e o que ele ensina sobre dizer que algo está faltando.
date: 2027-01-02
---

O Tract compara o que a empresa vendeu com o que o banco ou o meio de pagamento diz que entrou. Quando uma venda não tem par no extrato, ele avisa: registrada, mas não entrou.

No primeiro dia de 2027 descobrimos que esse aviso podia ser mentira. Ninguém de fora usava ainda. Se usasse, seria todo dia.

## Três vendas, uma sem pagamento

Imagine três vendas no mesmo dia. Duas foram pagas e uma não. A resposta certa é um caso para investigar. O Tract abria quatro.

A conferência de um arquivo estava certa, e era isso que os testes faziam: um extrato inteiro contra uma lista inteira. Só que um meio de pagamento ligado não entrega o dia inteiro. Ele entrega um pedaço de madrugada, outro na madrugada seguinte, ou um pagamento por vez, a cada aviso.

| O que chegou | O que o Tract via | O que ele dizia |
|---|---|---|
| Primeiro pedaço, com a venda 1 | vendas 1, 2 e 3 | faltam a 2 e a 3 |
| Segundo pedaço, com a venda 2 | vendas 1, 2 e 3 | faltam a 1 e a 3 |

A venda 1 estava paga. O segundo pedaço é que não sabia disso. A venda 3 aparecia duas vezes, uma em cada pedaço.

## Ausência só prova alguma coisa se você olhou tudo

Encontrar um par é uma afirmação que um pedaço sozinho consegue provar: os dois lados estão ali. Dizer que algo **não está** é diferente. Isso só vale se você viu o período inteiro, ou se sabe o que viu quem olhou o resto.

Cada pedaço falava como se fosse o extrato todo. O erro não estava na comparação, que continuou igual. Estava na certeza.

## A correção óbvia quebra outra coisa

A primeira ideia é simples: tirar da lista as vendas que outro pedaço já explicou. Ela funciona até alguém mandar o mesmo extrato de novo em outro formato, um CSV no lugar do OFX. Agora todas as vendas já foram explicadas, e cada linha do arquivo novo fica sem par.

Por isso a venda volta para a lista quando o pedaço atual traz uma linha igual à que já a explicou, com o mesmo valor e o mesmo dia:

```go A regra, resumida
// Uma venda responde por um pagamento. Ela só volta para a lista se este pedaço
// traz a mesma linha que já a explicou: é o mesmo extrato, enviado de novo.
if explicada.Certa && !aqui[linha{explicada.Valor, explicada.Dia}] {
    fora[explicada.ID] = true
}
```

Sobraram mais três decisões, e cada uma virou um teste:

- **Um par em dúvida não conta como explicação.** Enquanto uma pessoa não confirma, a venda continua disponível.
- **O pagamento que chega depois fecha o caso antigo.** Ele fica assinado por Tract, com o motivo escrito, para ninguém achar que foi uma pessoa.
- **Decisão de gente não muda.** Se alguém já disse que aquilo não era problema, o pedaço seguinte não reabre.

## O que os testes não viam

Os testes eram bons e todos passavam. Eles só tinham a mesma suposição do código: a de que um extrato chega inteiro. Achamos o defeito ao construir um resumo diário para o celular: foi a primeira vez que simulamos um meio de pagamento ligado, dia após dia, em vez de um arquivo enviado.

Ficou uma pergunta que agora fazemos antes de qualquer alerta: **quem está dizendo que falta viu tudo?** Ela serve para estoque, para cópia de segurança e para fila de mensagens.

O código está em [`reconciliation/pieces.go`](https://github.com/miguellzzz72-source/Tract/blob/main/reconciliation/pieces.go), com os testes ao lado.
