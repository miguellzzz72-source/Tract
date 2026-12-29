import { Enter } from "@/components/motion/Enter";
import { Container, Section } from "@/components/ui/Section";
import { order } from "@/lib/order";
import { kinds, type Row } from "@/lib/sample-findings";
import styles from "./Problem.module.css";
import shared from "./Shared.module.css";

const limits = [
  {
    term: "Not a processor or a custodian",
    text: "Your provider moves and holds the money. Tract records what was asked for, what happened and what it is called on both sides.",
  },
  {
    term: "Not another database",
    text: "It runs on PostgreSQL and uses it directly. Your data stays readable with SQL, and your backups keep working.",
  },
  {
    term: "Not a black box",
    text: "Every pair carries its evidence and every finding its reason. The code that decides is there to read.",
  },
];

function Side({ rows, side }: { rows: Row[]; side: "statement" | "ledger" }) {
  const label = side === "statement" ? "Statement" : "Ledger";
  /* Each side comes from its own edge, so the two records meet in the middle. */
  const move = side === "statement" ? "left" : "right";
  return (
    <div className={`${styles.side} ${styles[side]} num`}>
      <span className="sr">{label}: </span>
      {rows.length === 0 && (
        <p className={styles.none} data-move={move} style={order(0, 420)}>
          Nothing in the {side}
        </p>
      )}
      {rows.map((r, i) => (
        <p key={r.ref + r.amount} className={styles.strip} data-move={move} style={order(i, 180)}>
          <span>{r.date}</span>
          <b>{r.ref || r.text}</b>
          <span className={styles.text}>{r.ref ? r.text : ""}</span>
          <b className={styles.amount}>{r.amount}</b>
        </p>
      ))}
    </div>
  );
}

export function Problem() {
  return (
    <Section id="product" ground="paper" labelledBy="product-title">
      <Container>
        <Enter className={shared.head}>
          <h2 id="product-title" className={styles.title}>
            <span data-move="write">Two records of the same money.</span>{" "}
            <span data-move="write" style={order(1, 140)}>
              Five ways they disagree.
            </span>
          </h2>
          <p data-move="write" style={order(2, 180)}>
            Your provider sends a statement and your team keeps a ledger. Tract compares them line by line and gives
            each disagreement a name, a severity and an explanation.
          </p>
        </Enter>

        <div className={styles.columns} aria-hidden="true">
          <span>Provider statement</span>
          <span>Your ledger</span>
        </div>
        <ul className={styles.kinds}>
          {kinds.map((k) => (
            <Enter as="li" key={k.kind} className={styles.kind}>
              <div className={styles.words} data-move="write">
                <h3>{k.title}</h3>
                <p>{k.body}</p>
                <p className={styles.name}>
                  <code>{k.kind}</code>
                  <span>{k.severity} severity</span>
                </p>
              </div>
              <Side rows={k.statement} side="statement" />
              <Side rows={k.ledger} side="ledger" />
            </Enter>
          ))}
        </ul>
        <p className={shared.note}>Illustrative data, BRL. Kinds and severities are what the engine returns for these lines.</p>

        <Enter className={styles.limits}>
          <h3 data-move="write">Tract records money. It never moves it or holds it.</h3>
          <dl>
            {limits.map((l, i) => (
              <div key={l.term} data-move="row" style={order(i, 120)}>
                <dt>{l.term}</dt>
                <dd>{l.text}</dd>
              </div>
            ))}
          </dl>
        </Enter>
      </Container>
    </Section>
  );
}
