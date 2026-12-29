"use client";

import type { CSSProperties } from "react";
import { useRef } from "react";
import { day, ledger, ODD, statement } from "@/lib/sample-day";
import { HeroReadout } from "./HeroReadout";
import styles from "./HeroScene.module.css";
import watch from "./HeroWatch.module.css";
import { useHeroTimeline } from "./useHeroTimeline";

type Vars = CSSProperties & Record<`--${string}`, number>;

const PITCH = 64;

/**
 * Two layers in the mark's own projection. `s*` variables are the resting composition
 * (no JavaScript, reduced motion); `i*` variables are where the animation starts from.
 */
const upper = (i: number, slot: number): Vars => {
  const odd = i === ODD;
  return {
    "--sx": odd ? -170 : 0,
    "--sy": slot * PITCH,
    "--sz": odd ? 96 : 24,
    "--sf": odd ? 1 : 0,
    "--ix": 1600,
    "--iy": i * PITCH,
    zIndex: 40 + i,
  };
};

const lower = (slot: number): Vars => ({ "--sx": 0, "--ix": 0, "--sy": slot * PITCH, "--iy": slot * PITCH, "--sz": 12, zIndex: 10 + slot });

function Faces() {
  return (
    <>
      <span className={styles.front} />
      <span className={styles.cap} />
    </>
  );
}

function Cells({ entry }: { entry: { ref: string; text: string; amount: string } }) {
  return (
    <>
      <span className={styles.ref}>{entry.ref}</span>
      <span className={styles.text}>{entry.text}</span>
      <span className={styles.amount}>{entry.amount}</span>
    </>
  );
}

export function HeroScene() {
  const root = useRef<HTMLDivElement>(null);
  const player = useHeroTimeline(root);
  const odd = statement[ODD];

  return (
    <div ref={root} className={styles.scene} data-closed={player.phase === 4 || undefined}>
      <div
        className={styles.view}
        role="img"
        aria-label="Seven provider statement lines are matched to six ledger entries. One chargeback fee of 37.80 has no ledger entry and is pulled out as a finding. After an approved adjustment the seven rows are strapped together as a closed day."
      >
        <div className={styles.world} data-world>
          {ledger.map((entry) => (
            <div key={entry.ref} className={`${styles.strip} ${styles.ledger}`} style={lower(entry.slot)} data-ledger={entry.slot}>
              <Faces />
              <div className={styles.top}>
                <Cells entry={entry} />
                <svg className={styles.tick} viewBox="0 0 24 24" data-tick>
                  {/* Drawn in plane coordinates so it reads as an upright tick once projected. */}
                  <path d="M4 6 1.5 15.5 21 7" />
                </svg>
              </div>
            </div>
          ))}

          <div className={`${styles.strip} ${styles.slot}`} style={lower(ODD)} data-slot>
            <div className={styles.top} />
          </div>

          {odd && (
            <div className={`${styles.strip} ${styles.ledger} ${styles.draft}`} style={lower(ODD)} data-draft>
              <Faces />
              <div className={styles.top}>
                <Cells entry={{ ref: "ADJ", text: "Chargeback fee 4468", amount: odd.amount }} />
              </div>
            </div>
          )}

          {statement.map((line, i) => (
            <div key={line.id} className={`${styles.strip} ${styles.statement} ${watch.line}`} style={upper(i, line.slot)} data-line={i}>
              <Faces />
              <div className={styles.top}>
                <Cells entry={line} />
              </div>
            </div>
          ))}

          <div className={`${styles.strip} ${styles.strap}`} data-strap>
            <span className={styles.strapFront} data-strap-front />
            <div className={`${styles.strapTop} ${watch.metal}`} data-strap-top>
              <span>Closed {day.iso}</span>
            </div>
          </div>
        </div>
      </div>

      <HeroReadout {...player} />
    </div>
  );
}
