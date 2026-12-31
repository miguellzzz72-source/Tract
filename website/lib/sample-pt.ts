import type { Row } from "./sample-findings";

/** Invented lines in the words a shop uses. The kinds are the ones in sample-findings.ts. */
const d14 = "14/04";

const row = (ref: string, text: string, amount: string, date = d14): Row => ({ date, ref, text, amount });

export type Found = {
  /** On the list. */
  name: string;
  title: string;
  why: string;
  next: string;
  statement: Row[];
  ledger: Row[];
};

export const found: Found[] = [
  {
    name: "Saiu e ninguém anotou",
    title: "Saiu dinheiro e ninguém anotou.",
    why: "O banco cobrou 37,80 e não há nada parecido nas suas vendas ou despesas daquele dia.",
    next: "Lance a tarifa. Se ela não estava no contrato, você já tem a linha para reclamar.",
    statement: [row("TAR-4468", "Tarifa de estorno", "−37,80")],
    ledger: [],
  },
  {
    name: "Vendeu e não caiu",
    title: "A venda está na planilha, mas não caiu.",
    why: "O pedido 4484 é de dentro do período do extrato, e nenhuma linha do banco fala dele.",
    next: "Procure o pedido no meio de pagamento. Pode ter sido recusado, estornado ou nunca pago.",
    statement: [],
    ledger: [row("PED-4484", "Venda no Pix", "310,00")],
  },
  {
    name: "Caiu com outro valor",
    title: "O pedido caiu com outro valor.",
    why: "O pedido 4480 aparece dos dois lados, com 2,90 a menos no banco.",
    next: "Quase sempre é uma taxa que ninguém lançou. Confira com a tabela que você contratou.",
    statement: [row("PED-4480", "Pix recebido", "97,10")],
    ledger: [row("PED-4480", "Venda no Pix", "100,00")],
  },
  {
    name: "Duas vendas, um Pix",
    title: "Duas vendas servem para o mesmo Pix.",
    why: "O Pix veio sem o número do pedido, e duas vendas têm o mesmo valor no mesmo dia.",
    next: "Você escolhe. O Tract diz que não dá para saber, em vez de escolher uma e parecer certo.",
    statement: [row("", "Pix recebido", "59,90")],
    ledger: [row("PED-4482", "Venda no Pix", "59,90"), row("PED-4483", "Venda no Pix", "59,90")],
  },
  {
    name: "Caiu dias depois",
    title: "O valor é igual, quatro dias depois.",
    why: "Os 240,00 batem, mas a venda é do dia 10 e o crédito é do dia 14.",
    next: "Confirme se é um repasse atrasado ou só coincidência. O par espera por você.",
    statement: [row("", "Crédito em conta", "240,00")],
    ledger: [row("PED-4481", "Venda no cartão", "240,00", "10/04")],
  },
];
