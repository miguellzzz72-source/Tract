"use client";

import { type CSSProperties, useEffect, useRef, useState } from "react";
import type { Heading } from "@/lib/docs/content";
import styles from "./OnThisPage.module.css";

/** What is on the page, with a line beside the part that is being read. */
export function OnThisPage({ headings }: { headings: Heading[] }) {
  const [active, setActive] = useState("");
  const [line, setLine] = useState<CSSProperties>({});
  const box = useRef<HTMLUListElement>(null);

  useEffect(() => {
    const ids = headings.flatMap((h) => [h.id, ...h.steps.map((s) => s.id)]);
    let frame = 0;
    const read = () => {
      frame = 0;
      const atEnd = innerHeight + scrollY >= document.documentElement.scrollHeight - 2;
      /* The part being read is the last one that passed a little under the bar. */
      const passed = ids.filter((id) => (document.getElementById(id)?.getBoundingClientRect().top ?? Infinity) < 220);
      setActive((atEnd ? ids.at(-1) : passed.at(-1)) ?? ids[0] ?? "");
    };
    const later = () => {
      frame ||= requestAnimationFrame(read);
    };
    later();
    addEventListener("scroll", later, { passive: true });
    addEventListener("resize", later);
    return () => {
      cancelAnimationFrame(frame);
      removeEventListener("scroll", later);
      removeEventListener("resize", later);
    };
  }, [headings]);

  useEffect(() => {
    const link = box.current?.querySelector<HTMLElement>('[aria-current="true"]');
    if (link) setLine({ translate: `0 ${link.offsetTop}px`, height: link.offsetHeight });
  }, [active]);

  const link = (id: string, text: string) => (
    <a href={`#${id}`} aria-current={id === active || undefined}>
      {text}
    </a>
  );
  return (
    <nav aria-label="Nesta página" className={styles.toc}>
      <h2>Nesta página</h2>
      <ul ref={box}>
        {headings.map((h) => (
          <li key={h.id}>
            {link(h.id, h.text)}
            {h.steps.length > 0 && (
              <ul>
                {h.steps.map((s) => (
                  <li key={s.id}>{link(s.id, s.text)}</li>
                ))}
              </ul>
            )}
          </li>
        ))}
        <li className={styles.line} style={line} aria-hidden="true" />
      </ul>
    </nav>
  );
}
