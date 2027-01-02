import { Enter } from "@/components/motion/Enter";
import { Button } from "@/components/ui/Button";
import { CodeBlock } from "@/components/ui/CodeBlock";
import { Container, Section } from "@/components/ui/Section";
import { order } from "@/lib/order";
import { startHref } from "@/site.config";
import styles from "./FinalCta.module.css";

export function FinalCta() {
  return (
    <Section ground="mist" labelledBy="cta-title">
      <Container>
        <Enter className={styles.grid}>
          <h2 id="cta-title" data-move="write">Try it on yesterday’s statement.</h2>
          <div className={styles.action} data-move="right" style={order(0, 320)}>
            <p>Two files in, one report out. It runs offline, needs no database and sends nothing anywhere.</p>
            <CodeBlock title="In your terminal" code="tract reconcile statement.csv ledger.csv --lang en" />
            <Button href={startHref}>Get started</Button>
          </div>
        </Enter>
      </Container>
    </Section>
  );
}
