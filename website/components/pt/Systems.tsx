import { TextLink } from "@/components/ui/Button";
import { Container, Section } from "@/components/ui/Section";
import { docsHome } from "@/lib/docs/nav";
import { site } from "@/site.config";
import styles from "./Systems.module.css";

/** One strip for whoever writes the code. The long version is the documentation. */
export function Systems() {
  return (
    <Section ground="paper" labelledBy="systems-title">
      <Container>
        <div className={styles.strip}>
          <h2 id="systems-title">Tem quem programe aí?</h2>
          <p>
            Pela API dá para enviar extratos, registrar vendas, ler o que ficou sem par e receber um aviso assinado quando uma
            conferência termina. Há bibliotecas para TypeScript, Python, Go, Java, PHP e C#.
          </p>
          <p className={styles.links}>
            <TextLink href={docsHome}>Ler a documentação</TextLink> <TextLink href={site.repo}>Abrir no GitHub</TextLink>
          </p>
        </div>
      </Container>
    </Section>
  );
}
