import cta from "@/components/home/FinalCta.module.css";
import { Enter } from "@/components/motion/Enter";
import { Button, TextLink } from "@/components/ui/Button";
import { Container, Section } from "@/components/ui/Section";
import { order } from "@/lib/order";
import { signInHref, signUpHref } from "@/site.config";

export function Ending() {
  return (
    <Section ground="mist" labelledBy="cta-title">
      <Container>
        <Enter className={cta.grid}>
          <h2 id="cta-title" data-move="write">Comece pelo mês passado.</h2>
          <div className={cta.action} data-move="right" style={order(0, 320)}>
            <p>Você já tem o extrato e as vendas. Falta só colocar um do lado do outro.</p>
            <Button href={signUpHref}>Criar conta grátis</Button>
            <p>
              Já tem conta? <TextLink href={signInHref}>Entrar</TextLink>
            </p>
          </div>
        </Enter>
      </Container>
    </Section>
  );
}
