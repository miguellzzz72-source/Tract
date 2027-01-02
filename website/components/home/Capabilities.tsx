import Link from "next/link";
import { Enter } from "@/components/motion/Enter";
import { Container, Section } from "@/components/ui/Section";
import { articleHref } from "@/lib/articles";
import { buildChain } from "@/lib/chain";
import { order } from "@/lib/order";
import styles from "./Capabilities.module.css";
import { Adds } from "./Adds";
import { Chain } from "./Chain";
import { QuietWeek } from "./QuietWeek";
import { ScoreRuler } from "./ScoreRuler";
import shared from "./Shared.module.css";
import { TwoNames } from "./TwoNames";
import { Workflow } from "./Workflow";

const guarantees = [
  { term: "Amounts are big integers", text: "Never floats. An amount that does not fit the precision is refused, not rounded." },
  { term: "A reference posts once", text: "A retry with the same reference is refused as a duplicate, so it cannot post twice." },
  { term: "Holds are first class", text: "Authorize, then commit or void. Or schedule the transaction for later." },
];

export function Capabilities() {
  return (
    <Section ground="black" labelledBy="capabilities-title">
      <Container>
        <Enter className={shared.head}>
          <h2 id="capabilities-title" data-move="write">
            It decides little, records everything and shows its work.
          </h2>
        </Enter>

        <article className={styles.item}>
          <Enter className={styles.wide}>
            <h3 data-move="write">Only strong pairs match on their own.</h3>
            <p data-move="write" style={order(1, 120)}>
              A pair scores up to 100. From 85 it matches. From 60 it waits for a person. When a rival scores within one
              point, Tract calls the line ambiguous and lists the alternatives. No order number on the bank line? The same
              amount on the same days still matches, as long as both sides have the same number of them.
            </p>
          </Enter>
          <ScoreRuler />
        </article>

        <article className={`${styles.item} ${styles.split}`}>
          <Enter className={styles.words}>
            <h3 data-move="write">It says why, and shows the lines that prove it.</h3>
            <p>
              A payout that covers two days of orders. An amount typed with two digits swapped. A fee nobody booked, a
              payment that was sent back. Tract does the arithmetic and lists the rows, with no model guessing.
            </p>
            <p>
              Adding up until it fits is easy, and sometimes it fits by luck. Tract counts how many combinations it tried:
              the cause is called proved, called likely, or not given at all.{" "}
              <Link href={articleHref("en", "adding-until-it-fits")}>See how often it is right</Link>
            </p>
          </Enter>
          <Adds locale="en" />
        </article>

        <article className={`${styles.item} ${styles.split}`}>
          <Enter className={styles.words}>
            <h3 data-move="write">Change one entry and the chain says so.</h3>
            <p>
              History is immutable: the database rejects edits to a posted transaction. Turn on the hash chain and each
              entry also seals the one before it, so tampering underneath can be found offline.
            </p>
            <dl className={styles.facts}>
              {guarantees.map((g, i) => (
                <div key={g.term} data-move="row" style={order(i, 260)}>
                  <dt>{g.term}</dt>
                  <dd>{g.text}</dd>
                </div>
              ))}
            </dl>
          </Enter>
          <Chain rows={buildChain()} />
        </article>

        <article className={`${styles.item} ${styles.split} ${styles.flip}`}>
          <Enter className={styles.words}>
            <h3 data-move="write">A quiet day stays quiet.</h3>
            <p>
              At 06:00, or on the schedule you set, Tract pulls every connected source and matches what arrived. If
              everything reconciles you hear nothing. If something needs a person, a webhook or Slack message names it.
            </p>
            <p>One expired token does not stop the other sources. The report says which one failed.</p>
          </Enter>
          <QuietWeek />
        </article>

        <article className={styles.item}>
          <Enter className={styles.wide}>
            <h3 data-move="write">A workflow is checked before it touches money.</h3>
            <p data-move="write" style={order(1, 120)}>
              Describe a money flow in YAML or draw it in the visual studio. The durable engine journals every attempt,
              retries with the same key and compensates when a later step fails.
            </p>
          </Enter>
          <Workflow />
        </article>

        <article className={styles.item}>
          <TwoNames />
        </article>
      </Container>
    </Section>
  );
}
