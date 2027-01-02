"use client";

import { Enter } from "@/components/motion/Enter";
import { TextLink } from "@/components/ui/Button";
import { lines, money, plans, type Billing, type Plan } from "@/lib/plans";
import { order } from "@/lib/order";
import { useQuery } from "@/lib/query";
import { mailto } from "@/site.config";
import { Estimator } from "./Estimator";
import styles from "./Plans.module.css";

const periods: { value: Billing; label: string }[] = [
  { value: "monthly", label: "Monthly" },
  { value: "yearly", label: "Yearly" },
];

function Price({ plan, billing }: { plan: Plan; billing: Billing }) {
  if (plan.monthly === null) return <b>On request</b>;
  if (plan.yearly === null) return <b>{money(plan.monthly)}</b>;
  const yearly = billing === "yearly";
  return (
    <>
      <b key={billing}>{money(yearly ? plan.yearly : plan.monthly)}</b>
      <span>
        {yearly ? `a year, or ${money(plan.monthly)} a month` : `a month, or ${money(plan.yearly)} a year`}
      </span>
    </>
  );
}

export function Plans() {
  const [period, setPeriod] = useQuery("billing", "monthly");
  const billing: Billing = period === "yearly" ? "yearly" : "monthly";

  return (
    <>
      <div className={styles.head}>
        <Enter as="h2" id="plans-title" data-move="write">
          Four plans, one meter.
        </Enter>
        <div>
          <fieldset className={styles.toggle}>
            <legend className="sr">Billing period</legend>
            {periods.map((p) => (
              <label key={p.value}>
                <input
                  type="radio"
                  name="billing"
                  value={p.value}
                  checked={billing === p.value}
                  onChange={() => setPeriod(p.value)}
                />
                <span>{p.label}</span>
              </label>
            ))}
          </fieldset>
          <p className={styles.saving}>A year costs ten months.</p>
        </div>
      </div>

      <Enter as="ul" className={`${styles.plans} num`}>
        {plans.map((p, i) => (
          <li key={p.id} data-move="row" style={order(i)}>
            <h3>{p.name}</h3>
            <p className={styles.price}>
              <Price plan={p} billing={billing} />
            </p>
            <dl>
              <div>
                <dt>Lines each month</dt>
                <dd>{p.lines === null ? "Unlimited" : lines(p.lines)}</dd>
              </div>
              <div>
                <dt>Extra line</dt>
                <dd>{p.extra !== null ? money(p.extra) : p.lines === null ? "No charge" : "Stops at the limit"}</dd>
              </div>
            </dl>
            <p className={styles.ask}>
              <TextLink href={mailto(`Tract ${p.name} plan`)}>Ask about {p.name}</TextLink>
            </p>
          </li>
        ))}
      </Enter>
      <p className={styles.terms}>
        These are the prices in Brazil, in reais. Anywhere else the meter is the same and the price is agreed by email, in
        your currency. A line is one unique statement line that Tract accepts; sending the same file twice
        counts once.
      </p>

      <Estimator billing={billing} />
    </>
  );
}
