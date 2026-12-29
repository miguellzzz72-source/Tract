import { Enter } from "@/components/motion/Enter";
import { order } from "@/lib/order";
import { close } from "@/lib/sample-day";
import shared from "./Shared.module.css";
import styles from "./TwoNames.module.css";

const names = [
  {
    value: close.closedBy,
    field: "closed_by",
    text: "The declaration. A person says they checked, the way they would sign on paper.",
  },
  {
    value: close.closedByKey,
    field: "closed_by_key",
    text: "The credential. The API key that authenticated the call, checked against your own key list.",
  },
];

/** The record of who decided, set as large as the decision deserves. */
export function TwoNames() {
  return (
    <Enter className={styles.names}>
      <h3 data-move="write">Every decision keeps two names.</h3>
      <dl>
        {names.map((n, i) => (
          <div key={n.field}>
            <dt>
              <code>{n.field}</code>
            </dt>
            <dd className={styles.value} data-move="write" style={order(i * 6, 160)}>{n.value}</dd>
            <dd>{n.text}</dd>
          </div>
        ))}
      </dl>
      <p className={shared.note}>
        Illustrative data. Reviews and resolutions keep the same two fields. One without the other is either anonymous
        automation or an unproven claim.
      </p>
    </Enter>
  );
}
