"use client";

import { type KeyboardEvent, type ReactNode, useId, useRef, useSyncExternalStore } from "react";
import { CopyButton } from "@/components/ui/CopyButton";
import styles from "./Code.module.css";

const key = "tract-docs-linguagem";
const changed = "tract:linguagem";

/* The language is chosen once and every block of every page follows it. */
function subscribe(run: () => void) {
  addEventListener(changed, run);
  addEventListener("storage", run);
  return () => {
    removeEventListener(changed, run);
    removeEventListener("storage", run);
  };
}
function chosen() {
  try {
    return localStorage.getItem(key) ?? "";
  } catch {
    return "";
  }
}

export type CodeTab = { name: string; text: string; lines: ReactNode };

export function CodeTabs({ tabs }: { tabs: CodeTab[] }) {
  const id = useId();
  const list = useRef<HTMLDivElement>(null);
  const name = useSyncExternalStore(subscribe, chosen, () => "");
  const active = Math.max(0, tabs.findIndex((t) => t.name === name));

  const choose = (i: number) => {
    /* What is above may change height, so the tab that was pressed is kept where it is. */
    const top = list.current?.getBoundingClientRect().top ?? 0;
    try {
      localStorage.setItem(key, tabs[i]?.name ?? "");
    } catch {
      /* A browser that keeps nothing forgets the choice on the next page. */
    }
    dispatchEvent(new Event(changed));
    requestAnimationFrame(() => scrollBy({ top: (list.current?.getBoundingClientRect().top ?? 0) - top, behavior: "instant" }));
  };
  const onKeyDown = (e: KeyboardEvent) => {
    const next = { ArrowRight: (active + 1) % tabs.length, ArrowLeft: (active + tabs.length - 1) % tabs.length, Home: 0, End: tabs.length - 1 }[e.key];
    if (next === undefined) return;
    e.preventDefault();
    choose(next);
    list.current?.querySelectorAll("button")[next]?.focus();
  };

  return (
    <figure className={styles.block} data-ground="carbon">
      <div className={styles.head}>
        <div ref={list} className={styles.tabs} role="tablist" aria-label="Linguagem" onKeyDown={onKeyDown}>
          {tabs.map((t, i) => (
            <button
              key={t.name}
              type="button"
              role="tab"
              id={`${id}-t${i}`}
              aria-controls={`${id}-p${i}`}
              aria-selected={i === active}
              tabIndex={i === active ? 0 : -1}
              onClick={() => choose(i)}
            >
              {t.name}
            </button>
          ))}
        </div>
        <CopyButton text={tabs[active]?.text ?? ""} label={tabs[active]?.name ?? ""} locale="pt" />
      </div>
      {tabs.map((t, i) => (
        <div key={t.name} role="tabpanel" id={`${id}-p${i}`} aria-labelledby={`${id}-t${i}`} className={styles.panel} data-active={i === active || undefined}>
          {t.lines}
        </div>
      ))}
    </figure>
  );
}
