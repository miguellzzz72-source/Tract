import Link from "next/link";
import { Mark, Wordmark } from "@/components/brand/Mark";
import { MotionSwitch } from "@/components/motion/MotionSwitch";
import { Button } from "@/components/ui/Button";
import { navLinks, site, startHref } from "@/site.config";
import { MobileMenu } from "./MobileMenu";
import { NavLink } from "./NavLink";
import styles from "./SiteNav.module.css";

export function SiteNav() {
  return (
    <header className={styles.bar} data-ground="black">
      <div className={styles.inner}>
        <Link href="/" className={styles.brand} aria-label="Tract home">
          <Mark className={styles.mark} />
          <Wordmark className={styles.word} />
        </Link>
        <nav className={styles.links} aria-label="Main">
          <ul>
            {navLinks.map((l) => (
              <li key={l.href}>
                <NavLink href={l.href}>{l.label}</NavLink>
              </li>
            ))}
          </ul>
        </nav>
        <div className={styles.actions}>
          <div className={styles.motion}>
            <MotionSwitch />
          </div>
          <a href={site.repo} className={styles.repo}>
            GitHub
          </a>
          <Button href={startHref} size="s">
            Get started
          </Button>
        </div>
        <MobileMenu />
      </div>
    </header>
  );
}
