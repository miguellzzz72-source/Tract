import { Button, TextLink } from "@/components/ui/Button";
import { Container, Section } from "@/components/ui/Section";
import { signInHref, signUpHref } from "@/site.config";
import styles from "./Ending.module.css";

/** The same object as the opening, now with every line paired: nothing on it is yellow. */
export function Ending() {
  return (
    <Section ground="black" labelledBy="cta-title">
      <Container className={styles.grid}>
        <div className={styles.words}>
          <h2 id="cta-title">Comece pelo mês passado.</h2>
          <p>Você já tem o extrato e as vendas. Falta só colocar um do lado do outro.</p>
          <div className={styles.action}>
            <Button href={signUpHref}>Criar conta grátis</Button>
            <p>
              Já tem conta? <TextLink href={signInHref}>Entrar</TextLink>
            </p>
          </div>
        </div>
        <picture className={styles.object}>
          <source media="(max-width: 47.99rem)" srcSet="/objeto/fecho-menor.webp" />
          <img src="/objeto/fecho.webp" width={1800} height={1181} alt="" loading="lazy" decoding="async" />
        </picture>
      </Container>
    </Section>
  );
}
