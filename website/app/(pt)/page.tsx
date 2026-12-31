import shared from "@/components/home/Shared.module.css";
import { Enter } from "@/components/motion/Enter";
import { Assistant } from "@/components/pt/Assistant";
import { Ending } from "@/components/pt/Ending";
import { Found } from "@/components/pt/Found";
import { Inside } from "@/components/pt/Inside";
import { Opening } from "@/components/pt/Opening";
import { PlanList } from "@/components/pt/PlanList";
import { Safety } from "@/components/pt/Safety";
import { Container, Section } from "@/components/ui/Section";
import { pageMeta } from "@/lib/metadata";
import { shell } from "@/lib/shell";

export const metadata = pageMeta({ description: shell.pt.description, path: "/", locale: "pt" });

export default function Home() {
  return (
    <>
      <Opening />
      <Found />
      <Inside />
      <Assistant />
      <Safety />
      <Section ground="black" labelledBy="plans-title">
        <Container>
          <Enter className={shared.head}>
            <h2 id="plans-title" data-move="write">Grátis para começar. Pago quando crescer.</h2>
          </Enter>
          <PlanList />
        </Container>
      </Section>
      <Ending />
    </>
  );
}
