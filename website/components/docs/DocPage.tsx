import Link from "next/link";
import { docOf } from "@/lib/docs/content";
import { hrefOf, pages, textOf } from "@/lib/docs/nav";
import { Body } from "./Body";
import { CopyPage } from "./CopyPage";
import styles from "./Docs.module.css";
import { Endpoints } from "./Endpoints";
import { OnThisPage } from "./OnThisPage";
import { PhoneNav } from "./PhoneNav";

export function DocPage({ slug }: { slug: string }) {
  const at = pages.findIndex((p) => p.slug === slug);
  const page = pages[at];
  if (!page) throw new Error(`docs: no page "${slug}"`);
  const doc = docOf(page);
  const before = pages[at - 1];
  const after = pages[at + 1];
  return (
    <>
      <PhoneNav group={page.group} name={page.name} />
      <div className={styles.page}>
        <article className={styles.article}>
          <header className={styles.top}>
            <p className={styles.group}>{page.group}</p>
            <h1>{doc.title}</h1>
            <p className={styles.lead}>{doc.lead}</p>
          </header>
          <div className={styles.body}>
            <Body blocks={doc.blocks} />
            {doc.endpoints && <Endpoints endpoints={doc.endpoints} />}
          </div>
          <nav className={styles.turn} aria-label="Outras páginas">
            {before && (
              <Link href={hrefOf(before.slug)} rel="prev">
                <span>Anterior</span>
                <b>{before.name}</b>
              </Link>
            )}
            {after && (
              <Link href={hrefOf(after.slug)} rel="next">
                <span>Próxima</span>
                <b>{after.name}</b>
              </Link>
            )}
          </nav>
        </article>
        <aside className={styles.aside}>
          {doc.headings.length > 0 && <OnThisPage headings={doc.headings} />}
          <CopyPage href={textOf(page)} />
        </aside>
      </div>
    </>
  );
}
