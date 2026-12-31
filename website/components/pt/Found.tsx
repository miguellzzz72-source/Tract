import { Side } from "@/components/home/Side";
import { Enter } from "@/components/motion/Enter";
import { Container, Section } from "@/components/ui/Section";
import { Tabs } from "@/components/ui/Tabs";
import { order } from "@/lib/order";
import { found } from "@/lib/sample-pt";
import styles from "./Found.module.css";

/** The five kinds of finding. Beside each other on a wide screen, one under the other on a phone. */
export function Found() {
  return (
    <Section id="o-que-acha" ground="paper" labelledBy="found-title">
      <Container>
        <Enter className={styles.head}>
          <h2 id="found-title" data-move="write">Cinco jeitos de o dinheiro não bater.</h2>
          <p data-move="write" style={order(1, 160)}>
            Cada linha sem par vira um caso, com o motivo escrito e o próximo passo.
          </p>
        </Enter>
        <Tabs
          label="O que o Tract acha"
          layout="index"
          tabs={found.map((k) => ({
            name: k.name,
            content: (
              <article className={styles.found}>
                <h3>{k.title}</h3>
                <div className={styles.lines}>
                  <Side rows={k.statement} side="statement" label="No banco" none="Nada no extrato" />
                  <Side rows={k.ledger} side="ledger" label="Nas suas vendas" none="Nada nas vendas" />
                </div>
                <dl>
                  <div>
                    <dt>Por que apareceu</dt>
                    <dd>{k.why}</dd>
                  </div>
                  <div>
                    <dt>O que fazer</dt>
                    <dd>{k.next}</dd>
                  </div>
                </dl>
              </article>
            ),
          }))}
        />
        <p className={styles.note}>Dados inventados, em reais. O claro é o banco, o escuro são as suas vendas.</p>
      </Container>
    </Section>
  );
}
