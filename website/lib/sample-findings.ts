/**
 * One line for each kind of finding. Invented, then run through `tract reconcile` with
 * default settings: kinds, severities, scores and the difference are its output. The three
 * paired lines score 93 (matched), 73 (review) and 75 (ambiguous). See DESIGN.md.
 */
export type Row = { date: string; ref: string; text: string; amount: string };

export type Kind = {
  kind: string;
  severity: "High" | "Medium" | "Low";
  title: string;
  body: string;
  statement: Row[];
  ledger: Row[];
};

const d14 = "14 Apr";

export const kinds: Kind[] = [
  {
    kind: "missing_in_ledger",
    severity: "High",
    title: "The provider moved money you never booked.",
    body: "A fee, a chargeback, a payout from another team.",
    statement: [{ date: d14, ref: "FEE-4468", text: "Chargeback fee", amount: "−37.80" }],
    ledger: [],
  },
  {
    kind: "orphan_in_ledger",
    severity: "High",
    title: "You booked money the provider never moved.",
    body: "The entry falls inside the statement period and no line mentions it.",
    statement: [],
    ledger: [{ date: d14, ref: "PED-4484", text: "Order captured", amount: "310.00" }],
  },
  {
    kind: "amount_mismatch",
    severity: "Medium",
    title: "Both sides know the order, not the amount.",
    body: "Here 2.90 is missing. Often it is a fee somebody still has to book.",
    statement: [{ date: d14, ref: "PED-4480", text: "Pix order", amount: "97.10" }],
    ledger: [{ date: d14, ref: "PED-4480", text: "Order captured", amount: "100.00" }],
  },
  {
    kind: "ambiguous_match",
    severity: "Medium",
    title: "Two entries explain one line equally well.",
    body: "Tract says it cannot tell them apart instead of picking one and looking certain.",
    statement: [{ date: d14, ref: "", text: "Pix received", amount: "59.90" }],
    ledger: [
      { date: d14, ref: "PED-4482", text: "Order captured", amount: "59.90" },
      { date: d14, ref: "PED-4483", text: "Order captured", amount: "59.90" },
    ],
  },
  {
    kind: "date_mismatch",
    severity: "Low",
    title: "The amount fits, four days apart.",
    body: "A late settlement, or a coincidence. The pair waits for a person.",
    statement: [{ date: d14, ref: "", text: "Bank credit", amount: "240.00" }],
    ledger: [{ date: "10 Apr", ref: "PED-4481", text: "Order captured", amount: "240.00" }],
  },
];
