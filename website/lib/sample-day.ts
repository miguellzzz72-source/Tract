/**
 * One illustrative day. The numbers are invented; the scores, signal points and finding
 * text are what `tract reconcile` returns for exactly these lines (see DESIGN.md).
 */
export type StatementLine = {
  id: string;
  ref: string;
  text: string;
  /** As it arrives in the file. */
  rawAmount: string;
  amount: string;
  /** Row this line lands on, in ledger order. */
  slot: number;
};

export const day = { iso: "2026-04-14", raw: "14/04/2026", label: "14 April 2026", currency: "BRL" };

export const statement: StatementLine[] = [
  { id: "tx_01", ref: "PED-4471", text: "Pix order 4471", rawAmount: "1.284,90", amount: "1,284.90", slot: 0 },
  { id: "tx_02", ref: "PED-4472", text: "Pix order 4472", rawAmount: "342,00", amount: "342.00", slot: 2 },
  { id: "tx_03", ref: "PED-4473", text: "Card order 4473", rawAmount: "89,90", amount: "89.90", slot: 1 },
  { id: "tx_04", ref: "FEE-4468", text: "Chargeback fee 4468", rawAmount: "-37,80", amount: "−37.80", slot: 3 },
  { id: "tx_05", ref: "PAY-0093", text: "Payout seller 0093", rawAmount: "-1.900,00", amount: "−1,900.00", slot: 4 },
  { id: "tx_06", ref: "PED-4475", text: "Pix order 4475", rawAmount: "2.150,00", amount: "2,150.00", slot: 6 },
  { id: "tx_07", ref: "PED-4476", text: "Card order 4476", rawAmount: "475,50", amount: "475.50", slot: 5 },
];

/** The line nobody booked. */
export const ODD = 3;

export type LedgerEntry = { ref: string; text: string; amount: string; slot: number };

export const ledger: LedgerEntry[] = [
  { ref: "PED-4471", text: "Order 4471 captured", amount: "1,284.90", slot: 0 },
  { ref: "PED-4473", text: "Order 4473 captured", amount: "89.90", slot: 1 },
  { ref: "PED-4472", text: "Order 4472 captured", amount: "342.00", slot: 2 },
  { ref: "PAY-0093", text: "Payout to seller 0093", amount: "−1,900.00", slot: 4 },
  { ref: "PED-4476", text: "Order 4476 captured", amount: "475.50", slot: 5 },
  { ref: "PED-4475", text: "Order 4475 captured", amount: "2,150.00", slot: 6 },
];

/** Evidence for PED-4473. `max` is the most each signal can award. */
export const evidence = {
  ref: "PED-4473",
  score: 97,
  signals: [
    { name: "Amount", points: 60, max: 60, detail: "89.90 matches exactly" },
    { name: "Reference", points: 20, max: 20, detail: "PED-4473 matches" },
    { name: "Date", points: 14, max: 15, detail: "24h apart" },
    { name: "Description", points: 3, max: 5, detail: "shares 4473, order" },
  ],
};

export const finding = {
  kind: "missing_in_ledger",
  explanation:
    "Statement line “FEE-4468” of −37.80 on 2026-04-14 has no ledger transaction inside the matching window.",
  suggestion: "Post the missing entry, or widen the window if the ledger date is outside it.",
};

export const draft = {
  lines: [
    { account: "psp_balance", amount: "−37.80" },
    { account: "chargeback_fees", amount: "37.80" },
  ],
  ceiling: "50.00",
  approver: "Marina Duarte",
};

export const close = {
  totals: [
    { label: "Statement", amount: "2,404.50" },
    { label: "Ledger", amount: "2,442.30" },
    { label: "Difference", amount: "−37.80" },
    { label: "Adjustments", amount: "−37.80" },
  ],
  residual: "0.00",
  closedBy: "Marina Duarte",
  closedByKey: "finance-ops",
};
