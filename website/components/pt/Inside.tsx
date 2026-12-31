import { Enter } from "@/components/motion/Enter";
import { TextLink } from "@/components/ui/Button";
import { Container, Section } from "@/components/ui/Section";
import { order } from "@/lib/order";
import { signUpHref } from "@/site.config";
import styles from "./Inside.module.css";
import { providers } from "./text";

/** Photographs of the app, taken with the two files of the opening. public/telas has both sizes. */
const steps = [
  {
    file: "conferir",
    title: "Solte os dois arquivos",
    text: "O extrato que o banco deixa baixar e a planilha do que você vendeu. As primeiras linhas aparecem, para você ver que é o arquivo certo.",
    alt: "Tela Conferir do Tract, com o extrato de dezembro de um lado e as vendas de dezembro do outro, e o botão Conferir agora.",
  },
  {
    file: "resultado",
    title: "Veja o que não bate",
    text: "Em amarelo fica só o que precisa de você. Cada caso diz o que aconteceu e o que fazer.",
    alt: "Tela de resultado do Tract. Cinco linhas conciliadas e duas sem par. O título diz: o saldo bate, o dinheiro não. Ao lado, os três valores em amarelo.",
  },
];

export function Inside() {
  return (
    <Section ground="mist" labelledBy="inside-title">
      <Container>
        <Enter className={styles.head}>
          <h2 id="inside-title" data-move="write">Dois arquivos e um botão.</h2>
        </Enter>
        <ol className={styles.steps}>
          {steps.map((s, i) => (
            <Enter as="li" key={s.file} className={styles.step}>
              <div className={styles.words} data-move="write">
                <h3>
                  {i + 1}. {s.title}
                </h3>
                <p>{s.text}</p>
              </div>
              <picture data-move={i === 0 ? "left" : "right"} style={order(0, 160)}>
                <source media="(max-width: 47.99rem)" srcSet={`/telas/${s.file}-celular.webp`} width={780} height={1560} />
                <img src={`/telas/${s.file}.webp`} width={1800} height={1125} alt={s.alt} loading="lazy" decoding="async" />
              </picture>
            </Enter>
          ))}
        </ol>
        <p className={styles.more}>
          Cansou de baixar arquivo? Ligue {providers} uma vez, e o Tract busca os pagamentos todo dia.{" "}
          <TextLink href={signUpHref}>Criar conta grátis</TextLink>
        </p>
      </Container>
    </Section>
  );
}
