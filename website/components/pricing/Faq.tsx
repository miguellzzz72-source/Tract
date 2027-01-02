import type { ReactNode } from "react";
import { Enter } from "@/components/motion/Enter";
import { TextLink } from "@/components/ui/Button";
import { order } from "@/lib/order";
import { mailto, pilotHref, repoFile, signUpHref, site, startHref } from "@/site.config";
import styles from "./Faq.module.css";

export type Question = { q: string; a: ReactNode };

const questions: Question[] = [
  {
    q: "What does source-available mean here?",
    a: (
      <>
        You can read, copy, change and redistribute the code, and use it for development, testing and evaluation. The{" "}
        <TextLink href={repoFile("LICENSE.md")}>Business Source License 1.1</TextLink> does not allow production use without a commercial licence. On 7 December 2030 this version converts to Apache 2.0.
      </>
    ),
  },
  {
    q: "Is there a hosted version?",
    a: (
      <>
        Yes, in Portuguese. <TextLink href={signUpHref}>Create an account</TextLink>, upload a bank statement and a sales
        spreadsheet, and read the result in the browser. Or run Tract on your own infrastructure.
      </>
    ),
  },
  {
    q: "Can I sign up or pay online?",
    a: (
      <>
        The hosted version is a test version in Portuguese, with a free plan and paid plans settled by Pix, the Brazilian
        instant payment. It is made for companies in Brazil. Anywhere else, or for a licence to run Tract yourself, write to{" "}
        <TextLink href={mailto("Commercial licence for Tract")}>{site.email}</TextLink> with your monthly volume and your
        providers.
      </>
    ),
  },
  {
    q: "Does the Free plan cover production on my own servers?",
    a: "Production use needs a commercial licence from the licensor. If your volume fits in 300 lines a month, write first and get the terms in writing.",
  },
  {
    q: "What counts as a line?",
    a: "One unique statement line that Tract accepts through an upload, a pull or a push. Sending the same line again does not count twice. Ledger entries are not metered.",
  },
  {
    q: "What happens above the included lines?",
    a: "Free stops accepting new lines and answers with a clear error. Starter and Pro keep working, and each extra line is charged at the plan’s rate.",
  },
  {
    q: "Does Tract move or hold my money?",
    a: "No. It reads what your providers report and records what your ledger says. A correction is prepared as a draft and posting it is always a separate step.",
  },
  {
    q: "Which certifications does Tract hold?",
    a: "None today. The code is public, so your team can review what it does before it runs.",
  },
  {
    q: "How do I evaluate it before I write?",
    a: (
      <>
        Reconcile two files offline, then run the service with Docker. <TextLink href={startHref}>The guide</TextLink> has
        every command. Then <TextLink href={pilotHref}>run it beside what you have</TextLink> for two weeks.
      </>
    ),
  },
];

export function QuestionList({ title, items }: { title: string; items: Question[] }) {
  return (
    <Enter className={styles.grid}>
      <h2 id="faq-title" data-move="write">{title}</h2>
      <div>
        {items.map((x, i) => (
          <details key={x.q} className={styles.item} data-move="row" style={order(i)}>
            <summary>{x.q}</summary>
            <p>{x.a}</p>
          </details>
        ))}
      </div>
    </Enter>
  );
}

export function Faq() {
  return <QuestionList title="Straight answers." items={questions} />;
}
