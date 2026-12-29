import type { ReactNode } from "react";
import styles from "./Section.module.css";

type SectionProps = {
  id?: string;
  ground: "black" | "mist" | "paper";
  labelledBy?: string;
  children: ReactNode;
};

export function Section({ id, ground, labelledBy, children }: SectionProps) {
  return (
    <section id={id} data-ground={ground} aria-labelledby={labelledBy} className={styles.section}>
      {children}
    </section>
  );
}

export function Container({ children, className }: { children: ReactNode; className?: string }) {
  return <div className={[styles.container, className].filter(Boolean).join(" ")}>{children}</div>;
}
