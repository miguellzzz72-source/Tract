import { Enter } from "@/components/motion/Enter";
import { Container, Section } from "@/components/ui/Section";
import { order } from "@/lib/order";
import type { Row } from "@/lib/sample-findings";
import { found } from "@/lib/sample-pt";
import styles from "./Found.module.css";

/** The lines of one side, as they are on paper. What has no pair leaves a blank. */
function Strips({ rows, side, none }: { rows: Row[]; side: "bank" | "sales"; none: string }) {
  const move = side === "bank" ? "left" : "right";
  if (rows.length === 0) return <p className={styles.none}>{none}</p>;
  return rows.map((r, i) => (
    <p key={i} className={`${styles.strip} ${styles[side]}`} data-move={move} style={order(i, 120)}>
      <span>{r.date}</span>
      <span>{r.ref ? `${r.text} ${r.ref.replace("PED-", "")}` : r.text}</span>
      <b>{r.amount}</b>
    </p>
  ));
}

/** The five kinds of finding, all in sight, each with the lines that show it. */
export function Found() {
  return (
    <Section id="o-que-acha" ground="paper" labelledBy="found-title">
      <Container>
        <div className={styles.head}>
          <h2 id="found-title">O que ele encontra, e o que fazer com cada coisa.</h2>
          <p>Cada linha sem par vira um caso, com o motivo escrito em português.</p>
        </div>
        <ul className={`${styles.grid} num`}>
          {found.map((k) => (
            <Enter as="li" key={k.name} className={styles.case}>
              <div className={styles.lines}>
                <Strips rows={k.statement} side="bank" none="Nada no extrato" />
                <Strips rows={k.ledger} side="sales" none="Nada nas vendas" />
              </div>
              <h3>{k.title}</h3>
              <p>{k.why}</p>
              <p className={styles.next}>{k.next}</p>
            </Enter>
          ))}
        </ul>
        <p className={styles.note}>Dados inventados, em reais. O claro é o banco, o escuro são as suas vendas.</p>
      </Container>
    </Section>
  );
}
