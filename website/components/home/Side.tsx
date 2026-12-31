import { order } from "@/lib/order";
import type { Row } from "@/lib/sample-findings";
import styles from "./Problem.module.css";

type Props = {
  /** null keeps the place of a row that only the other side has. */
  rows: (Row | null)[];
  side: "statement" | "ledger";
  /** Said before the rows to who cannot see which side they are on. */
  label: string;
  /** Said when the side has no row. Without it an empty side stays empty. */
  none?: string;
  /** Rows that reconcile carry no flag. */
  plain?: boolean;
};

/** One side of a comparison: paper is the statement, graphite is the ledger. */
export function Side({ rows, side, label, none, plain }: Props) {
  /* Each side comes from its own edge, so the two records meet in the middle. */
  const move = side === "statement" ? "left" : "right";
  return (
    <div className={`${styles.side} ${styles[side]} num`} data-plain={plain || undefined}>
      <span className="sr">{label}: </span>
      {rows.length === 0 && none && (
        <p className={styles.none} data-move={move} style={order(0, 420)}>
          {none}
        </p>
      )}
      {rows.map((r, i) =>
        r ? (
          <p key={i} className={styles.strip} data-move={move} style={order(i, 180)}>
            <span>{r.date}</span>
            <b>{r.ref || r.text}</b>
            <span className={styles.text}>{r.ref ? r.text : ""}</span>
            <b className={styles.amount}>{r.amount}</b>
          </p>
        ) : (
          <p key={i} className={styles.none} data-move={move} style={order(i, 180)}>
            {none}
          </p>
        ),
      )}
    </div>
  );
}
