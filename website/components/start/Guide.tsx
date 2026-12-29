import type { ReactNode } from "react";
import { Enter } from "@/components/motion/Enter";
import { Container, Section } from "@/components/ui/Section";
import { order } from "@/lib/order";
import styles from "./Guide.module.css";

type GuideProps = {
  id: string;
  ground: "paper" | "mist";
  title: string;
  lead: ReactNode;
  needs: string;
  children: ReactNode;
};

/** One way in: what it is on the left, held in view, and its steps on the right. */
export function Guide({ id, ground, title, lead, needs, children }: GuideProps) {
  return (
    <Section id={id} ground={ground} labelledBy={`${id}-title`}>
      <Container className={styles.grid}>
        <Enter className={styles.intro}>
          <h2 id={`${id}-title`} data-move="write">{title}</h2>
          <p>{lead}</p>
          <p className={styles.needs}>
            <b>You need</b> {needs}
          </p>
        </Enter>
        <ol className={styles.steps}>{children}</ol>
      </Container>
    </Section>
  );
}

export function Step({ title, text, children }: { title: string; text?: ReactNode; children?: ReactNode }) {
  return (
    <Enter as="li" className={styles.step}>
      <h3 data-move="write">{title}</h3>
      {text && <p>{text}</p>}
      {children && (
        <div className={styles.body} data-move="open" style={order(0, 140)}>
          {children}
        </div>
      )}
    </Enter>
  );
}
