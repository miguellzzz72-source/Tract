import type { Metadata } from "next";
import { Shell } from "@/components/shell/Shell";
import { Button } from "@/components/ui/Button";
import { Container } from "@/components/ui/Section";
import styles from "./not-found.module.css";

export const metadata: Metadata = {
  title: "Página não encontrada | Tract",
  description: "Este endereço não corresponde a nenhuma página do site do Tract.",
};

export default function NotFound() {
  return (
    <Shell locale="pt">
      <section className={styles.page} data-ground="black" aria-labelledby="missing-title">
        <Container className={styles.inner}>
          <h1 id="missing-title">Este endereço não tem par.</h1>
          <div className={styles.pair} aria-hidden="true">
            <p className={styles.line}>
              <b>404</b>
              <span>Endereço pedido</span>
            </p>
            <p className={styles.slot}>Nenhuma página</p>
          </div>
          <p className={styles.text}>O link pode ser antigo, ou o endereço foi digitado com algum erro.</p>
          <div className={styles.actions}>
            <Button href="/">Ir para a página inicial</Button>
            <Button href="/en/" variant="outline">
              English site
            </Button>
          </div>
        </Container>
      </section>
    </Shell>
  );
}
