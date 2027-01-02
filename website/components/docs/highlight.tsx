import type { ReactNode } from "react";

type Kind = "note" | "text" | "key" | "mark";

/* A comment starts with # in a shell and in Python, with -- in SQL, and with // in the others. */
const hash = new Set(["bash", "python"]);
const dashes = new Set(["sql"]);
const none = new Set(["text"]);

/**
 * Code in one ink. What a person writes stands out, and the machinery around it steps back:
 * the weight of the grey says it, because colour on this site has another job.
 */
export function highlight(text: string, lang: string): ReactNode {
  if (none.has(lang)) return text;
  const comment = hash.has(lang) ? "(?:^|(?<=\\s))#[^\\n]*" : dashes.has(lang) ? "--[^\\n]*" : "//[^\\n]*";
  const parts = new RegExp(`(${comment})|("(?:[^"\\\\\\n]|\\\\.)*"(?=\\s*:))|("(?:[^"\\\\\\n]|\\\\.)*"|'[^'\\n]*'|\\b\\d[\\d_]*\\b)|([{}()\\[\\];,]|\\\\$)`, "gm");
  const out: ReactNode[] = [];
  let last = 0;
  for (const m of text.matchAll(parts)) {
    const kind: Kind = m[1] !== undefined ? "note" : m[2] !== undefined ? "key" : m[3] !== undefined ? "text" : "mark";
    if (m.index > last) out.push(text.slice(last, m.index));
    out.push(
      <span key={m.index} data-k={kind}>
        {m[0]}
      </span>,
    );
    last = m.index + m[0].length;
  }
  out.push(text.slice(last));
  return out;
}
