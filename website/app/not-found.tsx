import type { Metadata } from "next";
import { Button } from "@/components/ui/Button";
import { Container } from "@/components/ui/Section";
import { startHref } from "@/site.config";
import styles from "./not-found.module.css";

export const metadata: Metadata = {
  title: "Page not found",
  description: "This address does not match any page on the Tract website.",
};

export default function NotFound() {
  return (
    <section className={styles.page} data-ground="black" aria-labelledby="missing-title">
      <Container className={styles.inner}>
        <h1 id="missing-title">This address has no match.</h1>
        <div className={styles.pair} aria-hidden="true">
          <p className={styles.line}>
            <b>404</b>
            <span>Address requested</span>
          </p>
          <p className={styles.slot}>No page</p>
        </div>
        <p className={styles.text}>The link may be old, or the address may have a typo.</p>
        <div className={styles.actions}>
          <Button href="/">Go to the home page</Button>
          <Button href={startHref} variant="outline">
            Get started
          </Button>
        </div>
      </Container>
    </section>
  );
}
