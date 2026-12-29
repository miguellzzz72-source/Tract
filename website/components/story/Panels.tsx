import { close, day, draft, evidence, finding } from "@/lib/sample-day";
import styles from "./Panels.module.css";

/* Shared by the pinned stage and by the stacked figures. Sized in em from --panel. */

export function EvidencePanel() {
  return (
    <div className={`${styles.panel} ${styles.split}`}>
      <p className={styles.score}>
        <b className="num">{evidence.score}</b>
        <span>of 100, matched</span>
      </p>
      <ul className={styles.signals}>
        {evidence.signals.map((s) => (
          <li key={s.name}>
            <span className={styles.name}>{s.name}</span>
            <span className={styles.track} style={{ width: `${(s.max / 60) * 100}%` }}>
              <span className={styles.fill} style={{ width: `${(s.points / s.max) * 100}%` }} data-fill />
            </span>
            <span className={`${styles.points} num`}>{s.points}</span>
            <span className={`${styles.detail} num`}>{s.detail}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}

export function FindingPanel() {
  const [before, after] = finding.explanation.split(day.iso);
  return (
    <div className={`${styles.panel} ${styles.split}`}>
      <p className={styles.kind}>
        <code>{finding.kind}</code>
        <span>High severity</span>
      </p>
      <div className={styles.explain}>
        <p>
          {before}
          <span className={styles.date}>{day.iso}</span>
          {after}
        </p>
        <p>{finding.suggestion}</p>
      </div>
    </div>
  );
}

export function DraftPanel() {
  return (
    <div className={`${styles.panel} ${styles.split}`}>
      <p className={styles.status}>
        <b>Approved by {draft.approver}</b>
        <span>Within the rule’s ceiling of {draft.ceiling}. Posting it stays a separate step.</span>
      </p>
      <table className={`${styles.entry} num`}>
        <thead>
          <tr>
            <th scope="col">Account</th>
            <th scope="col">Amount</th>
          </tr>
        </thead>
        <tbody>
          {draft.lines.map((l) => (
            <tr key={l.account}>
              <td>
                <code>{l.account}</code>
              </td>
              <td>{l.amount}</td>
            </tr>
          ))}
        </tbody>
        <tfoot>
          <tr>
            <td>Sum</td>
            <td>0.00</td>
          </tr>
        </tfoot>
      </table>
    </div>
  );
}

export function ClosePanel() {
  return (
    <div className={`${styles.panel} ${styles.close}`}>
      <dl className={`${styles.totals} num`}>
        {close.totals.map((t) => (
          <div key={t.label}>
            <dt>{t.label}</dt>
            <dd>{t.amount}</dd>
          </div>
        ))}
        <div className={styles.residual}>
          <dt>Residual</dt>
          <dd>{close.residual}</dd>
        </div>
      </dl>
      <p className={styles.signed}>
        Closed by {close.closedBy}, authenticated with key <code>{close.closedByKey}</code>
      </p>
    </div>
  );
}
