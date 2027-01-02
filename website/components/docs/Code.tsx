import { CopyButton } from "@/components/ui/CopyButton";
import type { Code as CodeData } from "@/lib/docs/parse";
import type { Locale } from "@/lib/shell";
import styles from "./Code.module.css";
import { highlight } from "./highlight";

const names: Record<string, string> = { bash: "Terminal", ts: "TypeScript", js: "JavaScript", python: "Python", go: "Go", java: "Java", csharp: "C#", php: "PHP", sql: "SQL", json: "JSON", text: "Texto" };
export const titleOf = (code: CodeData) => code.title || names[code.lang] || code.lang;

export function Lines({ code }: { code: CodeData }) {
  return (
    /* Focusable so a keyboard can scroll it sideways. */
    <pre className={styles.lines} tabIndex={0} role="region" aria-label={titleOf(code)} translate="no">
      <code>{highlight(code.text, code.lang)}</code>
    </pre>
  );
}

/** What is sent is on the graphite, and what comes back is on white paper: the two papers of Tract. */
export function Code({ code, locale = "pt" }: { code: CodeData; locale?: Locale }) {
  return (
    <figure className={styles.block} data-answer={code.answer || undefined} data-ground={code.answer ? undefined : "carbon"}>
      <figcaption className={styles.head}>
        <span>{titleOf(code)}</span>
        {code.status && <span className={styles.status}>{code.status}</span>}
        <CopyButton text={code.text} label={titleOf(code)} locale={locale} />
      </figcaption>
      <Lines code={code} />
    </figure>
  );
}
