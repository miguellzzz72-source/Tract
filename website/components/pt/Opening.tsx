import { MotionPrompt } from "@/components/motion/MotionPrompt";
import { Button, TextLink } from "@/components/ui/Button";
import { Container } from "@/components/ui/Section";
import { preview, selling, signInHref, signUpHref } from "@/site.config";
import styles from "./Opening.module.css";
import { Proof } from "./proof/Proof";

/** The claim, and right under it the proof. */
export function Opening() {
  return (
    <section data-ground="black" aria-labelledby="hero-title" id="como-funciona">
      <Container className={styles.top}>
        <h1 id="hero-title">
          <span>O saldo bate.</span> <span>O dinheiro não.</span>
        </h1>
        <div className={styles.copy}>
          <p>
            O total do mês pode estar certo e esconder um erro para mais e outro para menos. O Tract compara o extrato do
            banco com as suas vendas, linha por linha, e mostra onde está cada um.
          </p>
          <div className={styles.actions}>
            <Button href={signUpHref}>Criar conta grátis</Button>
            <p>
              Já tem conta? <TextLink href={signInHref}>Entrar</TextLink>
            </p>
          </div>
          <p className={styles.small}>
            Sem cartão, sem instalar nada e sem programar.
            {preview && (selling ? " Estamos em fase de teste." : " Estamos em fase de teste: hoje ninguém paga.")}
          </p>
          <MotionPrompt locale="pt" />
        </div>
      </Container>
      <Proof />
    </section>
  );
}
