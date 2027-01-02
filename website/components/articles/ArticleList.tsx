import Link from "next/link";
import { Container } from "@/components/ui/Section";
import { allArticles } from "@/lib/articles";
import type { Locale } from "@/lib/shell";
import styles from "./Articles.module.css";
import { dayOf, words } from "./words";

export function ArticleList({ locale }: { locale: Locale }) {
  const say = words[locale];
  return (
    <>
      <header className={styles.top} data-ground="black">
        <Container>
          <h1>{say.title}</h1>
          <p className={styles.lead}>{say.lead}</p>
        </Container>
      </header>
      <div className={styles.sheet} data-ground="paper">
        <Container>
          <ul className={styles.list}>
            {allArticles(locale).map((a) => (
              <li key={a.slug}>
                <Link href={a.href}>
                  <h2>{a.title}</h2>
                  <p>{a.lead}</p>
                  <p className={styles.facts}>
                    <time dateTime={a.date}>{dayOf(a.date, locale)}</time>
                    <span>{say.minutes(a.minutes)}</span>
                  </p>
                </Link>
              </li>
            ))}
          </ul>
        </Container>
      </div>
    </>
  );
}
