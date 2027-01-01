import { MotionPrompt } from "@/components/motion/MotionPrompt";
import { Button } from "@/components/ui/Button";
import { Container } from "@/components/ui/Section";
import { preview, selling, signUpHref } from "@/site.config";
import styles from "./Opening.module.css";
import { Proof } from "./proof/Proof";
import { providerNames } from "./text";

/** The claim beside the mark made of paper, and right under them the proof. */
export function Opening() {
  return (
    <>
      <section data-ground="black" aria-labelledby="hero-title" className={styles.opening}>
        <Container className={styles.top}>
          <div className={styles.claim}>
            <h1 id="hero-title">
              <span>O saldo bate.</span> <span>O dinheiro não.</span>
            </h1>
            <p className={styles.lead}>
              O total do mês pode estar certo e esconder um erro para mais e outro para menos. O Tract compara o extrato do
              banco com as suas vendas, linha por linha, e mostra onde está cada um.
            </p>
            <div className={styles.actions}>
              <Button href={signUpHref}>Criar conta grátis</Button>
              <Button href="/#como-funciona" variant="outline">
                Ver como funciona
              </Button>
            </div>
            <p className={styles.small}>
              Sem cartão, sem instalar nada e sem programar.
              {preview && (selling ? " Estamos em fase de teste." : " Estamos em fase de teste: hoje ninguém paga.")}
            </p>
            <MotionPrompt locale="pt" />
          </div>
          {/* The mark, folded from a statement and a list of sales. DESIGN.md says how it was made. */}
          <picture className={styles.object}>
            <source media="(max-width: 47.99rem)" srcSet="/objeto/abertura-menor.webp" />
            <img
              src="/objeto/abertura.webp"
              width={1800}
              height={1305}
              alt="A marca do Tract feita de papel: em cima um extrato do banco, com duas linhas em amarelo, e embaixo, dobrada, a folha das vendas."
              fetchPriority="high"
            />
          </picture>
        </Container>
        <Container>
          <div className={styles.sources}>
            <p>Lê o extrato de qualquer banco e busca os pagamentos em</p>
            <ul>
              {providerNames.map((name) => (
                <li key={name}>{name}</li>
              ))}
            </ul>
          </div>
        </Container>
      </section>
      <section id="como-funciona" data-ground="black" aria-label="Como funciona">
        <Proof />
      </section>
    </>
  );
}
