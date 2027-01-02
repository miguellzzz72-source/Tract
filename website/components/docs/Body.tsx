import type { Token, Tokens } from "marked";
import { Fragment, type ReactNode } from "react";
import { TextLink } from "@/components/ui/Button";
import type { Locale } from "@/lib/shell";
import type { Block } from "@/lib/docs/parse";
import styles from "./Body.module.css";
import { Code, Lines, titleOf } from "./Code";
import { CodeTabs } from "./CodeTabs";

function inline(tokens: Token[] | undefined): ReactNode {
  return tokens?.map((t, i) => {
    if (t.type === "strong") return <strong key={i}>{inline(t.tokens)}</strong>;
    if (t.type === "codespan") return <code key={i}>{(t as Tokens.Codespan).text}</code>;
    if (t.type === "link") return <TextLink key={i} href={(t as Tokens.Link).href}>{inline(t.tokens)}</TextLink>;
    if ("tokens" in t && t.tokens) return <Fragment key={i}>{inline(t.tokens)}</Fragment>;
    return <Fragment key={i}>{"text" in t ? String(t.text) : ""}</Fragment>;
  });
}

function Prose({ tokens }: { tokens: Token[] }) {
  return tokens.map((t, i) => {
    if (t.type === "list") {
      return (
        <ul key={i}>
          {(t as Tokens.List).items.map((item, j) => (
            <li key={j}>{inline(item.tokens)}</li>
          ))}
        </ul>
      );
    }
    if (t.type === "table") {
      const { header, rows } = t as Tokens.Table;
      return (
        <div key={i} className={styles.table} tabIndex={0} role="region" aria-label={header.map((h) => h.text).join(", ")}>
          <table>
            <thead>
              <tr>
                {header.map((h, j) => (
                  <th key={j} scope="col">
                    {inline(h.tokens)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((row, j) => (
                <tr key={j}>
                  {row.map((cell, k) => (
                    <td key={k}>{inline(cell.tokens)}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      );
    }
    if (t.type === "paragraph") return <p key={i}>{inline(t.tokens)}</p>;
    /* A guide that uses something else should not lose it in silence. */
    throw new Error(`docs: nothing draws a "${t.type}" yet`);
  });
}

/** A heading that is also its own address. */
export function Anchor({ id, children }: { id: string; children: ReactNode }) {
  return (
    <a className={styles.anchor} href={`#${id}`}>
      {children}
    </a>
  );
}

export function Body({ blocks, locale = "pt" }: { blocks: Block[]; locale?: Locale }) {
  return blocks.map((b, i) => {
    if (b.kind === "prose") return <Prose key={i} tokens={b.tokens} />;
    if (b.kind === "code") return <Code key={i} code={b} locale={locale} />;
    if (b.kind === "tabs") return <CodeTabs key={i} tabs={b.codes.map((c) => ({ name: titleOf(c), text: c.text, lines: <Lines code={c} /> }))} />;
    if (b.kind === "heading") {
      return (
        <h2 key={i} id={b.id}>
          <Anchor id={b.id}>{b.text}</Anchor>
        </h2>
      );
    }
    if (b.kind === "note") {
      return (
        <aside key={i} className={styles.note}>
          <Body blocks={b.body} locale={locale} />
        </aside>
      );
    }
    return (
      <ol key={i} className={styles.steps}>
        {b.steps.map((s) => (
          <li key={s.id}>
            <h3 id={s.id}>
              <Anchor id={s.id}>{s.title}</Anchor>
            </h3>
            <Body blocks={s.body} locale={locale} />
          </li>
        ))}
      </ol>
    );
  });
}
