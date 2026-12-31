"use client";

import { type CSSProperties, useRef } from "react";
import { bank, beats, type ProofRow, sales, SLOTS, TOTAL } from "@/lib/sample-proof";
import styles from "./Proof.module.css";
import { useProof } from "./useProof";

const place = (slot: number) => ({ "--slot": slot }) as CSSProperties;

function Sheet({ side, name, rows }: { side: "bank" | "sales"; name: string; rows: ProofRow[] }) {
  /* The other side's lines without a pair leave a blank here. */
  const blanks = (side === "bank" ? sales : bank).filter((r) => r.odd);
  return (
    <div className={`${styles.sheet} ${styles[side]}`} data-sheet>
      <p className={styles.head}>
        <span>{name}</span>
        <b>R$ {TOTAL}</b>
      </p>
      <div className={styles.rows}>
        {rows.map((r) => (
          <p key={r.id} className={styles.row} style={place(r.to)} data-row={r.id} data-odd={r.odd || undefined}>
            <span className={styles.date}>{r.date}</span>
            <span className={styles.long}>{r.text}</span>
            <span className={styles.short}>{r.short}</span>
            <b>{r.amount}</b>
            {side === "sales" && !r.odd && (
              <svg className={styles.tick} viewBox="0 0 24 24">
                <path d="m5 12.5 4.5 4.5L19 7.5" pathLength={1} />
              </svg>
            )}
          </p>
        ))}
        {blanks.map((r) => (
          <p key={r.id} className={styles.none} style={place(r.to)} data-none>
            <span>{side === "bank" ? "Não caiu no banco" : "Não está nas vendas"}</span>
          </p>
        ))}
      </div>
    </div>
  );
}

/** Two papers with the same total, taken apart by the scroll until the three errors show. */
export function Proof() {
  const track = useRef<HTMLDivElement>(null);
  const beat = useProof(track);

  return (
    <div ref={track} className={styles.track}>
      <div className={styles.frame} style={{ "--slots": SLOTS } as CSSProperties}>
        <p className="sr">
          Exemplo com dados inventados. O extrato do banco e a planilha de vendas somam os mesmos 2.081,50 reais. Comparando
          linha por linha, cinco têm par e três não: um Pix de 210,00 que ninguém explicou, uma tarifa de 29,90 que ninguém
          anotou e uma venda de 180,10 que não caiu. 210,00 menos 29,90 dá 180,10, e por isso o total batia.
        </p>
        <div className={`${styles.sheets} num`} aria-hidden="true" data-sheets>
          <Sheet side="bank" name="Extrato do banco" rows={bank} />
          <Sheet side="sales" name="Suas vendas" rows={sales} />
        </div>
        <div className={styles.words} aria-hidden="true">
          <div className={styles.beats}>
            {beats.map((b, i) => (
              <div key={b.title} className={styles.beat} data-state={i === beat ? "on" : i < beat ? "past" : "next"}>
                <p className={styles.title}>{b.title}</p>
                <p>{b.text}</p>
              </div>
            ))}
          </div>
          <p className={`${styles.sum} num`} data-sum>
            <b>210,00</b>
            <span>−</span>
            <b>29,90</b>
            <span>=</span>
            <b>180,10</b>
          </p>
        </div>
        <p className={styles.note}>Dados inventados, em reais. As contas são do Tract.</p>
      </div>
    </div>
  );
}
