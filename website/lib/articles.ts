import { readFileSync } from "node:fs";
import path from "node:path";
import { type Block, parse } from "./docs/parse";
import type { Locale } from "./shell";

/** An article is one text in two languages, content/articles/<language>/<slug>.md. The newest comes first. */
const articles: Record<Locale, string>[] = [
  { pt: "somar-ate-bater", en: "adding-until-it-fits" },
  { pt: "vinte-compras", en: "twenty-purchases" },
  { pt: "venda-paga", en: "paid-sale" },
];

export const articlesHome: Record<Locale, string> = { pt: "/artigos/", en: "/en/articles/" };
export const articleHref = (locale: Locale, slug: string) => `${articlesHome[locale]}${slug}/`;
export const slugsOf = (locale: Locale) => articles.map((a) => a[locale]);

export type Article = { slug: string; href: string; title: string; lead: string; date: string; minutes: number; blocks: Block[]; paths: Record<Locale, string> };

export function articleOf(locale: Locale, slug: string): Article {
  const pair = articles.find((a) => a[locale] === slug);
  if (!pair) throw new Error(`articles: no "${slug}" in ${locale}`);
  const raw = readFileSync(path.join(process.cwd(), "content/articles", locale, `${slug}.md`), "utf8").replaceAll("\r\n", "\n");
  const head = /^---\n([\s\S]*?)\n---\n/.exec(raw);
  const field = (name: string) => new RegExp(`^${name}: (.+)$`, "m").exec(head?.[1] ?? "")?.[1] ?? "";
  const text = raw.slice(head?.[0].length ?? 0);
  return {
    slug,
    href: articleHref(locale, slug),
    title: field("title"),
    lead: field("lead"),
    date: field("date"),
    minutes: Math.max(1, Math.round(text.split(/\s+/).length / 200)),
    blocks: parse(text),
    paths: { pt: articleHref("pt", pair.pt), en: articleHref("en", pair.en) },
  };
}

export const allArticles = (locale: Locale) => slugsOf(locale).map((slug) => articleOf(locale, slug));
