import type { ReactNode } from "react";
import { Architecture } from "@/components/architecture/Architecture";
import { Enter } from "@/components/motion/Enter";
import { TextLink } from "@/components/ui/Button";
import { CodeBlock } from "@/components/ui/CodeBlock";
import { Container, Section } from "@/components/ui/Section";
import { Tabs } from "@/components/ui/Tabs";
import { order } from "@/lib/order";
import { repoFile } from "@/site.config";
import styles from "./Developers.module.css";
import { examples } from "./examples";
import shared from "./Shared.module.css";

const surface: { term: string; text: ReactNode }[] = [
  {
    term: "OpenAPI contract",
    text: (
      <>
        A test fails when a route and <TextLink href={repoFile("openapi/tract.yaml")}>the contract</TextLink> disagree.
      </>
    ),
  },
  {
    term: "Scoped API keys",
    text: (
      <>
        Each key carries <code>resource:action</code> scopes and is named in the records it signs.
      </>
    ),
  },
  {
    term: "Metrics and traces",
    text: (
      <>
        Prometheus metrics and OpenTelemetry traces, <TextLink href={repoFile("docs/metrics.md")}>documented by name</TextLink>.
        Both are off until you configure them.
      </>
    ),
  },
  {
    term: "Read-only MCP server",
    text: (
      <>
        A model can read and explain the ledger. <TextLink href={repoFile("docs/mcp.md")}>Every tool is a GET</TextLink>,
        so it cannot move a cent.
      </>
    ),
  },
  {
    term: "WebAssembly build",
    text: "The matching engine also compiles for the browser, so a page can reconcile files without uploading them.",
  },
];

export function Developers() {
  return (
    <Section id="developers" ground="mist" labelledBy="developers-title">
      <Container>
        <Enter className={shared.head}>
          <h2 id="developers-title" data-move="write">One Go binary, one contract, your infrastructure.</h2>
          <p data-move="write" style={order(1, 160)}>
            Tract is a headless service. It runs next to your systems, keeps its facts in your PostgreSQL and answers
            over HTTP. The same binary is the command line tool.
          </p>
        </Enter>
        <Architecture />
        <div className={styles.grid}>
          <Enter as="dl" className={styles.surface}>
            {surface.map((s, i) => (
              <div key={s.term} data-move="row" style={order(i)}>
                <dt>{s.term}</dt>
                <dd>{s.text}</dd>
              </div>
            ))}
          </Enter>
          <Tabs
            label="Examples"
            tabs={examples.map((e) => ({ name: e.name, content: <CodeBlock title={e.title} code={e.code} /> }))}
          />
        </div>
      </Container>
    </Section>
  );
}
