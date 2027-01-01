import { TextLink } from "@/components/ui/Button";
import { Container, Section } from "@/components/ui/Section";
import { site } from "@/site.config";
import styles from "./Safety.module.css";

const facts = [
  ["Só leitura", "O Tract lê o que você envia ou conecta. Não paga, não transfere e não pede a senha do banco."],
  ["Cada empresa separada", "Os dados de uma conta não aparecem para outra, e você escolhe o que cada pessoa pode fazer."],
  ["Tudo com nome e hora", "Fica anotado quem enviou, quem decidiu e quem fechou o mês. O fechamento é assinado."],
  ["Entrada em duas etapas", "Um código do seu celular, se você quiser. No Pro, também o login da empresa."],
  ["Dúvida dita como dúvida", "Quando duas vendas servem para o mesmo Pix, ele pergunta a você e não escolhe sozinho."],
  ["Programa à vista", "O código está no GitHub, e qualquer pessoa pode ler como cada linha é comparada."],
] as const;

export function Safety() {
  return (
    <Section id="seguranca" ground="paper" labelledBy="safety-title">
      <Container className={styles.grid}>
        <div className={styles.head}>
          <h2 id="safety-title">O seu dinheiro continua onde está.</h2>
          <p>
            Veja o que fica guardado na <TextLink href="/privacidade/">página de privacidade</TextLink>, ou leia o programa
            inteiro no <TextLink href={site.repo}>GitHub</TextLink>.
          </p>
        </div>
        <dl className={styles.facts}>
          {facts.map(([name, text]) => (
            <div key={name}>
              <dt>{name}</dt>
              <dd>{text}</dd>
            </div>
          ))}
        </dl>
      </Container>
    </Section>
  );
}
