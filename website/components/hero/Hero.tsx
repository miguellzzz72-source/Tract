import { MotionPrompt } from "@/components/motion/MotionPrompt";
import { Button } from "@/components/ui/Button";
import { pilotHref, sampleHref } from "@/site.config";
import { heroEn } from "@/lib/hero-text";
import styles from "./Hero.module.css";
import { HeroScene } from "./HeroScene";

export function Hero() {
  return (
    <section className={styles.hero} data-ground="black" aria-labelledby="hero-title">
      <div className={styles.inner}>
        <h1 id="hero-title" className={styles.title}>
          The balance matches.<br /> The money doesn’t.
        </h1>
        <div className={styles.copy}>
          <p>
            A missing sale, an unbooked fee and a transfer nobody explained can add up to zero. Tract compares your
            provider statements with your ledger line by line, and shows the evidence for each answer.
          </p>
          <div className={styles.actions}>
            <Button href={sampleHref}>See it find three</Button>
            <Button href={pilotHref} variant="outline">
              Run a pilot
            </Button>
          </div>
          <MotionPrompt locale="en" />
        </div>
        <div className={styles.scene}>
          <HeroScene text={heroEn} />
        </div>
      </div>
    </section>
  );
}
