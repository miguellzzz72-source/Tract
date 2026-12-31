import problem from "@/components/home/Problem.module.css";
import shared from "@/components/home/Shared.module.css";
import { Side } from "@/components/home/Side";
import { Enter } from "@/components/motion/Enter";
import { Container, Section } from "@/components/ui/Section";
import { order } from "@/lib/order";
import { found } from "@/lib/sample-pt";

export function Found() {
  return (
    <Section id="o-que-acha" ground="mist" labelledBy="found-title">
      <Container>
        <Enter className={shared.head}>
          <h2 id="found-title" data-move="write">Cinco jeitos de o dinheiro não bater.</h2>
          <p data-move="write" style={order(1, 160)}>
            O total do mês pode estar certo e ainda esconder um erro para mais e outro para menos. Por isso o Tract olha
            cada linha, e não só a soma.
          </p>
        </Enter>
        <div className={problem.columns} aria-hidden="true">
          <span>O que o banco diz</span>
          <span>O que você vendeu</span>
        </div>
        <ul className={problem.kinds}>
          {found.map((k) => (
            <Enter as="li" key={k.title} className={problem.kind}>
              <div className={problem.words} data-move="write">
                <h3>{k.title}</h3>
                <p>{k.body}</p>
              </div>
              <Side rows={k.statement} side="statement" label="No banco" none="Nada no extrato" />
              <Side rows={k.ledger} side="ledger" label="Nas suas vendas" none="Nada na planilha" />
            </Enter>
          ))}
        </ul>
        <p className={shared.note}>Dados inventados, em reais.</p>
      </Container>
    </Section>
  );
}
