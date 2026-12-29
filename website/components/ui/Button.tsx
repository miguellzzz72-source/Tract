import Link from "next/link";
import type { ReactNode } from "react";
import styles from "./Button.module.css";

const isExternal = (href: string) => /^(https?:|mailto:)/.test(href);

function Anchor({ href, className, children }: { href: string; className?: string; children: ReactNode }) {
  return isExternal(href) ? (
    <a className={className} href={href}>
      {children}
    </a>
  ) : (
    <Link className={className} href={href}>
      {children}
    </Link>
  );
}

type ButtonProps = {
  href: string;
  children: ReactNode;
  variant?: "solid" | "outline";
  size?: "m" | "s";
  className?: string;
};

/** Every button on the marketing pages is a destination, so it renders a link. */
export function Button({ variant = "solid", size = "m", className, ...rest }: ButtonProps) {
  const cls = [styles.button, styles[variant], size === "s" && styles.s, className];
  return <Anchor className={cls.filter(Boolean).join(" ")} {...rest} />;
}

/** Inline link with a drawn underline. */
export function TextLink(props: { href: string; children: ReactNode }) {
  return <Anchor className={styles.text} {...props} />;
}
