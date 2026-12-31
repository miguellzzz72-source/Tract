import { Enter } from "@/components/motion/Enter";
import { TextLink } from "@/components/ui/Button";
import { Container, Section } from "@/components/ui/Section";
import { order } from "@/lib/order";
import { site } from "@/site.config";
import styles from "./Pt.module.css";

const facts = [
  {
    term: "O Tract só lê",
    text: "Ele compara o que o banco diz com o que você vendeu. Não movimenta, não guarda e não pede a senha do banco.",
  },
  {
    term: "Cada empresa vê só o que é dela",
    text: "A separação é conferida por testes automáticos a cada mudança no programa.",
  },
  {
    term: "Sua conta tem mais de uma tranca",
    text: "Código no celular para entrar, usuários com permissões diferentes e login pela conta da empresa.",
  },
  {
    term: "Tudo o que muda fica registrado",
    text: "Quem enviou, quem decidiu e quem fechou o mês, com dia e hora.",
  },
  {
    term: "O código é público",
    text: "Quem quiser pode ler como o Tract decide, linha por linha. Não há caixa-preta.",
  },
];

export function Safety() {
  return (
    <Section id="seguranca" ground="paper" labelledBy="safety-title">
      <Container>
        <Enter className={styles.split}>
          <div className={styles.words}>
            <h2 id="safety-title" data-move="write">Ele olha o dinheiro. Nunca encosta nele.</h2>
            <p data-move="write" style={order(1, 140)}>
              Leia o que fica guardado na <TextLink href="/privacidade/">página de privacidade</TextLink>, ou o programa
              inteiro no <TextLink href={site.repo}>GitHub</TextLink>.
            </p>
          </div>
          <dl className={styles.facts}>
            {facts.map((f, i) => (
              <div key={f.term} data-move="row" style={order(i, 120)}>
                <dt>{f.term}</dt>
                <dd>{f.text}</dd>
              </div>
            ))}
          </dl>
        </Enter>
      </Container>
    </Section>
  );
}
