import type { Row } from "./sample-findings";

/** Invented lines in the words a shop uses. The kinds are the ones in sample-findings.ts. */
const d14 = "14/04";

const row = (ref: string, text: string, amount: string, date = d14): Row => ({ date, ref, text, amount });

export const steps: { title: string; text: string; statement: (Row | null)[]; ledger: (Row | null)[]; plain: boolean }[] = [
  {
    title: "Baixe o extrato no site do banco",
    text: "Procure por exportar ou salvar. OFX é o melhor. Excel e CSV também servem.",
    statement: [row("", "Pix pedido 1001", "150,00"), row("", "Pix pedido 1002", "89,90"), row("", "Tarifa", "−29,90")],
    ledger: [],
    plain: true,
  },
  {
    title: "Junte a planilha do que você vendeu",
    text: "Do seu sistema, do ERP ou feita à mão. Precisa de data e valor. O número do pedido ajuda muito.",
    statement: [],
    ledger: [row("1001", "Venda no Pix", "150,00"), row("1002", "Venda no Pix", "89,90"), row("1003", "Venda no cartão", "210,00")],
    plain: true,
  },
  {
    title: "Veja o que não bate",
    text: "Em amarelo fica só o que precisa da sua atenção, com o motivo escrito em português.",
    statement: [row("", "Tarifa", "−29,90"), null],
    ledger: [null, row("1003", "Venda no cartão", "210,00")],
    plain: false,
  },
];

export const found: { title: string; body: string; statement: Row[]; ledger: Row[] }[] = [
  {
    title: "Saiu dinheiro e ninguém anotou.",
    body: "Uma tarifa, um estorno, um repasse que outra pessoa fez.",
    statement: [row("TAR-4468", "Tarifa de estorno", "−37,80")],
    ledger: [],
  },
  {
    title: "A venda está na planilha, mas não caiu.",
    body: "O pedido foi para a rua e o dinheiro não chegou na conta.",
    statement: [],
    ledger: [row("PED-4484", "Venda no Pix", "310,00")],
  },
  {
    title: "O pedido caiu com outro valor.",
    body: "Aqui faltam 2,90. Quase sempre é uma taxa que ninguém lançou.",
    statement: [row("PED-4480", "Pix recebido", "97,10")],
    ledger: [row("PED-4480", "Venda no Pix", "100,00")],
  },
  {
    title: "Duas vendas servem para o mesmo Pix.",
    body: "O Tract diz que não dá para saber, em vez de escolher uma e parecer certo.",
    statement: [row("", "Pix recebido", "59,90")],
    ledger: [row("PED-4482", "Venda no Pix", "59,90"), row("PED-4483", "Venda no Pix", "59,90")],
  },
  {
    title: "O valor é igual, quatro dias depois.",
    body: "Pode ser um repasse atrasado ou uma coincidência. Você decide.",
    statement: [row("", "Crédito em conta", "240,00")],
    ledger: [row("PED-4481", "Venda no cartão", "240,00", "10/04")],
  },
];
