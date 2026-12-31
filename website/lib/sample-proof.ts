/**
 * Two files with the same total and three errors that hide each other. Invented, then run
 * through `tract reconcile`: both sides add up to 2,081.50, five lines match, and what is left
 * is 180.10 registered and not received, 210.00 received and 29.90 paid that nobody noted.
 * If a line changes, run it again: the whole opening rests on the sum being the same.
 */
export type ProofRow = {
  id: string;
  date: string;
  text: string;
  /** What fits on a phone. */
  short: string;
  amount: string;
  /** Place in the file, by date. */
  from: number;
  /** Place once every line stands beside its pair. */
  to: number;
  odd?: boolean;
};

export const TOTAL = "2.081,50";
export const SLOTS = 8;

export const bank: ProofRow[] = [
  { id: "b1", date: "02/12", text: "Pix pedido 2041", short: "Pix 2041", amount: "184,90", from: 0, to: 0 },
  { id: "b2", date: "02/12", text: "Pix pedido 2042", short: "Pix 2042", amount: "96,00", from: 1, to: 1 },
  { id: "b3", date: "03/12", text: "Cartão pedido 2043", short: "Cartão 2043", amount: "312,50", from: 2, to: 2 },
  { id: "b4", date: "04/12", text: "Pix recebido", short: "Pix", amount: "210,00", from: 3, to: 5, odd: true },
  { id: "b5", date: "05/12", text: "Pix pedido 2045", short: "Pix 2045", amount: "58,70", from: 4, to: 3 },
  { id: "b6", date: "05/12", text: "Tarifa do banco", short: "Tarifa", amount: "−29,90", from: 5, to: 6, odd: true },
  { id: "b7", date: "06/12", text: "Pix pedido 2046", short: "Pix 2046", amount: "1.249,30", from: 6, to: 4 },
];

export const sales: ProofRow[] = [
  { id: "s1", date: "02/12", text: "Venda 2041", short: "2041", amount: "184,90", from: 0, to: 0 },
  { id: "s2", date: "02/12", text: "Venda 2042", short: "2042", amount: "96,00", from: 1, to: 1 },
  { id: "s3", date: "03/12", text: "Venda 2043", short: "2043", amount: "312,50", from: 2, to: 2 },
  { id: "s4", date: "04/12", text: "Venda 2044", short: "2044", amount: "180,10", from: 3, to: 7, odd: true },
  { id: "s5", date: "05/12", text: "Venda 2045", short: "2045", amount: "58,70", from: 4, to: 3 },
  { id: "s6", date: "06/12", text: "Venda 2046", short: "2046", amount: "1.249,30", from: 5, to: 4 },
];

export const beats = [
  { title: "O saldo bate.", text: "Os dois lados somam R$ 2.081,50. Quem olha só o total fecha o mês aqui." },
  { title: "Linha por linha.", text: "O Tract procura o par de cada uma pelo pedido, pelo valor e pela data. Cinco se encaixam." },
  {
    title: "O dinheiro não.",
    text: "Três ficaram sem par. Um Pix que ninguém explicou, menos uma tarifa, dá o valor exato da venda que não caiu.",
  },
] as const;
