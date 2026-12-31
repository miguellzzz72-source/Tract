import hero from "@/components/hero/Hero.module.css";
import { HeroScene } from "@/components/hero/HeroScene";
import { MotionPrompt } from "@/components/motion/MotionPrompt";
import { Button } from "@/components/ui/Button";
import { heroPt } from "@/lib/hero-text";
import { preview, signUpHref } from "@/site.config";
import styles from "./Pt.module.css";

export function Opening() {
  return (
    <section className={hero.hero} data-ground="black" aria-labelledby="hero-title">
      <div className={hero.inner}>
        <h1 id="hero-title" className={`${hero.title} ${styles.title}`}>
          <span>O saldo bate.</span> <span>O dinheiro não.</span>
        </h1>
        <div className={hero.copy}>
          <p>
            Envie o extrato do banco e a planilha de vendas. O Tract compara linha por linha e mostra a venda que não
            caiu, a tarifa que ninguém anotou e o valor que veio diferente.
          </p>
          <div className={hero.actions}>
            <Button href={signUpHref}>Criar conta grátis</Button>
            <Button href="/#como-funciona" variant="outline">
              Ver como funciona
            </Button>
          </div>
          <p className={styles.small}>
            Sem cartão, sem instalar nada e sem programar.
            {preview && " Estamos em fase de teste: hoje ninguém paga."}
          </p>
          <MotionPrompt locale="pt" />
        </div>
        <div className={hero.scene}>
          <HeroScene text={heroPt} />
        </div>
      </div>
    </section>
  );
}
