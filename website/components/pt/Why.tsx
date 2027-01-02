import Link from "next/link";
import { Adds } from "@/components/home/Adds";
import { Container, Section } from "@/components/ui/Section";
import { articleHref } from "@/lib/articles";
import styles from "./Why.module.css";

/** After what it finds, why it is there. */
export function Why() {
  return (
    <Section id="por-que" ground="paper" labelledBy="why-title">
      <Container>
        <div className={styles.split}>
          <div className={styles.words}>
            <h2 id="why-title">E, quando a conta fecha, ele prova o motivo.</h2>
            <p>
              O repasse que juntou as vendas de dois dias. O valor digitado com dois algarismos trocados. A tarifa que passou
              sem ninguém ver, o Pix que foi devolvido. O Tract faz a conta, mostra as linhas que provam e deixa a resposta
              escrita para você confirmar.
            </p>
            <p>
              Somar até bater é fácil, e às vezes bate por sorte. Quando isso pode ter acontecido, ele escreve{" "}
              <b>causa provável</b>. Quando não dá para saber, não inventa.
            </p>
            <p>
              <Link href={articleHref("pt", "somar-ate-bater")}>Veja como medimos os acertos</Link>
            </p>
          </div>
          <Adds locale="pt" />
        </div>
      </Container>
    </Section>
  );
}
