import { Enter } from "@/components/motion/Enter";
import { TextLink } from "@/components/ui/Button";
import { Container, Section } from "@/components/ui/Section";
import { order } from "@/lib/order";
import { site } from "@/site.config";
import styles from "./Safety.module.css";

const always = [
  "Lê o que você envia ou conecta, e nada mais.",
  "Escreve o motivo de cada linha que não bate.",
  "Anota quem enviou, quem decidiu e quem fechou o mês.",
  "Pede um código do seu celular para entrar, se você quiser.",
  "Deixa o programa aberto para qualquer um ler.",
];

const never = [
  "Movimenta ou guarda o seu dinheiro.",
  "Pede a senha do banco.",
  "Mostra os dados de uma empresa para outra.",
  "Escolhe um par na dúvida para parecer certo.",
  "Cobra alguma coisa sozinho.",
];

/** Two papers again: what it does on one, what it never does on the other. */
export function Safety() {
  return (
    <Section id="seguranca" ground="paper" labelledBy="safety-title">
      <Container>
        <Enter className={styles.grid}>
          <h2 id="safety-title" data-move="write">Ele olha o dinheiro. Nunca encosta nele.</h2>
          <div className={styles.does} data-move="left" style={order(0, 200)}>
            <h3>O Tract sempre</h3>
            <ul>
              {always.map((t) => (
                <li key={t}>{t}</li>
              ))}
            </ul>
          </div>
          <div className={styles.never} data-move="right" style={order(0, 200)}>
            <h3>O Tract nunca</h3>
            <ul>
              {never.map((t) => (
                <li key={t}>{t}</li>
              ))}
            </ul>
          </div>
          <p>
            Veja o que fica guardado na <TextLink href="/privacidade/">página de privacidade</TextLink>, ou leia o programa
            inteiro no <TextLink href={site.repo}>GitHub</TextLink>.
          </p>
        </Enter>
      </Container>
    </Section>
  );
}
