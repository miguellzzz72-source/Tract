"use client";

import { type CSSProperties, useState } from "react";
import { Enter } from "@/components/motion/Enter";
import type { ChainRow } from "@/lib/chain";
import { order } from "@/lib/order";
import styles from "./Chain.module.css";
import shared from "./Shared.module.css";

const TARGET = 3;
const short = (hash: string) => `${hash.slice(0, 8)}…${hash.slice(-5)}`;

/** Five sealed entries and the verifier's verdict. The strings are what the CLI prints. */
export function Chain({ rows }: { rows: ChainRow[] }) {
  const [altered, setAltered] = useState(false);
  const target = rows[TARGET - 1];
  const last = rows[rows.length - 1];
  if (!target || !last) return null;

  return (
    <Enter as="figure">
      <ol className={`${styles.chain} num`} data-altered={altered || undefined}>
        {rows.map((r, i) => {
          const broken = altered && r.seq === TARGET;
          return (
            <li
              key={r.seq}
              data-state={!altered || r.seq < TARGET ? "ok" : broken ? "broken" : "after"}
              data-move="row"
              style={{ ...order(i), "--step": "130ms" } as CSSProperties}
            >
              <span className={styles.seq}>{r.seq}</span>
              <b>{r.ref}</b>
              <b className={styles.amount}>{broken ? r.forgedAmount : r.amount}</b>
              <code className={styles.hash}>{short(broken ? r.forgedHash : r.hash)}</code>
            </li>
          );
        })}
      </ol>
      <div className={styles.verdict} data-move="open" style={order(0, 900)}>
        <p role="status">
          <code>
            <span className={styles.prompt}>$ tract verify-chain</span>
            {altered
              ? `chain BROKEN at seq ${TARGET} (txn ${target.id}): recomputed hash does not match stored chain_hash`
              : `chain verified: ${rows.length} transactions sealed, head ${short(last.hash)} at seq ${last.seq}`}
          </code>
        </p>
        <button type="button" className={styles.toggle} onClick={() => setAltered(!altered)}>
          {altered ? `Restore entry ${TARGET}` : `Alter entry ${TARGET}`}
        </button>
      </div>
      <figcaption className={shared.note}>
        Illustrative data. The hashes are real SHA-256, computed the way the ledger does it.
      </figcaption>
    </Enter>
  );
}
