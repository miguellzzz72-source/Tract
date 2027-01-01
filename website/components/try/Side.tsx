"use client";

import { type RefObject, useId, useState } from "react";
import { type Peek, size } from "./peek";
import styles from "./Side.module.css";

export type Picked = { file: File; peek: Peek };

type Props = {
  ground: "paper" | "carbon";
  title: string;
  text: string;
  picked: Picked | null;
  missing: boolean;
  input: RefObject<HTMLInputElement | null>;
  onPick: (file: File) => void;
};

const ACCEPT = ".csv,.tsv,.txt,.json,.ofx,.qfx,.xlsx,.xls";
/** Only a statement: the balances the bank prints in it prove that a PDF was read right. */
const STATEMENT_ACCEPT = `${ACCEPT},.pdf`;

/** One side of the reconciliation. The file input covers the whole panel, so a drop lands anywhere on it. */
export function Side({ ground, title, text, picked, missing, input, onPick }: Props) {
  const id = useId();
  const [over, setOver] = useState(false);

  return (
    <div className={styles.side} data-ground={ground} data-over={over || undefined} data-missing={missing || undefined}>
      <h2 id={`${id}-title`}>{title}</h2>
      <p id={`${id}-text`}>{picked ? `${picked.file.name}, ${size(picked.file)}` : text}</p>

      <div className={styles.sheet}>{picked ? <Preview peek={picked.peek} /> : null}</div>

      <span className={styles.action} aria-hidden="true">
        {picked ? "Choose another file" : "Choose a file or drop it here"}
      </span>
      <input
        ref={input}
        type="file"
        accept={ground === "paper" ? STATEMENT_ACCEPT : ACCEPT}
        aria-labelledby={`${id}-title`}
        aria-describedby={`${id}-text`}
        aria-invalid={missing || undefined}
        onDragEnter={() => setOver(true)}
        onDragLeave={() => setOver(false)}
        onDrop={() => setOver(false)}
        onChange={(e) => {
          const file = e.target.files?.[0];
          if (file) onPick(file);
          /* Lets the same file be chosen again after it was edited. */
          e.target.value = "";
        }}
      />
    </div>
  );
}

function Preview({ peek }: { peek: Peek }) {
  if (peek.kind === "sheet") return <p className={styles.note}>A spreadsheet. Its first sheet will be read.</p>;
  if (peek.kind === "text") return <pre className={styles.raw}>{peek.lines.join("\n")}</pre>;
  return (
    <>
      <table className={`${styles.rows} num`}>
        <caption className="sr">First lines of the file</caption>
        <thead>
          <tr>
            {peek.header.map((h, i) => (
              <th key={i} scope="col">
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {peek.rows.map((row, r) => (
            <tr key={r}>
              {peek.header.map((_, c) => (
                <td key={c}>{row[c]}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      {peek.hidden > 0 && (
        <p className={styles.note}>
          and {peek.hidden} more {peek.hidden === 1 ? "column" : "columns"}
        </p>
      )}
    </>
  );
}
