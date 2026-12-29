import type { ReactNode } from "react";
import { Mark } from "@/components/brand/Mark";
import { day, ledger, ODD, statement } from "@/lib/sample-day";
import { ClosePanel, DraftPanel, EvidencePanel, FindingPanel } from "./Panels";
import styles from "./StoryFigures.module.css";

type Entry = { ref: string; text: string; amount: string };

function Strip({ entry, tone, children }: { entry?: Entry; tone: "paper" | "ledger" | "slot"; children?: ReactNode }) {
  return (
    <div className={`${styles.strip} ${styles[tone]} num`}>
      {entry && (
        <>
          <b>{entry.ref}</b>
          <span>{entry.text}</span>
          <b>{entry.amount}</b>
        </>
      )}
      {children}
    </div>
  );
}

const pairLine = statement[2];
const pairEntry = ledger[1];
const oddLine = statement[ODD];
const first = statement[0];

function SourceFigure() {
  return (
    <div className={styles.file}>
      <p>statement-{day.iso}.csv</p>
      <pre>
        {statement.map((l) => (
          <span key={l.id}>
            {day.raw};{l.ref};{l.text};{l.rawAmount}
            {"\n"}
          </span>
        ))}
      </pre>
    </div>
  );
}

function IngestFigure() {
  const fields = [
    ["occurred_at", day.raw, day.iso],
    ["reference", first?.ref, first?.ref],
    ["amount", first?.rawAmount, "1284.90"],
    ["amount_minor", first?.rawAmount, "128490"],
  ];
  return (
    <table className={styles.record}>
      <thead>
        <tr>
          <th scope="col">Field</th>
          <th scope="col">In the file</th>
          <th scope="col">In Tract</th>
        </tr>
      </thead>
      <tbody>
        {fields.map(([name, raw, clean]) => (
          <tr key={name}>
            <th scope="row">
              <code>{name}</code>
            </th>
            <td>
              <code>{raw}</code>
            </td>
            <td>
              <code>{clean}</code>
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function MatchFigure() {
  return (
    <>
      <div className={styles.pair}>
        <Strip tone="paper" entry={pairLine} />
        <Strip tone="ledger" entry={pairEntry} />
      </div>
      <EvidencePanel />
    </>
  );
}

function FindingFigure() {
  return (
    <>
      <div className={`${styles.pair} ${styles.odd}`}>
        <Strip tone="paper" entry={oddLine} />
        <Strip tone="slot">No ledger entry</Strip>
      </div>
      <FindingPanel />
    </>
  );
}

function AdjustmentFigure() {
  return (
    <>
      <div className={`${styles.pair} ${styles.drafted}`}>
        <Strip tone="paper" entry={oddLine} />
        <Strip tone="ledger" entry={oddLine && { ...oddLine, ref: "ADJ" }} />
      </div>
      <DraftPanel />
    </>
  );
}

function CloseFigure() {
  return (
    <>
      <div className={styles.bundle}>
        {statement.map((l) => (
          <Strip key={l.id} tone="paper" entry={{ ...l, text: "" }} />
        ))}
        <span className={styles.strap}>
          <Mark />
        </span>
      </div>
      <ClosePanel />
    </>
  );
}

const figures = [SourceFigure, IngestFigure, MatchFigure, FindingFigure, AdjustmentFigure, CloseFigure];

/** The stacked telling: phones, tablets, reduced motion and no JavaScript. */
export function StoryFigure({ index }: { index: number }) {
  const Figure = figures[index];
  return (
    <div className={styles.figure} data-figure>
      {Figure && <Figure />}
    </div>
  );
}
