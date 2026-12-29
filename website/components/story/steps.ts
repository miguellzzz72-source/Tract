export type Step = { name: string; title: string; body: string };

/** The sequence is real: each step consumes what the one before it produced. */
export const steps: Step[] = [
  {
    name: "Source",
    title: "Start with the file you already have.",
    body: "Upload CSV, TSV, JSON, OFX, XLSX or XLS, push records over HTTP, or let a connector pull from AbacatePay, Stripe, Mercado Pago, Pagar.me or Asaas.",
  },
  {
    name: "Ingest",
    title: "Every source becomes the same record.",
    body: "Local dates and decimal commas resolve to one shape. Amounts are stored as integers in minor units, never as floats. A row that cannot be read is reported, not guessed.",
  },
  {
    name: "Match",
    title: "Each pair shows its evidence.",
    body: "Amount, reference, date and description each add points to a score out of 100. Strong pairs match on their own. The rest wait for a person, marked review or ambiguous.",
  },
  {
    name: "Finding",
    title: "What is left over gets a name.",
    body: "The provider charged a fee that nobody booked. Tract opens a typed finding with a severity, an explanation and a next step.",
  },
  {
    name: "Adjustment",
    title: "The correction is drafted, never posted.",
    body: "Your rule names both accounts, a ceiling and who may approve. Tract prepares a balanced entry within those limits and stops there.",
  },
  {
    name: "Close",
    title: "The day closes once and stays closed.",
    body: "The snapshot freezes the totals, the findings and who signed: the name they declared and the API key that authenticated them. It refuses to close over an open high-severity finding.",
  },
];
