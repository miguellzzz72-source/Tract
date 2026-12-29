# Conferência de taxas e prazos — desenho

Data: 28/12/2026. Estado: aprovado.

## Intenção

O Tract responde se o extrato bate com o livro. Esta conferência responde se o PSP
cobrou a taxa combinada e repassou no prazo. Quando o livro copia a taxa do PSP, o
match fecha limpo mesmo com a taxa errada; por isso a comparação é com o contrato.

O resultado que importa: um valor em reais cobrado a mais e uma lista de repasses
atrasados, cada item com a linha e a conta que o justificam.

## Objetivos e limites

Na primeira versão:

- `tract reconcile extrato livro --contract contrato.json`, com seção própria no
  relatório HTML e no JSON.
- A função de navegador (`tractReconcile`) aceita o contrato como quinto argumento
  opcional.

Fora desta versão: API do servidor e tela web, conectores, campo de contrato na
página do site, antecipação, parcelas não descritas no texto, venda que nunca foi
repassada (já aparece como lançamento sem extrato).

Não pode acontecer: acusar cobrança a mais ou atraso com base em suposição. Linha
que não dá para conferir entra em "não conferidas" com o motivo.

Sem `--contract`, o relatório é o mesmo de hoje.

## Abordagens

1. **Conferência separada, depois do match (escolhida).** Função pura sobre as linhas
   e os pares já calculados. Não altera o matching.
2. Contrato dentro do matching: pares mais precisos, mas mexe na parte mais sensível.
3. Só medir a taxa efetiva: sem contrato, o cliente precisa descobrir o erro sozinho.

## Contrato

JSON, sem dependência nova:

```json
{
  "termos_taxa": ["taxa", "tarifa"],
  "feriados": ["2026-11-02", "2026-11-20"],
  "meios": [
    {"nome": "Pix", "reconhecer": ["pix recebido"], "percentual": "0.99",
     "fixo": "0.00", "minimo": "0.49", "prazo_dias": 1, "dias": "corridos"},
    {"nome": "Cartão de crédito", "reconhecer": ["cartão de crédito"],
     "percentual": "3.99", "fixo": "0.39", "prazo_dias": 30, "dias": "corridos"}
  ]
}
```

- `reconhecer` é comparado com a descrição da linha de venda, sem diferenciar
  maiúsculas ou acentos. Vence o termo mais longo; empate entre meios diferentes
  deixa a linha como não conferida.
- Taxa esperada = `max(minimo, percentual × bruto + fixo)`, em centavos inteiros,
  metade arredondada para cima. Diferença de até 1 centavo é aceita.
- `dias`: `corridos` ou `uteis` (sem sábado, domingo e `feriados`).
- Nos dois casos, vencimento em sábado, domingo ou data de `feriados` passa para o
  próximo dia útil.
- `prazo_dias` é opcional; sem ele, o meio só confere a taxa.
- Campo desconhecido, número inválido ou meio sem `reconhecer` faz o comando falhar
  antes de gerar qualquer relatório.

## Como confere

**Taxa.** Dentro do extrato, agrupa por referência não vazia. Exige exatamente uma
linha positiva (a venda). A taxa é a soma das linhas negativas do grupo cuja
descrição contém um termo de `termos_taxa`; estorno não conta. Resultados:

- cobrada acima do esperado → **cobrança a mais**;
- abaixo → **cobrança a menor**, listada à parte e sem compensar o total acima;
- não conferida: sem referência, mais de uma venda no grupo, meio não reconhecido,
  ou sem linha de taxa quando o contrato prevê uma (lote ou repasse líquido);
- linha negativa da mesma referência que mencione "antecip" deixa a taxa da venda não
  conferida, com o motivo `taxa de antecipação`, e nunca entra na soma;
- linha de taxa negativa da mesma referência que mencione chargeback, contestação,
  disputa, devolução, reembolso, saque ou transferência (sem diferenciar maiúsculas ou
  acentos) deixa a taxa da venda não conferida, com o motivo `taxa de outro evento`, e
  nunca entra na soma. Estorno e antecipação mantêm os motivos próprios;
