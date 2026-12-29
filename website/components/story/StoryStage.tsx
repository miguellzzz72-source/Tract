import type { CSSProperties } from "react";
import { Mark } from "@/components/brand/Mark";
import { day, ledger, ODD, statement } from "@/lib/sample-day";
import { ClosePanel, DraftPanel, EvidencePanel, FindingPanel } from "./Panels";
import styles from "./StoryStage.module.css";

type Vars = CSSProperties & Record<`--${string}`, number>;

export const ROW = 44;
const HEAD = 44;

/** Which statement row a ledger entry belongs beside. */
export const partnerOf = (k: number) => statement.findIndex((l) => l.slot === ledger[k]?.slot);

export const rowCentre = (row: number) => HEAD + row * ROW + ROW / 2;

const at = (row: number): Vars => ({ "--y": row * ROW });

/** The pinned, scrubbed scene for wide screens. Decorative: the step text carries the content. */
export function StoryStage() {
  const odd = statement[ODD];

  return (
    <div className={styles.stage} aria-hidden="true">
      <pre className={`${styles.file} ${styles.ofx}`} data-file>
        {`<STMTTRN>
<TRNTYPE>CREDIT
<DTPOSTED>20260414
<TRNAMT>1284.90
<FITID>tx_01
<MEMO>Pix order 4471
</STMTTRN>
<STMTTRN>
<TRNTYPE>CREDIT`}
      </pre>
      <pre className={`${styles.file} ${styles.json}`} data-file>
        {`{
 "reference":
  "PED-4471",
 "amount":
  "1284.90",
 "date":
  "2026-04-14"
}`}
      </pre>

      <div className={`${styles.sheet} ${styles.statement}`} data-statement>
        <div className={styles.head}>
          <span className={styles.raw}>statement-{day.iso}.csv</span>
          <span className={styles.clean}>
            <b>Statement</b> {day.label}
            <em>{day.currency}, precision 100</em>
          </span>
        </div>
        {statement.map((l, i) => (
          <div key={l.id} className={styles.row} style={at(i)} data-row={i}>
            <code className={styles.raw}>
              {day.raw};{l.ref};{l.text};{l.rawAmount}
            </code>
            <span className={`${styles.clean} num`}>
              <span>{day.iso}</span>
              <b>{l.ref}</b>
              <span>{l.text}</span>
              <b>{l.amount}</b>
            </span>
          </div>
        ))}
      </div>

      <div className={`${styles.sheet} ${styles.ledger}`} data-ledger-sheet>
        <div className={styles.head}>
          <span>
            <b>Ledger</b> {day.currency}
          </span>
        </div>
        {ledger.map((l, k) => (
          <div key={l.ref} className={styles.row} style={at(k)} data-entry={k}>
            <span className={`${styles.cells} num`}>
              <b>{l.ref}</b>
              <span>{l.text}</span>
              <b>{l.amount}</b>
            </span>
          </div>
        ))}
        <div className={`${styles.row} ${styles.empty}`} style={at(ODD)} data-empty />
        <div className={`${styles.row} ${styles.adjust}`} style={at(ODD)} data-adjust>
          <span className={`${styles.cells} num`}>
            <b>ADJ</b>
            <span>{odd?.text}</span>
            <b>{odd?.amount}</b>
          </span>
        </div>
      </div>

      <svg className={styles.links} viewBox={`0 0 80 ${HEAD + 7 * ROW}`}>
        {ledger.map((l, k) => (
          <line key={l.ref} x1="0" y1={rowCentre(partnerOf(k))} x2="80" y2={rowCentre(k)} pathLength={1} data-link={k} />
        ))}
        <line x1="0" y1={rowCentre(ODD)} x2="80" y2={rowCentre(ODD)} pathLength={1} data-link-adjust />
      </svg>

      <span className={styles.strap} data-strap>
        <Mark />
      </span>

      <div className={styles.panel} data-panel="match">
        <EvidencePanel />
      </div>
      <div className={styles.panel} data-panel="finding">
        <FindingPanel />
      </div>
      <div className={styles.panel} data-panel="draft">
        <DraftPanel />
      </div>
      <div className={styles.panel} data-panel="close">
        <ClosePanel />
      </div>
    </div>
  );
}
