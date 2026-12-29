import type { ReactNode } from "react";
import { Enter } from "@/components/motion/Enter";
import { TextLink } from "@/components/ui/Button";
import { order } from "@/lib/order";
import { mailto, repoFile, site, startHref } from "@/site.config";
import styles from "./Faq.module.css";

const questions: { q: string; a: ReactNode }[] = [
  {
    q: "What does source-available mean here?",
    a: (
      <>
        You can read, copy, change and redistribute the code, and use it for development, testing and evaluation. The{" "}
        <TextLink href={repoFile("LICENSE.md")}>Business Source License 1.1</TextLink> allows production use without a
        commercial licence only up to 300 statement lines and 300 ledger transactions a month, and never to offer Tract to
        others as a service. On 7 December 2030 this version converts to Apache 2.0.
      </>
    ),
  },
  {
    q: "Is there a hosted version?",
    a: "No. You run Tract on your own infrastructure, on every plan. One deployment serves one organization.",
  },
  {
    q: "Can I sign up or pay online?",
    a: (
      <>
        Not today. Write to <TextLink href={mailto("Commercial licence for Tract")}>{site.email}</TextLink> with your
        monthly volume and your providers, and the licence is arranged from there.
      </>
    ),
  },
  {
    q: "Does the Free plan cover production?",
    a: "Yes, up to 300 unique statement lines and 300 ledger transactions a calendar month, counting your affiliates and every deployment, as long as you do not offer Tract to others as a service.",
  },
  {
    q: "What counts as a line?",
    a: "One unique statement line that Tract accepts through an upload, a pull or a push. Sending the same line again does not count twice. Plans do not meter ledger entries; only the free production limit counts them.",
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
        every command.
      </>
    ),
  },
];

export function Faq() {
  return (
    <Enter className={styles.grid}>
      <h2 id="faq-title" data-move="write">Straight answers.</h2>
      <div>
        {questions.map((x, i) => (
          <details key={x.q} className={styles.item} data-move="row" style={order(i)}>
            <summary>{x.q}</summary>
            <p>{x.a}</p>
          </details>
        ))}
      </div>
    </Enter>
  );
}
