import { day, ledger, type LedgerEntry, statement, type StatementLine } from "./sample-day";

/** What the opening scene says. The scene moves the same way in both languages. */
export type HeroText = {
  label: string;
  statement: Pick<StatementLine, "id" | "ref" | "text" | "amount" | "slot">[];
  ledger: LedgerEntry[];
  draftRef: string;
  strap: string;
  phases: { title: string; detail: string }[];
  note: string;
  play: string;
  pause: string;
  replay: string;
};

export const heroEn: HeroText = {
  label:
    "Seven provider statement lines are matched to six ledger entries. One chargeback fee of 37.80 has no ledger entry and is pulled out as a finding. After an approved adjustment the seven rows are strapped together as a closed day.",
  statement,
  ledger,
  draftRef: "ADJ",
  strap: `Closed ${day.iso}`,
  phases: [
    { title: "7 statement lines", detail: "against 6 ledger entries" },
    { title: "matched", detail: "on amount, reference, date and text" },
    { title: "1 finding", detail: "missing_in_ledger, −37.80" },
    { title: "Adjustment drafted", detail: "a person approves it" },
    { title: "Day closed", detail: "residual 0.00" },
  ],
  note: "Illustrative data, BRL",
  play: "Play animation",
  pause: "Pause animation",
  replay: "Replay animation",
};

const bank = [
  "Pix pedido 4471",
  "Pix pedido 4472",
  "Cartão pedido 4473",
  "Tarifa de estorno",
  "Repasse vendedor 0093",
  "Pix pedido 4475",
  "Cartão pedido 4476",
];

const sales = ["Venda 4471", "Venda 4473", "Venda 4472", "Repasse 0093", "Venda 4476", "Venda 4475"];

/** 1,284.90 as it is written in Brazil. */
const brl = (amount: string) => amount.replace(/[.,]/g, (c) => (c === "." ? "," : "."));

const local = <T extends { ref: string; text: string; amount: string }>(rows: T[], texts: string[]) =>
  rows.map((row, i) => ({ ...row, ref: row.ref.replace("FEE", "TAR").replace("PAY", "REP"), text: texts[i] ?? "", amount: brl(row.amount) }));

export const heroPt: HeroText = {
  label:
    "Sete linhas do extrato do banco encontram seis lançamentos da planilha de vendas. Uma tarifa de 37,80 não tem par e fica separada, em amarelo. Depois que uma pessoa aprova a correção, as sete linhas são presas juntas: o dia está fechado.",
  statement: local(statement, bank),
  ledger: local(ledger, sales),
  draftRef: "AJUSTE",
  strap: `Fechado ${day.raw}`,
  phases: [
    { title: "7 linhas no extrato", detail: "contra 6 da sua planilha" },
    { title: "conferidas", detail: "por valor, pedido, data e texto" },
    { title: "1 sem explicação", detail: "tarifa de 37,80 que ninguém anotou" },
    { title: "Correção preparada", detail: "uma pessoa aprova" },
    { title: "Dia fechado", detail: "diferença 0,00" },
  ],
  note: "Dados inventados, em reais",
  play: "Ver a animação",
  pause: "Pausar a animação",
  replay: "Ver de novo",
};
