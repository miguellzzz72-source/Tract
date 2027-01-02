import { Assistant } from "@/components/pt/Assistant";
import { Ending } from "@/components/pt/Ending";
import { Found } from "@/components/pt/Found";
import { Opening } from "@/components/pt/Opening";
import { PlanGrid } from "@/components/pt/PlanGrid";
import { Safety } from "@/components/pt/Safety";
import { Systems } from "@/components/pt/Systems";
import { Tour } from "@/components/pt/Tour";
import { Why } from "@/components/pt/Why";
import { Container, Section } from "@/components/ui/Section";
import { pageMeta } from "@/lib/metadata";
import { shell } from "@/lib/shell";
import styles from "./home.module.css";

export const metadata = pageMeta({ description: shell.pt.description, path: "/", locale: "pt" });

export default function Home() {
  return (
    <>
      <Opening />
      <div className={styles.sheet} data-ground="paper">
        <Tour />
        <Found />
        <Why />
        <Assistant />
        <Safety />
        <Section ground="paper" labelledBy="plans-title">
          <Container>
            <PlanGrid title="Comece de graça e pague pelo volume que conferir." titleId="plans-title" />
          </Container>
        </Section>
        <Systems />
      </div>
      <Ending />
    </>
  );
}
