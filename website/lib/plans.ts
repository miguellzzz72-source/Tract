/** Mirrors ../billing/plans.go. Amounts are integer cents, BRL. */
export type PlanId = "free" | "starter" | "pro" | "enterprise";
export type Billing = "monthly" | "yearly";

export type Plan = {
  id: PlanId;
  name: string;
  monthly: number | null;
  yearly: number | null;
  /** Statement lines included each month. null means unlimited. */
  lines: number | null;
  /** Price of one line above the included amount. null means the plan stops there. */
  extra: number | null;
  /** What the server holds back besides lines. null means no limit. */
  people: number | null;
  connections: number | null;
  transactions: number | null;
  historyDays: number | null;
  companyLogin: boolean;
  /** Monthly price of one more. null means the plan does not sell it. */
  extraPerson: number | null;
  extraConnection: number | null;
};

export const plans: Plan[] = [
  { id: "free", name: "Free", monthly: 0, yearly: null, lines: 300, extra: null,
    people: 2, connections: 1, transactions: 1000, historyDays: 30, companyLogin: false, extraPerson: null, extraConnection: null },
  { id: "starter", name: "Starter", monthly: 49700, yearly: 497000, lines: 5000, extra: 5,
    people: 5, connections: 3, transactions: 20000, historyDays: 365, companyLogin: false, extraPerson: 2900, extraConnection: 4900 },
  { id: "pro", name: "Pro", monthly: 149700, yearly: 1497000, lines: 50000, extra: 3,
    people: 15, connections: null, transactions: 100000, historyDays: 1825, companyLogin: true, extraPerson: 2900, extraConnection: null },
  { id: "enterprise", name: "Enterprise", monthly: null, yearly: null, lines: null, extra: null,
    people: null, connections: null, transactions: null, historyDays: null, companyLogin: true, extraPerson: null, extraConnection: null },
];

const whole = new Intl.NumberFormat("en-US", { style: "currency", currency: "BRL", maximumFractionDigits: 0 });
const exact = new Intl.NumberFormat("en-US", { style: "currency", currency: "BRL" });
const count = new Intl.NumberFormat("en-US");

export const money = (cents: number) => (cents % 100 === 0 ? whole : exact).format(cents / 100);
export const lines = (n: number) => count.format(n);

const wholePt = new Intl.NumberFormat("pt-BR", { style: "currency", currency: "BRL", maximumFractionDigits: 0 });
const exactPt = new Intl.NumberFormat("pt-BR", { style: "currency", currency: "BRL" });
const countPt = new Intl.NumberFormat("pt-BR");

export const moneyPt = (cents: number) => (cents % 100 === 0 ? wholePt : exactPt).format(cents / 100);
export const linesPt = (n: number) => countPt.format(n);

export type Estimate = { plan: Plan; base: number; extraLines: number; extra: number; total: number };

/** Cost of one month on a plan, or null when the plan cannot carry the volume or has no list price. */
export function estimate(plan: Plan, volume: number, billing: Billing): Estimate | null {
  if (plan.monthly === null || plan.lines === null) return null;
  const extraLines = Math.max(0, volume - plan.lines);
  if (extraLines > 0 && plan.extra === null) return null;
  const base = billing === "yearly" && plan.yearly !== null ? Math.round(plan.yearly / 12) : plan.monthly;
  const extra = extraLines * (plan.extra ?? 0);
  return { plan, base, extraLines, extra, total: base + extra };
}

export function cheapest(volume: number, billing: Billing): Estimate {
  const options = plans.map((p) => estimate(p, volume, billing)).filter((e) => e !== null);
  return options.reduce((a, b) => (b.total < a.total ? b : a));
}
