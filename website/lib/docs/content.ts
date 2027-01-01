import { readFileSync } from "node:fs";
import path from "node:path";
import { mailto, signUpHref, site } from "@/site.config";
import { type DocPage, hrefOf, pages } from "./nav";
import { type Block, nameOf, parse } from "./parse";
import { type Endpoint, isReference, reference, referenceText } from "./reference";

const root = process.cwd();
/* The address of the hosted API, and the version of the libraries that is in this repository. */
const api = new URL(signUpHref).origin;
const sdk: string = JSON.parse(readFileSync(path.join(root, "../sdk/typescript/package.json"), "utf8")).version;

export type Heading = { id: string; text: string; steps: { id: string; text: string }[] };
export type Doc = { title: string; lead: string; text: string; blocks: Block[]; endpoints: Endpoint[] | null; headings: Heading[] };

function read(page: DocPage) {
  const raw = readFileSync(path.join(root, "content/docs", `${page.file}.md`), "utf8").replaceAll("\r\n", "\n");
  const head = /^---\n([\s\S]*?)\n---\n/.exec(raw);
  const field = (name: string) => new RegExp(`^${name}: (.+)$`, "m").exec(head?.[1] ?? "")?.[1] ?? "";
  const text = raw
    .slice(head?.[0].length ?? 0)
    .replaceAll("{{api}}", api)
    .replaceAll("{{sdk}}", sdk)
    .replaceAll("(signup:)", `(${signUpHref})`)
    .replaceAll("(mailto:)", `(${mailto("Licença do Tract")})`);
  return { title: field("title"), lead: field("lead"), text };
}

function headingsOf(blocks: Block[]): Heading[] {
  const list: Heading[] = [];
  for (const b of blocks) {
    if (b.kind === "heading") list.push({ id: b.id, text: b.text, steps: [] });
    if (b.kind !== "steps") continue;
    const steps = b.steps.map((s) => ({ id: s.id, text: s.title }));
    /* A page may open with its steps. Then they are the parts of the page. */
    const above = list.at(-1);
    if (above) above.steps.push(...steps);
    else list.push(...steps.map((s) => ({ ...s, steps: [] })));
  }
  return list;
}

export function docOf(page: DocPage): Doc {
  const { title, lead, text } = read(page);
  const blocks = parse(text);
  const endpoints = isReference(page.slug) ? reference(page.slug) : null;
  const headings = [...headingsOf(blocks), ...(endpoints ?? []).filter((e) => e.first).map((e) => ({ id: e.groupId, text: e.group, steps: [] }))];
  return { title, lead, text, blocks, endpoints, headings };
}

/** What "Copiar página" copies and docs/md/ serves: the guide without the marks that only the site reads. */
export function plainText(page: DocPage): string {
  const { title, lead, text, endpoints } = docOf(page);
  const body = text
    .replace(/^:::\w*\n?/gm, "")
    .replace(/^```(\w+) (.+)$/gm, (_, lang: string, name: string) => `${nameOf(name)}:\n\`\`\`${lang}`)
    .replace(/\]\((\/[^)]*)\)/g, (_, href: string) => `](${site.url}${href})`);
  const calls = endpoints ? `\n\n${referenceText(endpoints)}` : "";
  return `# ${title}\n\n${lead}\n\nFonte: ${site.url}${hrefOf(page.slug)}\n\n${body.trim()}${calls}\n`;
}

/** One entry for each part of a page, so a search lands on the part and not on the top. */
export function searchIndex() {
  return pages.flatMap((page) => {
    const doc = docOf(page);
    const href = hrefOf(page.slug);
    const words = (s: string) => s.replace(/^:::.*$/gm, " ").replace(/[`*|[\]#>]/g, " ").replace(/\s+/g, " ").trim();
    const [intro = "", ...parts] = doc.text.split(/^#{2,3} /m);
    return [
      { title: doc.title, page: page.group, href, text: words(`${doc.lead} ${intro}`).slice(0, 600) },
      ...parts.map((part) => {
        const [name = ""] = part.split("\n");
        const id = [...doc.headings, ...doc.headings.flatMap((h) => h.steps)].find((h) => h.text === name.trim())?.id;
        return { title: name.trim(), page: doc.title, href: id ? `${href}#${id}` : href, text: words(part.slice(name.length)).slice(0, 600) };
      }),
      ...(doc.endpoints ?? []).map((e) => ({ title: e.says.replace(/\.$/, ""), page: `${e.method} ${e.path}`, href: `${href}#${e.id}`, text: e.library })),
    ];
  });
}
