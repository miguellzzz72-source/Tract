"use client";

import { useState } from "react";
import { Container, Section } from "@/components/ui/Section";
import { providers } from "./text";
import styles from "./Tour.module.css";

/** Photographs of the app, taken with the two files of the opening. public/telas has both sizes. */
const steps = [
  {
    file: "conferir",
    title: "Solte os dois arquivos",
    text: "O extrato que o banco deixa baixar, em PDF, Excel ou OFX, e a planilha do que você vendeu.",
    alt: "Tela Conferir do Tract, com o extrato de dezembro de um lado, as vendas de dezembro do outro e o botão Conferir agora.",
  },
  {
    file: "resultado",
    title: "Veja o que ficou sem par",
    text: "Em segundos, o que bateu sai da frente. Em amarelo fica só o que precisa de você.",
    alt: "Resultado no Tract: sete linhas no extrato, cinco conciliadas e duas sem par. Ao lado, os três valores em amarelo.",
  },
  {
    file: "achados",
    title: "Decida com o motivo na mão",
    text: "Cada caso diz o que aconteceu e o que fazer. A sua resposta fica registrada, com nome e hora.",
    alt: "Um caso aberto no Tract: entrou R$ 210,00 sem registro. A linha do extrato está de um lado e o livro, vazio, do outro.",
  },
];

/** One large screen and three things to do in it. On a phone each step carries its own screen. */
export function Tour() {
  const [active, setActive] = useState(0);
  return (
    <Section ground="paper" labelledBy="tour-title">
      <Container>
        <h2 id="tour-title" className={styles.title}>
          Do arquivo do banco ao mês fechado, na mesma tela.
        </h2>
        <ol className={styles.tour}>
          <li className={styles.stage} aria-hidden="true" />
          {steps.map((s, i) => (
            <li key={s.file} className={styles.step} data-active={i === active || undefined}>
              <button type="button" aria-pressed={i === active} onClick={() => setActive(i)}>
                <span className={styles.name}>{s.title}</span>
                <span className={styles.text}>{s.text}</span>
              </button>
              <picture>
                <source media="(max-width: 59.99rem)" srcSet={`/telas/${s.file}-celular.webp`} width={750} height={1560} />
                <img src={`/telas/${s.file}.webp`} width={2400} height={1500} alt={s.alt} loading="lazy" decoding="async" />
              </picture>
            </li>
          ))}
        </ol>
        <p className={styles.more}>
          Prefere não baixar arquivo? Ligue {providers} uma vez, ou qualquer sistema com API. O Tract busca os pagamentos todo dia e, às 8h, avisa no seu
          celular se tudo bateu.
        </p>
      </Container>
    </Section>
  );
}
