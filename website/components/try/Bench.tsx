"use client";

import { useEffect, useRef, useState } from "react";
import { Press } from "@/components/ui/Button";
import { Container } from "@/components/ui/Section";
import styles from "./Bench.module.css";
import { type DateOrder, loadEngine, type Outcome, reconcile } from "./engine";
import { peek } from "./peek";
import { Report } from "./Report";
import { type Picked, Side } from "./Side";

const SAMPLE = { statement: "sample-statement.csv", ledger: "sample-ledger.csv" } as const;
const CURRENCIES = ["USD", "EUR", "GBP", "BRL", "CAD", "AUD", "MXN", "INR", "ZAR", "NGN"];
const ORDERS: { value: DateOrder; label: string }[] = [
  { value: "auto", label: "Find out from the file" },
  { value: "mdy", label: "Month first (01/31)" },
  { value: "dmy", label: "Day first (31/01)" },
];

type SideName = keyof typeof SAMPLE;
type Files = Record<SideName, Picked | null>;
type Done = Extract<Outcome, { ok: true }>;

const pick = async (file: File): Promise<Picked> => ({ file, peek: await peek(file) });

async function sample(name: string) {
  const response = await fetch(`/try/${name}`);
  if (!response.ok) throw new Error("sample");
  return new File([await response.blob()], name);
}

/** Two frames, so "Reconciling" is on screen before the engine takes the thread. */
const painted = () => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done())));

export function Bench() {
  const [files, setFiles] = useState<Files>({ statement: null, ledger: null });
  const [missing, setMissing] = useState<SideName | null>(null);
  const [status, setStatus] = useState("");
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState<Done | null>(null);
  const statement = useRef<HTMLInputElement>(null);
  const ledger = useRef<HTMLInputElement>(null);
  const dates = useRef<HTMLSelectElement>(null);
  const inputs = { statement, ledger };
  const [currency, setCurrency] = useState("USD");
  const [order, setOrder] = useState<DateOrder>("auto");

  /* The engine is a few megabytes. Fetching it now means the first click does not wait. */
  useEffect(() => {
    loadEngine().catch(() => undefined);
  }, []);

  /* A link can open the page with the sample already reconciled: /try/?sample */
  const started = useRef(false);
  useEffect(() => {
    if (started.current || !new URLSearchParams(location.search).has("sample")) return;
    started.current = true;
    void runSample();
  });

  async function choose(side: SideName, file: File) {
    const picked = await pick(file);
    setFiles((now) => ({ ...now, [side]: picked }));
    setMissing(null);
    setStatus("");
    setDone(null);
  }

  async function run(pair: Files, options = { currency, dates: order }) {
    if (!pair.statement || !pair.ledger) {
      const side = pair.statement ? "ledger" : "statement";
      setMissing(side);
      setStatus(`Choose the ${side} file first.`);
      inputs[side].current?.focus();
      return;
    }
    setBusy(true);
    setDone(null);
    setStatus("Reconciling…");
    await painted();
    try {
      const outcome = await reconcile(pair.statement.file, pair.ledger.file, options);
      setStatus(outcome.ok ? "" : outcome.error);
      if (outcome.ok) setDone(outcome);
      else if (outcome.code === "date_order") dates.current?.focus();
    } catch {
      setStatus("The engine did not load. Check your connection and try again.");
    } finally {
      setBusy(false);
    }
  }

  async function runSample() {
    setBusy(true);
    setMissing(null);
    try {
      const [a, b] = await Promise.all([sample(SAMPLE.statement).then(pick), sample(SAMPLE.ledger).then(pick)]);
      const pair = { statement: a, ledger: b };
      setFiles(pair);
      setCurrency("USD");
      setOrder("auto");
      await run(pair, { currency: "USD", dates: "auto" });
    } catch {
      setStatus("The sample files did not load. Check your connection and try again.");
      setBusy(false);
    }
  }

  function clear() {
    setDone(null);
    setFiles({ statement: null, ledger: null });
    statement.current?.focus();
  }

  return (
    <>
      <section className={styles.bench} data-ground="black" aria-labelledby="try-title">
        <Container>
          <h1 id="try-title">Reconcile two files here.</h1>
          <p className={styles.lead}>
            The matching engine runs in this tab, so your files are never uploaded. Each one needs a date and an amount.
            A reference both sides share, such as the order or the payment id, makes the match certain.
          </p>

          <div className={styles.sides} data-busy={busy || undefined}>
            <Side
              ground="paper"
              title="Statement"
              text="What the bank or the provider says moved."
              picked={files.statement}
              missing={missing === "statement"}
              input={statement}
              onPick={(file) => void choose("statement", file)}
            />
            <Side
              ground="carbon"
              title="Ledger"
              text="What your system, or your AI agent, says it did."
              picked={files.ledger}
              missing={missing === "ledger"}
              input={ledger}
              onPick={(file) => void choose("ledger", file)}
            />
          </div>

          <div className={styles.options}>
            <label>
              <span>Currency</span>
              <select value={currency} onChange={(e) => setCurrency(e.target.value)}>
                {CURRENCIES.map((c) => (
                  <option key={c}>{c}</option>
                ))}
              </select>
            </label>
            <label>
              <span>Dates with slashes</span>
              <select ref={dates} value={order} onChange={(e) => setOrder(e.target.value as DateOrder)}>
                {ORDERS.map((o) => (
                  <option key={o.value} value={o.value}>
                    {o.label}
                  </option>
                ))}
              </select>
            </label>
          </div>

          <div className={styles.actions}>
            <Press onClick={() => void run(files)} disabled={busy}>
              Reconcile
            </Press>
            <Press variant="outline" onClick={() => void runSample()} disabled={busy}>
              Use sample files
            </Press>
            <p role="status">{status}</p>
          </div>
          <p className={styles.formats}>
            CSV, TSV, JSON, OFX, XLSX and XLS, up to 32 MB. Release reports from Mercado Pago and statements from
            Pagar.me are read as they come.
          </p>
          <noscript>
            <p className={styles.formats}>This page needs JavaScript. The command line tool does the same check.</p>
          </noscript>
        </Container>
      </section>

      {done && <Report html={done.html} summary={done.summary} onClear={clear} />}
    </>
  );
}
