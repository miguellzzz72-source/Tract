import { ProviderFlow } from "@/components/integrations/ProviderFlow";
import { Enter } from "@/components/motion/Enter";
import { Container, Section } from "@/components/ui/Section";
import { order } from "@/lib/order";
import styles from "./Integrations.module.css";
import shared from "./Shared.module.css";

const others = [
  { term: "Files", text: "CSV, TSV, JSON, OFX, XLSX and XLS, detected from their content by the CLI and from their extension by the API." },
  { term: "Your ERP", text: "Import its ledger export, or push each entry over HTTP the moment it is booked." },
  { term: "Any other API", text: "Give Tract the address and a key. It finds the fields, the pages and the dates, shows what would come in, and stores nothing until you agree." },
  { term: "Alerts out", text: "A webhook with structured JSON, a Slack message, or both." },
];

export function Integrations() {
  return (
    <Section ground="paper" labelledBy="integrations-title">
      <Container>
        <Enter className={shared.head}>
          <h2 id="integrations-title" data-move="write">Five providers, each read on its own terms.</h2>
          <p data-move="write" style={order(1, 160)}>
            One credential connects a provider. The connector already knows its pagination, its sign convention and
            whether it counts in cents, so nobody has to map fields.
          </p>
        </Enter>
        <ProviderFlow />
        <Enter as="dl" className={styles.others}>
          {others.map((o, i) => (
            <div key={o.term} data-move="row" style={order(i)}>
              <dt>{o.term}</dt>
              <dd>{o.text}</dd>
            </div>
          ))}
        </Enter>
        <p className={shared.note}>
          Provider names belong to their owners. Tract reads their public APIs with your credential and is not
          affiliated with them.
        </p>
      </Container>
    </Section>
  );
}
