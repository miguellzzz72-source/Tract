"use client";

import { useEffect, useId, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import styles from "./Tabs.module.css";

export type Tab = { name: string; content: ReactNode };

type Props = {
  label: string;
  tabs: Tab[];
  /** A figure that every tab shares, placed between the list and the panels. */
  figure?: ReactNode;
  /**
   * `beside` puts the panel next to the figure. `names` sets the tabs as a column of large names.
   * `index` is a list down the left with its panel on the right, and on a phone every panel shows.
   */
  layout?: "beside" | "names" | "index";
  onChange?: (index: number) => void;
};

/** Tabs with roving focus. Without JavaScript the tab list is hidden and every panel shows. */
export function Tabs({ label, tabs, figure, layout, onChange }: Props) {
  const [active, setActive] = useState(0);
  const [from, setFrom] = useState<"start" | "end">();
  const id = useId();
  const list = useRef<HTMLDivElement>(null);

  /* One ink line travels between the tabs. It is measured, because names wrap and fonts load late. */
  useEffect(() => {
    const el = list.current;
    const tab = el?.querySelectorAll("button")[active];
    if (!el || !tab) return;
    const place = () => {
      el.style.setProperty("--ink-x", `${tab.offsetLeft}px`);
      el.style.setProperty("--ink-y", `${tab.offsetTop + tab.offsetHeight}px`);
      el.style.setProperty("--ink-w", String(tab.offsetWidth));
    };
    const size = new ResizeObserver(place);
    size.observe(el);
    size.observe(tab);
    return () => size.disconnect();
  }, [active]);

  const select = (next: number) => {
    if (next === active) return;
    setFrom(next > active ? "end" : "start");
    setActive(next);
    onChange?.(next);
  };

  const onKeyDown = (e: KeyboardEvent) => {
    const last = tabs.length - 1;
    const forward = active === last ? 0 : active + 1;
    const back = active === 0 ? last : active - 1;
    const next = {
      ArrowRight: forward,
      ArrowLeft: back,
      ...(layout === "names" || layout === "index" ? { ArrowDown: forward, ArrowUp: back } : null),
      Home: 0,
      End: last,
    }[e.key];
    if (next === undefined) return;
    e.preventDefault();
    select(next);
    list.current?.querySelectorAll("button")[next]?.focus();
  };

  return (
    <div className={[styles.tabs, layout && styles[layout]].filter(Boolean).join(" ")}>
      <div ref={list} role="tablist" aria-label={label} className={styles.list} onKeyDown={onKeyDown}>
        {tabs.map((t, i) => (
          <button
            key={t.name}
            type="button"
            role="tab"
            id={`${id}-tab-${i}`}
            aria-controls={`${id}-panel-${i}`}
            aria-selected={i === active}
            tabIndex={i === active ? 0 : -1}
            onClick={() => select(i)}
          >
            {t.name}
          </button>
        ))}
        <span className={styles.ink} aria-hidden="true" />
      </div>
      {figure}
      <div className={styles.panels}>
        {tabs.map((t, i) => (
          <div
            key={t.name}
            role="tabpanel"
            id={`${id}-panel-${i}`}
            aria-labelledby={`${id}-tab-${i}`}
            className={styles.panel}
            data-active={i === active || undefined}
            data-from={from}
          >
            {t.content}
          </div>
        ))}
      </div>
    </div>
  );
}
