import { Enter } from "@/components/motion/Enter";
import { CodeBlock } from "@/components/ui/CodeBlock";
import { order } from "@/lib/order";
import { repoFile } from "@/site.config";
import { TextLink } from "@/components/ui/Button";
import shared from "./Shared.module.css";
import styles from "./Workflow.module.css";

/** An excerpt of ../demo/marketplace_payment.yaml. */
const yaml = `- id: settle
  type: action
  activity: ledger.transfer
  compensate: ledger.refund
  retry:
    max_attempts: 3
    backoff: 100ms
  config:
    source: '@tract_demo_buyer'
    currency: BRL
    precision: 100
    amount: 1000.00
    destinations:
      - identifier: '@tract_demo_seller'
        distribution: '85%'
      - identifier: '@tract_demo_platform'
        distribution: '15%'`;

const PATH = "demo/marketplace_payment.yaml";

/** The file, the split it describes at its true proportion, and what the checker says. */
export function Workflow() {
  return (
    <Enter className={styles.grid}>
      <div data-move="open">
        <CodeBlock title="marketplace_payment.yaml, the settle step" code={yaml} copy={false} />
        <p className={shared.note}>
          From <TextLink href={repoFile(PATH)}>{PATH}</TextLink> in the repository.
        </p>
      </div>
      <div className={styles.result}>
        <figure className={`${styles.split} num`}>
          <figcaption>
            1,000.00 from the buyer, split in one transaction. <span>Illustrative data, BRL</span>
          </figcaption>
          <div className={styles.bar}>
            <p data-move="left" style={order(0, 380)}>
              <b>850.00</b>
              <span>Seller, 85%</span>
            </p>
            <p data-move="right" style={order(0, 620)}>
              <b>150.00</b>
              <span>Platform, 15%</span>
            </p>
          </div>
        </figure>
        <dl className={styles.checks}>
          <div data-move="row" style={order(0, 760)}>
            <dt>
              <code>tract dsl check</code> on the file as it is
            </dt>
            <dd>
              <code>ok marketplace_payment v1 — 2 nodes, 1 edges (offline)</code>
            </dd>
          </div>
          <div data-move="row" style={order(1, 760)}>
            <dt>The same file with the platform at 14%</dt>
            <dd>
              <code>[PERCENTAGE_TOTAL] percentage distributions must sum to exactly 100%</code>
            </dd>
          </div>
        </dl>
      </div>
    </Enter>
  );
}
