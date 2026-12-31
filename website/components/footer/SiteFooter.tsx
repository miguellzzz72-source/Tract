import Link from "next/link";
import { Mark, Wordmark } from "@/components/brand/Mark";
import { MotionSwitch } from "@/components/motion/MotionSwitch";
import { type Locale, shell } from "@/lib/shell";
import styles from "./SiteFooter.module.css";

export function SiteFooter({ locale }: { locale: Locale }) {
  const text = shell[locale];
  return (
    <footer className={styles.footer} data-ground="black">
      <div className={styles.inner}>
        <Link href={text.home} className={styles.brand} aria-label={text.homeLabel}>
          <Mark className={styles.mark} />
          <Wordmark className={styles.word} />
        </Link>
        <nav className={styles.groups} aria-label={text.footerLabel}>
          {text.footer.map((g) => (
            <div key={g.title}>
              <h2>{g.title}</h2>
              <ul>
                {g.links.map((l) => (
                  <li key={l.href}>
                    {l.href.startsWith("/") ? <Link href={l.href}>{l.label}</Link> : <a href={l.href}>{l.label}</a>}
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </nav>
        <div className={styles.legal}>
          <p>{text.legal}</p>
          <MotionSwitch label={text.motion} />
        </div>
      </div>
    </footer>
  );
}
