import { Enter } from "@/components/motion/Enter";
import { order } from "@/lib/order";
import styles from "./ScoreRuler.module.css";
import shared from "./Shared.module.css";

/** Scores the CLI returned for the pairs shown on this page, minus duplicates. */
const pairs = [
  { score: 73, zone: "review" },
  { score: 75, zone: "ambiguous" },
  { score: 93, zone: "matched" },
  { score: 97, zone: "matched" },
  { score: 98, zone: "matched" },
  { score: 100, zone: "matched" },
];

const zones = [
  { key: "none", from: "50", name: "No pair", text: "The line becomes a finding." },
  { key: "review", from: "60", name: "Review", text: "A person confirms or rejects it, by name." },
  { key: "matched", from: "85", name: "Matched", text: "No person needed. The evidence is kept." },
];

/** The scale from 50 to 100, drawn to proportion. */
export function ScoreRuler() {
  return (
    <Enter as="figure">
      <div className={styles.ruler}>
        <div className={styles.pairs} aria-hidden="true">
          {pairs.map((p, i) => (
            <span
              key={p.score}
              className={styles.pair}
              data-zone={p.zone}
              data-move="post"
              style={{ ...order(i, 760), "--score": `${(p.score - 50) * 2}%` } as React.CSSProperties}
            />
          ))}
        </div>
        <ol className={styles.zones}>
          {zones.map((z, i) => (
            <li key={z.key} className={styles[z.key]} data-move="left" style={{ ...order(i), "--step": "180ms" } as React.CSSProperties}>
              <b>{z.from}</b>
              <p>
                <strong>{z.name}</strong> {z.text}
              </p>
            </li>
          ))}
        </ol>
      </div>
      <figcaption className={shared.note}>
        Scale from 50 to 100 with the default thresholds. The marks are the scores of the pairs on this page: 73 in
        review, 75 ambiguous between two entries, the rest matched. Illustrative data.
      </figcaption>
    </Enter>
  );
}
