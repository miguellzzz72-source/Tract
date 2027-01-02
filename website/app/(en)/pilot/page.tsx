import { Guide, Step } from "@/components/start/Guide";
import { Button, TextLink } from "@/components/ui/Button";
import { CodeBlock } from "@/components/ui/CodeBlock";
import { Container } from "@/components/ui/Section";
import { pageMeta } from "@/lib/metadata";
import { mailto, pilotHref, repoFile, sampleHref, startHref } from "@/site.config";
import styles from "./page.module.css";

export const metadata = pageMeta({
  title: "Run a pilot",
  description:
    "Run Tract for two weeks beside the reconciliation you already have, on your own machines and with copies of your data. Nothing moves, and it costs nothing.",
  path: pilotHref,
});

const ask = mailto("Tract pilot");

const terms = [
  {
    term: "It cannot move money",
    text: "Tract reads what your provider reports and what your ledger says. A correction is a draft, and posting it is up to you.",
  },
  {
    term: "Your data stays with you",
    text: "It runs on your machine or in your cloud account. We do not receive your files, and we do not ask for them.",
  },
  {
    term: "It leaves without a trace",
    text: "Nothing in your system calls it or waits for it. Stop the containers and everything is as it was.",
  },
  {
    term: "The pilot is free",
    text: "If you want it in production afterwards, we agree on a licence by volume, in your currency and in writing.",
  },
  {
    term: "You would be early",
    text: "Tract is young and holds no certification. You talk to who writes it, and what your case needs is what gets built next.",
  },
];

export default function Pilot() {
  return (
    <>
      <section className={styles.top} data-ground="black" aria-labelledby="pilot-title">
        <Container>
          <h1 id="pilot-title">Two weeks beside what you run today.</h1>
          <p>
            Nobody swaps a system that touches money on a promise. So do not swap anything. Give Tract copies of the same
            data, let both close the same days, and compare what each one saw.
          </p>
          <div className={styles.actions}>
            <Button href={ask}>Ask for a pilot</Button>
            <Button href={sampleHref} variant="outline">
              See it on sample data
            </Button>
          </div>
        </Container>
      </section>

      <Guide
        id="how"
        ground="paper"
        title="How the two weeks go"
        lead="One flow, in parallel, with an end date. The question is a simple one: does it find something that your process let through?"
        needs="one provider statement, the matching export from your system, and someone who can run Docker."
      >
        <Step
          title="Choose the account nobody likes to close"
          text="One provider or one bank account is enough. The best candidate is the one with a spreadsheet that only one person understands."
        />
        <Step
          title="Reconcile last month first"
          text="Two files and one command, offline. It takes a few minutes, and you already know the right answer, so you can tell whether to go on."
        >
          <CodeBlock title="On your machine" code="tract reconcile statement.csv ledger.csv --lang en" />
        </Step>
        <Step
          title="Let it run beside the real thing"
          text={
            <>
              Start the service <TextLink href={`${startHref}#docker`}>with Docker</TextLink> and send it copies each day: a
              statement file, or rows over <TextLink href={repoFile("openapi/tract.yaml")}>the API</TextLink>. Your current
              process stays in charge.
            </>
          }
        />
        <Step
          title="Compare the two"
          text="Every case shows the lines of both sides that prove it. We go through the results with you by email, from the kinds and the counts, without your data."
        />
        <Step
          title="Keep it or stop"
          text="If it found nothing that you had missed, your process is good and now you know it. Say so and we are done."
        />
      </Guide>

      <section className={styles.terms} data-ground="mist" aria-labelledby="terms-title">
        <Container>
          <h2 id="terms-title">What you can hold us to</h2>
          <dl>
            {terms.map((t) => (
              <div key={t.term}>
                <dt>{t.term}</dt>
                <dd>{t.text}</dd>
              </div>
            ))}
          </dl>
          <Button href={ask}>Ask for a pilot</Button>
        </Container>
      </section>
    </>
  );
}
