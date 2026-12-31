import problem from "@/components/home/Problem.module.css";
import shared from "@/components/home/Shared.module.css";
import { Side } from "@/components/home/Side";
import { Enter } from "@/components/motion/Enter";
import { Container, Section } from "@/components/ui/Section";
import { order } from "@/lib/order";
import { steps } from "@/lib/sample-pt";
import { providers } from "./text";
import styles from "./Pt.module.css";

export function Steps() {
  return (
    <Section id="como-funciona" ground="paper" labelledBy="steps-title">
      <Container>
        <Enter className={shared.head}>
          <h2 id="steps-title" data-move="write">Dois arquivos. Uma tela. O que não bate.</h2>
          <p data-move="write" style={order(1, 160)}>
            É a conferência que você faz com duas janelas abertas, só que linha por linha e sem cansar.
          </p>
        </Enter>
        <div className={problem.columns} aria-hidden="true">
          <span>O que o banco diz</span>
          <span>O que você vendeu</span>
        </div>
        <ol className={problem.kinds}>
          {steps.map((s, i) => (
            <Enter as="li" key={s.title} className={problem.kind}>
              <div className={problem.words} data-move="write">
                <h3>
                  {i + 1}. {s.title}
                </h3>
                <p>{s.text}</p>
              </div>
              <Side rows={s.statement} side="statement" label="No banco" none={s.plain ? undefined : "Não está no extrato"} plain={s.plain} />
              <Side rows={s.ledger} side="ledger" label="Nas suas vendas" none={s.plain ? undefined : "Não está na planilha"} plain={s.plain} />
            </Enter>
          ))}
        </ol>
        <p className={shared.note}>Dados inventados, em reais.</p>
        <Enter className={styles.aside}>
          <h3 data-move="write">Cansou de baixar arquivo?</h3>
          <p data-move="write" style={order(1, 120)}>
            Ligue {providers} uma vez, e o Tract busca os pagamentos todo dia.
          </p>
        </Enter>
      </Container>
    </Section>
  );
}
