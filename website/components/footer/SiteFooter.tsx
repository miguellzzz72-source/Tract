import Link from "next/link";
import { Mark, Wordmark } from "@/components/brand/Mark";
import { MotionSwitch } from "@/components/motion/MotionSwitch";
import { mailto, navLinks, repoFile, site, startHref } from "@/site.config";
import styles from "./SiteFooter.module.css";

const groups = [
  { title: "Site", links: [...navLinks, { label: "Get started", href: startHref }, { label: "Try in the browser", href: "/try/" }] },
  {
    title: "Source",
    links: [
      { label: "GitHub", href: site.repo },
      { label: "API contract", href: repoFile("openapi/tract.yaml") },
      { label: "Licence", href: repoFile("LICENSE.md") },
    ],
  },
  { title: "Contact", links: [{ label: site.email, href: mailto("Tract") }] },
];

export function SiteFooter() {
  return (
    <footer className={styles.footer} data-ground="black">
      <div className={styles.inner}>
        <Link href="/" className={styles.brand} aria-label="Tract home">
          <Mark className={styles.mark} />
          <Wordmark className={styles.word} />
        </Link>
        <nav className={styles.groups} aria-label="Footer">
          {groups.map((g) => (
            <div key={g.title}>
              <h2>{g.title}</h2>
              <ul>
                {g.links.map((l) => (
                  <li key={l.href}>
                    {l.href.startsWith("/") && l.href !== "/try/" ? <Link href={l.href}>{l.label}</Link> : <a href={l.href}>{l.label}</a>}
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </nav>
        <div className={styles.legal}>
          <p>
            Source-available under the Business Source License 1.1. Free for development, testing and evaluation.
            Production use needs a commercial licence. Converts to Apache 2.0 on 7 December 2030.
          </p>
          <MotionSwitch />
        </div>
      </div>
    </footer>
  );
}
