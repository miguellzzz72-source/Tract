"use client";

import { type CSSProperties } from "react";
import { cheapest, estimate, lines, money, plans, type Billing, type Estimate } from "@/lib/plans";
import { useQuery } from "@/lib/query";
import styles from "./Estimator.module.css";

const MIN = 100;
const MAX = 200000;
const STEPS = 200;

/* The slider is logarithmic, so 300 and 50,000 are both easy to reach. */
const toVolume = (step: number) => {
  const raw = MIN * (MAX / MIN) ** (step / STEPS);
  const unit = 10 ** Math.max(1, Math.floor(Math.log10(raw)) - 1);
  return Math.round(raw / unit) * unit;
};
const toStep = (volume: number) =>
  Math.round((STEPS * Math.log(Math.max(volume, MIN) / MIN)) / Math.log(MAX / MIN));

/** What the calculator says. It works the same in both languages. */
export type EstimatorText = {
  title: string;
  label: string;
  slider: string;
  hint: string;
  verdict: (e: Estimate) => string;
  after: (e: Estimate) => string;
  onRequest: string;
  stops: (included: string) => string;
  note: (billing: Billing) => string;
  money: (cents: number) => string;
  lines: (n: number) => string;
  /** What the field says before anybody touches it. */
  start: string;
};

const english: EstimatorText = {
  title: "Estimate your month",
  label: "Statement lines per month",
  slider: "Statement lines per month, slider",
  hint: "Count every line in your provider statements. A sale and its fee are usually two.",
  verdict: (e) => `${e.plan.name} costs the least`,
  after: (e) =>
    `${e.total === 0 ? "" : "a month. "}${
      e.extraLines > 0
        ? `${money(e.base)} and ${lines(e.extraLines)} extra lines at ${money(e.plan.extra ?? 0)}`
        : `${lines(e.plan.lines ?? 0)} lines included${e.plan.id === "free" ? ". Ask first if it is for production" : ""}`
    }.`,
  onRequest: "On request",
  stops: (included) => `Stops at ${included}`,
  note: (billing) =>
    `Computed from the list prices above${billing === "yearly" ? ", with the yearly price spread over 12 months" : ""}. It is an estimate, not a quote.`,
  money,
  lines,
  start: "12000",
};

export function Estimator({ billing, text: say = english }: { billing: Billing; text?: EstimatorText }) {
  const [text, setText] = useQuery("lines", say.start);
  const volume = Math.min(Number(text.replace(/\D/g, "")) || 0, 99999999);
  const best = cheapest(volume, billing);
  const options = plans.map((plan) => ({ plan, cost: estimate(plan, volume, billing) }));
  const top = Math.max(1, ...options.map((o) => o.cost?.total ?? 0));

  return (
    <section className={styles.box} data-ground="carbon" aria-labelledby="estimate-title">
      <div className={styles.input}>
        <h3 id="estimate-title">{say.title}</h3>
        <label htmlFor="volume">{say.label}</label>
        <input
          id="volume"
          name="volume"
          className={`${styles.number} num`}
          type="text"
          inputMode="numeric"
          autoComplete="off"
          value={text === "" ? "" : say.lines(volume)}
          onChange={(e) => setText(e.target.value.replace(/\D/g, "").slice(0, 8))}
        />
        <input
          className={styles.range}
          type="range"
          min={0}
          max={STEPS}
          value={Math.min(STEPS, toStep(volume))}
          aria-label={say.slider}
          aria-valuetext={say.lines(volume)}
          onChange={(e) => setText(String(toVolume(Number(e.target.value))))}
        />
        <p className={styles.hint}>
          {say.hint}
        </p>
      </div>

      <div className={styles.result}>
        <output htmlFor="volume" className={styles.best}>
          <span>{say.verdict(best)}</span>
          <b>{say.money(best.total)}</b>
          <span>{say.after(best)}</span>
        </output>
        <ul className="num">
          {options.map(({ plan, cost }) => (
            <li key={plan.id} data-best={plan.id === best.plan.id || undefined}>
              <span className={styles.name}>{plan.name}</span>
              <span className={styles.track}>
                {cost && <span style={{ "--w": cost.total / top } as CSSProperties} />}
              </span>
              <span className={styles.cost}>
                {cost ? say.money(cost.total) : plan.lines === null ? say.onRequest : say.stops(say.lines(plan.lines ?? 0))}
              </span>
            </li>
          ))}
        </ul>
        <p className={styles.hint}>
          {say.note(billing)}
        </p>
      </div>
    </section>
  );
}
