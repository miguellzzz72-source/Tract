import { Enter } from "@/components/motion/Enter";
import { order } from "@/lib/order";
import styles from "./QuietWeek.module.css";
import shared from "./Shared.module.css";

const week = ["Mon 13", "Tue 14", "Wed 15", "Thu 16", "Fri 17", "Sat 18", "Sun 19"];
const LOUD = 2;

/** Seven scheduled runs, one message. Field names are those of the notification payload. */
export function QuietWeek() {
  return (
    <Enter as="figure">
      <ol className={`${styles.week} num`}>
        {week.map((d, i) => (
          <li
            key={d}
            data-loud={i === LOUD || undefined}
            data-move={i === LOUD ? "open" : "row"}
            style={i === LOUD ? order(0, 620) : order(i)}
          >
            <span className={styles.day}>{d}</span>
            <span>06:00</span>
            {i === LOUD ? (
              <div className={styles.message}>
                <p>1 finding needs a person</p>
                <dl>
                  <div>
                    <dt>
                      <code>matched</code>
                    </dt>
                    <dd>6</dd>
                  </div>
                  <div>
                    <dt>
                      <code>unmatched</code>
                    </dt>
                    <dd>1</dd>
                  </div>
                  <div>
                    <dt>
                      <code>findings_high</code>
                    </dt>
                    <dd>1</dd>
                  </div>
                </dl>
              </div>
            ) : (
              <span className={styles.silent}>Reconciled, no message</span>
            )}
          </li>
        ))}
      </ol>
      <figcaption className={shared.note}>Illustrative data. The run on the 15th reads the 14th, the day in the story.</figcaption>
    </Enter>
  );
}
