import { day, ledger, type LedgerEntry, statement, type StatementLine } from "./sample-day";

/** What the opening scene of the English home says. */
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
