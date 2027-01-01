import { lexer, type Token } from "marked";

/**
 * The guides are Markdown with three blocks of their own, opened and closed with `:::`:
 *   :::abas     one code block for each language       :::passos   a numbered step for each ###
 *   :::nota     something worth knowing
 * A code fence says its language and then its title. `resposta` and `corpo` are not languages:
 * an answer is set on the white paper, and what is sent is on the graphite.
 */
export type Code = { kind: "code"; lang: string; title: string; answer: boolean; status?: string; text: string };
export type Step = { title: string; id: string; body: Block[] };
export type Block =
  | { kind: "prose"; tokens: Token[] }
  | { kind: "heading"; text: string; id: string }
  | { kind: "tabs"; codes: Code[] }
  | { kind: "steps"; steps: Step[] }
  | { kind: "note"; body: Block[] }
  | Code;

export const slugOf = (text: string) =>
  text.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");

/* cURL and the name of a file are written as they are. */
export const nameOf = (title: string) => (title === "cURL" || title.includes(".") ? title : title.replace(/^./, (c) => c.toUpperCase()));

function code(info = "", text: string): Code {
  const [lang = "text", ...rest] = info.split(" ");
  const title = rest.join(" ");
  const answer = /^resposta\b/.exec(title);
  return { kind: "code", lang, text, answer: Boolean(answer), title: answer ? "Resposta" : nameOf(title), status: answer ? title.slice(9) : undefined };
}

/** Cuts the text at the `:::` blocks. They nest: tabs go inside steps. */
function cut(text: string): (string | { name: string; text: string })[] {
  const parts: (string | { name: string; text: string })[] = [];
  let plain: string[] = [];
  let open: { name: string; lines: string[]; depth: number } | null = null;
  let fenced = false;
  for (const line of text.split("\n")) {
    if (line.startsWith("```")) fenced = !fenced;
    const mark = fenced ? null : /^:::(\w*)\s*$/.exec(line);
    if (!open) {
      if (mark?.[1]) {
        parts.push(plain.join("\n"));
        plain = [];
        open = { name: mark[1], lines: [], depth: 0 };
      } else plain.push(line);
      continue;
    }
    if (mark?.[1]) open.depth += 1;
    else if (mark && open.depth > 0) open.depth -= 1;
    else if (mark) {
      parts.push({ name: open.name, text: open.lines.join("\n") });
      open = null;
      continue;
    }
    open.lines.push(line);
  }
  if (open) throw new Error(`docs: ":::${open.name}" is not closed`);
  parts.push(plain.join("\n"));
  return parts;
}

function plainBlocks(text: string): Block[] {
  const blocks: Block[] = [];
  let prose: Token[] = [];
  const flush = () => {
    if (prose.length > 0) blocks.push({ kind: "prose", tokens: prose });
    prose = [];
  };
  for (const token of lexer(text)) {
    if (token.type === "space") continue;
    if (token.type === "code") {
      flush();
      blocks.push(code(token.lang, token.text));
    } else if (token.type === "heading" && token.depth === 2) {
      flush();
      blocks.push({ kind: "heading", text: token.text, id: slugOf(token.text) });
    } else prose.push(token);
  }
  flush();
  return blocks;
}

function steps(text: string): Step[] {
  return text.split(/^### /m).slice(1).map((part) => {
    const end = part.indexOf("\n");
    const title = part.slice(0, end).trim();
    return { title, id: slugOf(title), body: parse(part.slice(end + 1)) };
  });
}

export function parse(text: string): Block[] {
  return cut(text).flatMap((part): Block[] => {
    if (typeof part === "string") return part.trim() ? plainBlocks(part) : [];
    if (part.name === "abas") return [{ kind: "tabs", codes: plainBlocks(part.text).filter((b): b is Code => b.kind === "code") }];
    if (part.name === "passos") return [{ kind: "steps", steps: steps(part.text) }];
    if (part.name === "nota") return [{ kind: "note", body: parse(part.text) }];
    throw new Error(`docs: there is no ":::${part.name}"`);
  });
}
