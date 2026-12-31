import styles from "./HeroReadout.module.css";
import type { HeroText } from "@/lib/hero-text";
import type { useHeroTimeline } from "./useHeroTimeline";

type Props = ReturnType<typeof useHeroTimeline> & { text: HeroText };

/** Says in words what the scene is doing, and owns pause and replay. */
export function HeroReadout({ phase, matched, live, playing, done, toggle, text }: Props) {
  return (
    <div className={styles.readout} data-phase={phase} data-live={live || undefined}>
      <ol aria-hidden="true">
        {text.phases.map((p, i) => (
          <li key={p.title} data-state={i === phase ? "on" : i < phase ? "past" : "next"}>
            <b>{i === 1 ? `${matched} ${p.title}` : p.title}</b>
            <span>{p.detail}</span>
          </li>
        ))}
      </ol>
      <button type="button" className={styles.control} onClick={toggle}>
        <svg viewBox="0 0 24 24" aria-hidden="true">
          {done ? (
            <path d="M5 12a7 7 0 1 0 2.2-5.1M5 4.5v4h4" />
          ) : playing ? (
            <path d="M8.5 6v12M15.5 6v12" />
          ) : (
            <path d="M8 5.5v13l10-6.5z" />
          )}
        </svg>
        <span className="sr">{done ? text.replay : playing ? text.pause : text.play}</span>
      </button>
      <p className={styles.note}>{text.note}</p>
    </div>
  );
}
