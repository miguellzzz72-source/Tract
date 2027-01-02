import Link from "next/link";
import { Body } from "@/components/docs/Body";
import prose from "@/components/docs/Docs.module.css";
import { Button } from "@/components/ui/Button";
import { Container } from "@/components/ui/Section";
import { allArticles, articleOf } from "@/lib/articles";
import type { Locale } from "@/lib/shell";
import { sampleHref, signUpHref } from "@/site.config";
import styles from "./Articles.module.css";
import { dayOf, words } from "./words";

/** One article, on the sheet of paper. Its tables of results are the figure. */
export function ArticlePage({ locale, slug }: { locale: Locale; slug: string }) {
  const article = articleOf(locale, slug);
  const say = words[locale];
  const other: Locale = locale === "pt" ? "en" : "pt";
  const rest = allArticles(locale).filter((a) => a.slug !== slug);
  return (
    <article>
      <header className={styles.top} data-ground="black">
        <Container>
          <h1>{article.title}</h1>
          <p className={styles.lead}>{article.lead}</p>
          <p className={styles.facts}>
            <time dateTime={article.date}>{dayOf(article.date, locale)}</time>
            <span>{say.minutes(article.minutes)}</span>
            <Link href={article.paths[other]} lang={other === "pt" ? "pt-BR" : "en"} hrefLang={other === "pt" ? "pt-BR" : "en"}>
              {say.other}
            </Link>
          </p>
        </Container>
      </header>
      <div className={styles.sheet} data-ground="paper">
        <Container>
          <div className={`${prose.body} ${styles.text}`}>
            <Body blocks={article.blocks} locale={locale} />
          </div>
          <footer className={styles.end}>
            <p>{say.end}</p>
            <Button href={locale === "pt" ? signUpHref : sampleHref}>{locale === "pt" ? "Criar conta grátis" : "See it find three"}</Button>
            {rest.map((a) => (
              <Link key={a.slug} href={a.href} className={styles.next}>
                <span>{say.more}</span>
                <b>{a.title}</b>
              </Link>
            ))}
          </footer>
        </Container>
      </div>
    </article>
  );
}
