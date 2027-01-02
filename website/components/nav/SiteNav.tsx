import Link from "next/link";
import { Mark, Wordmark } from "@/components/brand/Mark";
import { Button } from "@/components/ui/Button";
import { type Locale, shell } from "@/lib/shell";
import { MobileMenu } from "./MobileMenu";
import { NavLink } from "./NavLink";
import styles from "./SiteNav.module.css";

export function SiteNav({ locale }: { locale: Locale }) {
  const text = shell[locale];
  return (
    <header className={styles.bar} data-ground="black">
      <div className={styles.inner}>
        <Link href={text.home} className={styles.brand} aria-label={text.homeLabel}>
          <Mark className={styles.mark} />
          <Wordmark className={styles.word} />
        </Link>
        <nav className={styles.links} aria-label={text.navLabel}>
          <ul>
            {text.nav.map((l) => (
              <li key={l.href}>
                <NavLink href={l.href} within={l.within}>{l.label}</NavLink>
              </li>
            ))}
          </ul>
        </nav>
        <div className={styles.actions}>
          <Link href={text.other.href} lang={text.other.lang} hrefLang={text.other.lang} className={styles.signIn}>
            {text.other.label}
          </Link>
          <a href={text.signIn.href} className={styles.signIn}>
            {text.signIn.label}
          </a>
          <Button href={text.action.href} size="s">
            {text.action.label}
          </Button>
        </div>
        <MobileMenu locale={locale} />
      </div>
    </header>
  );
}
