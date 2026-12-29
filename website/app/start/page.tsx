import * as commands from "@/components/start/commands";
import { Guide, Step } from "@/components/start/Guide";
import { TextLink } from "@/components/ui/Button";
import { CodeBlock } from "@/components/ui/CodeBlock";
import { Container } from "@/components/ui/Section";
import { pageMeta } from "@/lib/metadata";
import { mailto, pricingHref, repoFile } from "@/site.config";
import styles from "./page.module.css";

export const metadata = pageMeta({
  title: "Get started",
  description:
    "Reconcile two files offline, run Tract with Docker, then take a first reconciliation from upload to close over the API.",
  path: "/start/",
});

const ways = [
  { href: "#offline", name: "Two files, offline", text: "A report from the command line. No database, no account." },
  { href: "#docker", name: "The service, in Docker", text: "The API, the workers, PostgreSQL and Redis on your machine." },
  { href: "#api", name: "A first close, over the API", text: "Import, match, resolve one finding and close the period." },
];

export default function Start() {
  return (
    <>
      <section className={styles.top} data-ground="black" aria-labelledby="start-title">
        <Container>
          <h1 id="start-title">From two files to a closed period.</h1>
          <nav aria-label="On this page">
            <ul className={styles.ways}>
              {ways.map((w) => (
                <li key={w.href}>
                  <a href={w.href}>
                    <b>{w.name}</b>
                    <span>{w.text}</span>
                  </a>
                </li>
              ))}
            </ul>
          </nav>
        </Container>
      </section>

      <Guide
        id="offline"
        ground="paper"
        title="Reconcile two files offline"
        lead="The command line tool uses the same matching engine as the service. It reads two files, writes one report and never touches the network."
        needs="Git and Go 1.25 or later."
      >
        <Step title="Build the binary" text={<>On Windows, name the output <code>tract.exe</code>.</>}>
          <CodeBlock title="Clone and build" code={commands.build} />
        </Step>
        <Step title="Make two small files" text="Skip this if you already have a statement and a ledger export.">
          <CodeBlock title="Illustrative data, BRL" code={commands.files} />
        </Step>
        <Step
          title="Run it"
          text={
            <>
              Open <code>reconciliation-report.html</code>. Two pairs match and the fee is a finding of high severity.
              The report is written in Brazilian Portuguese today.
            </>
          }
        >
          <CodeBlock title="Reconcile" code={commands.reconcile} />
        </Step>
      </Guide>

      <Guide
        id="docker"
        ground="mist"
        title="Run the service with Docker"
        lead="The development file builds the image from the code you cloned. The first build takes a few minutes. It also publishes ports 80 and 443; remove those lines if something else uses them."
        needs="Docker with Compose, and the clone from the first guide."
      >
        <Step
          title="Start the stack"
          text="By default Tract matches against its own ledger. This small override makes it match against the entries you import, which is what the next guide does."
        >
          <CodeBlock title="Start with an imported ledger" code={commands.compose} />
        </Step>
        <Step
          title="Take the key it made for you"
          text={
            <>
              The first start creates an API key and turns authentication on. The key also stays in{" "}
              <code>tract.json</code>, so keep that file private.
            </>
          }
        >
          <CodeBlock title="Read the key and check the service" code={commands.key} />
        </Step>
        <Step title="Stop it when you are done">
          <CodeBlock title="Stop the stack" code={commands.stop} />
        </Step>
      </Guide>

      <Guide
        id="api"
        ground="paper"
        title="Close a first period over the API"
        lead={
          <>
            The same two files, now with a record of who decided what. Every route is in{" "}
            <TextLink href={repoFile("openapi/tract.yaml")}>the API contract</TextLink>.
          </>
        }
        needs="The running stack, the key, and the two files from the first guide."
      >
        <Step title="Import the ledger side" text="Importing the same file again stores nothing new.">
          <CodeBlock title="Import ledger.csv" code={commands.importLedger} />
        </Step>
        <Step title="Create a source and upload the statement">
          <CodeBlock title="Create and upload" code={commands.createSource} />
        </Step>
        <Step title="Match, then read what is left">
          <CodeBlock title="Match and list findings" code={commands.match} />
          <CodeBlock title="The answer, shortened" code={commands.finding} copy={false} />
        </Step>
        <Step
          title="Resolve the finding and close"
          text="Closing is refused while the finding is open. The fee is still a difference between both sides, so the close also asks for a note."
        >
          <CodeBlock title="Resolve and close" code={commands.closeRun} />
        </Step>
        <Step
          title="Or do it on a page"
          text={
            <>
              Open <code>http://localhost:5004/reconciliation/ui</code> and paste the key. It lists the open findings and
              has the resolve and close actions.
            </>
          }
        />
      </Guide>

      <section className={styles.next} data-ground="mist" aria-labelledby="next-title">
        <Container>
          <h2 id="next-title">Going to production?</h2>
          <p>
            Everything here is free for development, testing and evaluation. Production use is free up to 300 statement lines and 300
            ledger transactions a month; beyond that it needs a commercial licence.{" "}
            <TextLink href={pricingHref}>Compare the plans</TextLink> or{" "}
            <TextLink href={mailto("Commercial licence for Tract")}>write to us</TextLink>.
          </p>
        </Container>
      </section>
    </>
  );
}
