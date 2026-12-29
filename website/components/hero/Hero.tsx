import { MotionPrompt } from "@/components/motion/MotionPrompt";
import { Button } from "@/components/ui/Button";
import { site, startHref } from "@/site.config";
import styles from "./Hero.module.css";
import { HeroScene } from "./HeroScene";

export function Hero() {
  return (
    <section className={styles.hero} data-ground="black" aria-labelledby="hero-title">
      <div className={styles.inner}>
        <h1 id="hero-title" className={styles.title}>
          Close the day with every line explained.
        </h1>
        <div className={styles.copy}>
          <p>
            Tract matches provider statements against a double-entry ledger and isolates what does not
            reconcile. Built for marketplaces and payment service providers.
          </p>
          <div className={styles.actions}>
            <Button href={startHref}>Get started</Button>
            <Button href={site.repo} variant="outline">
              Read the source
            </Button>
          </div>
          <MotionPrompt />
        </div>
        <div className={styles.scene}>
          <HeroScene />
        </div>
      </div>
    </section>
  );
}