- linha de taxa negativa sem referência, ou cuja referência não tem venda no extrato,
  entra em não conferidas com o motivo `taxa sem venda`;
- se o extrato tem linhas rejeitadas, o que seria cobrança a mais fica não conferido,
  com o motivo `extrato com linhas rejeitadas`.

Cada cobrança a mais ou a menor traz as linhas de taxa somadas (descrição e valor).

Extratos em que venda e taxa não trazem a mesma referência ficam como não conferidos
nesta versão. Em `demo/pilot-semireal` (CSV e OFX), 1.008 das 1.069 linhas positivas
formam par venda e taxa pela referência.

**Prazo.** Só para vendas com par `matched` pelo motor, com um único lançamento
positivo no livro. Vencimento = data do lançamento + `prazo_dias`, levado ao próximo
dia útil quando cai em sábado, domingo ou feriado. Linha do extrato com data depois do
vencimento → **repasse atrasado**; o item traz venda, vencimento, repasse e os dias
corridos de atraso após o vencimento. Pares em revisão ou ambíguos ficam como não
conferidos. Isso pressupõe que o livro usa a data da venda; o relatório diz isso.

Dia do registro: arquivo só com datas usa a data escrita. Em BRL, se o arquivo traz
horários, cada registro dele (inclusive meia-noite UTC, que é 21:00 em UTC−3) tem duas
datas: em UTC e em UTC−3. Só é atraso quando há atraso nas duas; se elas discordam, o
prazo fica não conferido, com o motivo `horário ambíguo`. O item mostra as datas em
UTC−3.

Venda cuja descrição no extrato ou no livro traz "parcela" ou "parc." fica com o prazo
não conferido (`venda parcelada`); a taxa é conferida normalmente.

Se o extrato ou o livro tem linhas rejeitadas, o que seria atraso fica não conferido
(`extrato com linhas rejeitadas` ou `livro com linhas rejeitadas`).

O par depende da referência. Se ela identifica um cliente, e não um pedido, o par
precisa ser confirmado; o relatório, junto da tabela de atrasos, e o README dizem isso.

Atraso tão longo que o motor não confirma o par fica como `par não confirmado`. Por
isso o valor repassado com atraso é um mínimo, e o relatório diz isso.

## Relatório

Seção "Taxas e prazos": totais (vendas com taxa conferida, valor cobrado a mais, valor
repassado com atraso, prazos conferidos e quantidade não conferida), depois as tabelas
de cobrança a mais, atrasos e cobrança a menor, com referência, meio, bruto, linhas de
taxa somadas, cobrado, esperado ou datas. As não conferidas aparecem em `<details>`,
contadas por motivo e listadas uma a uma (referência, descrição, conferência, motivo).
O resumo do terminal traz os mesmos totais. No JSON, `terms_checked` é a quantidade de
prazos conferidos.

Os achados ficam fora de `findings`: não mudam severidades, `--fail-on` nem o
fechamento.

## Peças

- `reconciliation/contract.go`: leitura e validação do contrato.
- `reconciliation/contract_check.go`: conferência (linhas + pares → resultado).
- `LocalOptions.Contract` e `LocalReport.Contract` (omitido quando não há contrato).
- Trecho novo no template HTML, flag no CLI, quinto argumento no WASM, README.

Cada arquivo abaixo de 500 linhas.

## Testes

- Unidade: arredondamento, mínimo, dias úteis, escolha do meio, cada motivo de "não
  conferida".
- Contrato inválido não gera relatório.
- Sem contrato, saída idêntica à atual.
- `demo/pilot-reference` com o contrato certo: zero cobrança a mais nas vendas
  reconhecidas; com uma taxa alterada de propósito no teste, exatamente ela aparece.

## Decisões minhas, para você conferir

1. Contrato em arquivo JSON, sem formulário.
2. Tolerância de 1 centavo.
3. Cobrança a menor não abate a cobrança a mais.
4. Os achados não bloqueiam fechamento nem `--fail-on`.
5. Meio de pagamento reconhecido só pela descrição.
6. Página do site e conectores ficam para depois.
