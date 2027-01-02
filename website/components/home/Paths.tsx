import { Enter } from "@/components/motion/Enter";
import { TextLink } from "@/components/ui/Button";
import { Container, Section } from "@/components/ui/Section";
import { TwoPaths } from "@/components/pricing/TwoPaths";
import { order } from "@/lib/order";
import { pricingHref } from "@/site.config";
import shared from "./Shared.module.css";

export function Paths() {
  return (
    <Section ground="black" labelledBy="paths-title">
      <Container>
        <Enter className={shared.head}>
          <h2 id="paths-title" data-move="write">Read it and run it today. License it for production.</h2>
          <p data-move="write" style={order(1, 160)}>
            The code is public under the Business Source License 1.1. A licence for production is metered by
            statement line, and a pilot costs nothing. <TextLink href={pricingHref}>See every plan</TextLink>
          </p>
        </Enter>
        <TwoPaths />
      </Container>
    </Section>
  );
}
