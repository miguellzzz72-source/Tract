import type { Locale } from "@/lib/shell";
import styles from "./CodeBlock.module.css";
import { CopyButton } from "./CopyButton";

type Props = {
  /** Names the block for people and for the copy button. */
  title: string;
  code: string;
  /** Pass false for output nobody pastes. */
  copy?: boolean;
  /** Prose wraps; code scrolls sideways. */
  prose?: boolean;
  locale?: Locale;
};

/** Code on graphite. Comment lines are dimmed; nothing else is coloured. */
export function CodeBlock({ title, code, copy = true, prose, locale }: Props) {
  return (
    <figure className={styles.block} data-ground="carbon">
      <figcaption className={styles.head}>
        <span>{title}</span>
        {copy && <CopyButton text={code} label={title} locale={locale} />}
      </figcaption>
      {/* Focusable so a keyboard can scroll it sideways. */}
      <pre className={prose ? `${styles.code} ${styles.prose}` : styles.code} tabIndex={0} role="region" aria-label={title} translate="no">
        <code>
          {code.split("\n").map((line, i) => (
            <span key={i} className={/^\s*#/.test(line) ? styles.comment : undefined}>
              {line}
              {"\n"}
            </span>
          ))}
        </code>
      </pre>
    </figure>
  );
}
