"use client";

import { type ReactNode, useState } from "react";
import { type Point, Wire } from "@/components/diagram/Wire";
import { Enter } from "@/components/motion/Enter";
import { Tabs } from "@/components/ui/Tabs";
import { order } from "@/lib/order";
import styles from "./ProviderFlow.module.css";
import { FEE, PAYMENT, type Provider, providers, SCORE } from "./providers";

/** From the middle of a name's row, over a shared rail, to the top of the panel. */
const lane = (i: number): Point[] => {
  const y = ((i + 0.5) / providers.length) * 100;
  const out = 50 / providers.length;
  return i === 0 ? [[8, y], [100, y]] : [[8, y], [54, y], [54, out], [100, out]];
};

function Lanes({ active }: { active: number }) {
  return (
    <div className={styles.lanes} aria-hidden="true">
      {providers.map((p, i) => (
        <Wire key={p.name} points={lane(i)} arrow={i === 0} />
      ))}
      <div key={active} className={styles.live}>
        <Wire points={lane(active)} strong />
      </div>
    </div>
  );
}

function Row({ tone, at, children }: { tone: "paper" | "ledger" | "none"; at: number; children: ReactNode }) {
  return (
    <p className={styles[tone]} data-move={tone === "paper" ? "left" : "right"} style={order(0, at)}>
      {children}
    </p>
  );
}

/** One provider's day: what it sends, the two records it becomes, and what they meet in the ledger. */
function Panel({ p }: { p: Provider }) {
  return (
    <div className={styles.panel}>
      <h3 className={styles.name} translate="no">
        {p.name}
      </h3>
      <div className={styles.sent}>
        <div className={styles.words}>
          <p className={styles.reads}>{p.reads}</p>
          <p>{p.text}</p>
          <p>{p.terms}</p>
        </div>
        <div className={styles.raw} data-ground="carbon" data-move="open" style={order(0, 260)}>
          <pre tabIndex={0} role="region" aria-label={`What ${p.name} sends, shortened`} translate="no">
            <code>{p.raw}</code>
          </pre>
        </div>
      </div>

      <div className={`${styles.meet} num`}>
        <p className={styles.side}>Records in Tract</p>
        <p className={`${styles.side} ${styles.sideLedger}`}>Your ledger</p>

        <Row tone="paper" at={620}>
          <b>{p.reference}</b> <span>{p.payment}</span> <b>{PAYMENT}</b>
        </Row>
        <Row tone="ledger" at={1000}>
          <b>{p.reference}</b> <span>Order 4473 captured</span> <b>{PAYMENT}</b>
        </Row>
        <p className={styles.verdict} data-move="write" style={order(0, 1350)}>
          Matched, score {SCORE}
        </p>

        <Row tone="paper" at={720}>
          <i className={styles.flag} aria-hidden="true" />
          <b>{p.reference}</b> <span>{p.fee}</span> <b>{FEE}</b>
        </Row>
        <Row tone="none" at={1100}>
          Nothing in the ledger
        </Row>
        <p className={styles.verdict} data-move="write" style={order(0, 1750)}>
          Finding, <code>missing_in_ledger</code>
        </p>
      </div>
    </div>
  );
}

/** Five formats in, one kind of record out, compared with the ledger. */
export function ProviderFlow() {
  const [active, setActive] = useState(0);
  return (
    <Enter as="figure">
      <Tabs
        label="Providers"
        layout="names"
        onChange={setActive}
        figure={<Lanes active={active} />}
        tabs={providers.map((p) => ({ name: p.name, content: <Panel p={p} /> }))}
      />
      <figcaption className={styles.caption}>
        Illustrative data, BRL: the same sale and fee in each format. The records, the score and the finding are what
        the engine returns for them. The ledger side is Tract’s own ledger or the entries you import from your ERP. It is
        read and compared. Nothing from a provider is posted to it.
      </figcaption>
    </Enter>
  );
}
