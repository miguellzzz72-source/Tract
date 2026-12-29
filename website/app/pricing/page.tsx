import shared from "@/components/home/Shared.module.css";
import { Faq } from "@/components/pricing/Faq";
import { Plans } from "@/components/pricing/Plans";
import { TwoPaths } from "@/components/pricing/TwoPaths";
import { Container, Section } from "@/components/ui/Section";
import { pageMeta } from "@/lib/metadata";
import styles from "./page.module.css";

export const metadata = pageMeta({
  title: "Pricing",
  description:
    "Run Tract yourself for free, including in production up to 300 statement lines a month. Commercial plans are metered by statement line and start at R$497 a month.",
  path: "/pricing/",
});

export default function Pricing() {
  return (
    <>
      <section className={styles.top} data-ground="black" aria-labelledby="pricing-title">
        <Container>
          <div className={`${shared.head} ${styles.head}`}>
            <h1 id="pricing-title">Free to start.<br /> Priced by the line as you grow.</h1>
            <p>Start with the code. When a real close depends on it, pick a plan by how many statement lines you read.</p>
          </div>
          <TwoPaths heading="h2" />
        </Container>
      </section>
      <Section ground="paper" labelledBy="plans-title">
        <Container>
          <Plans />
        </Container>
      </Section>
      <Section ground="mist" labelledBy="faq-title">
        <Container>
          <Faq />
        </Container>
      </Section>
    </>
  );
}
