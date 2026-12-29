"use client";

import { type RefObject, useCallback, useRef, useState } from "react";
import { ease, gsap, ScrollTrigger, useGSAP } from "@/lib/motion";
import { useMotion } from "@/lib/motion-preference";
import { ledger, ODD } from "@/lib/sample-day";
import { partnerOf, ROW, rowCentre } from "./StoryStage";

/** Keep in step with the same query in Story.module.css. */
export const PINNED = "(min-width: 75rem) and (min-height: 40rem)";

/** Where each step begins, in timeline units. Matching has the most to show. */
const starts = [0, 0.7, 1.7, 3.4, 4.5, 5.7];
const END = 6.9;

function build(root: HTMLElement) {
  const q = gsap.utils.selector(root);
  const tl = gsap.timeline({ defaults: { ease: "power2.inOut" } });
  const [, ingest = 0, match = 0, finding = 0, draft = 0, close = 0] = starts;

  const panel = (name: string, from: number, to?: number) => {
    const el = q(`[data-panel="${name}"]`);
    tl.to(el, { "--in": 1, duration: 0.28, ease: "power2.out" }, from);
    if (to !== undefined) tl.to(el, { "--out": 1, duration: 0.16, ease: "power2.in" }, to);
  };

  // Ingest: the other files fold in behind, and each raw line becomes a record.
  tl.to(q("[data-file]")[0] ?? [], { "--x": 260, "--y": 150, duration: 0.4 }, ingest)
    .to(q("[data-file]")[1] ?? [], { "--x": -330, "--y": 150, duration: 0.4 }, ingest)
    .to(
      q("[data-statement] [data-row], [data-statement] > :first-child").map((el) => Array.from(el.children)),
      { "--w": 1, duration: 0.35, stagger: { amount: 0.28 } },
      ingest + 0.12,
    );

  // Match: the ledger arrives, the links cross, then the entries move until they run straight.
  tl.set(q("[data-file]"), { visibility: "hidden" }, match - 0.05)
    .to(q("[data-statement]"), { "--x": 0, "--y": 0, "--zoom": 1, duration: 0.4 }, match)
    .to(q("[data-ledger-sheet]"), { "--x": 0, duration: 0.42, ease: "power3.out" }, match + 0.05)
    .to(q("[data-link]"), { "--draw": 1, duration: 0.2, stagger: 0.025 }, match + 0.42);
  ledger.forEach((_, k) => {
    const row = partnerOf(k);
    const t = match + 0.72 + k * 0.02;
    tl.to(q(`[data-entry="${k}"]`), { "--y": row * ROW, duration: 0.3, ease: ease.travel }, t).to(
      q(`[data-link="${k}"]`),
      { attr: { y2: rowCentre(row) }, duration: 0.3, ease: ease.travel },
      t,
    );
  });

  // One pair is held up to the light.
  const others = q("[data-row] > *, [data-entry] > *, [data-link]").filter((el) => {
    const host = el.closest<HTMLElement>("[data-row], [data-entry], [data-link]");
    return !(host?.dataset.row === "2" || host?.dataset.entry === "1" || host?.dataset.link === "1");
  });
  tl.to(others, { "--dim": 1, duration: 0.2 }, match + 1.1);
  panel("match", match + 1.12, finding);
  tl.from(q('[data-panel="match"] [data-fill]'), { scaleX: 0, duration: 0.25, stagger: 0.04, ease: "power2.out" }, match + 1.18);

  // Finding: the light moves to the line with nothing beside it.
  const pair = q('[data-row="2"] > *, [data-entry="1"] > *, [data-link="1"]');
  tl.to(pair, { "--dim": 1, duration: 0.2 }, finding)
    .to(q(`[data-row="${ODD}"] > *`), { "--dim": 0, duration: 0.2 }, finding)
    .to(q(`[data-row="${ODD}"]`), { "--flag-w": 1, duration: 0.35 }, finding + 0.1)
    .to(q("[data-empty]"), { "--on": 1, duration: 0.2 }, finding + 0.2);
  panel("finding", finding + 0.16, draft);

  // Adjustment: an entry arrives for the empty row.
  tl.to(q("[data-adjust]"), { "--x": 0, duration: 0.45, ease: "power3.out" }, draft + 0.05).to(
    q("[data-link-adjust]"),
    { "--draw": 1, duration: 0.2 },
    draft + 0.45,
  );
  panel("draft", draft + 0.16, close);

  // Close: everything comes back up to full strength, then the strap goes on.
  tl.to(q("[data-row] > *, [data-entry] > *, [data-link]"), { "--dim": 0, duration: 0.25 }, close)
    .to(q(`[data-row="${ODD}"]`), { "--flag-w": 0, duration: 0.3 }, close)
    .to(q("[data-strap]"), { "--wrap": 1, duration: 0.35 }, close + 0.2);
  panel("close", close + 0.16);

  tl.set({}, {}, END);
  return tl;
}

const stepAt = (time: number) => starts.findLastIndex((s) => time >= s - 0.02);

export function useStory(root: RefObject<HTMLElement | null>) {
  const [step, setStep] = useState(0);
  const trigger = useRef<ScrollTrigger | null>(null);
  const motion = useMotion();

  useGSAP(
    () => {
      const el = root.current;
      if (!el || !motion) return;
      const mm = gsap.matchMedia();

      mm.add(PINNED, () => {
        const track = el.querySelector<HTMLElement>("[data-track]");
        if (!track) return;
        const tl = build(track);
        tl.eventCallback("onUpdate", () => setStep(Math.max(0, stepAt(tl.time()))));
        trigger.current = ScrollTrigger.create({
          trigger: track,
          start: "top top",
          end: "bottom bottom",
          animation: tl,
          scrub: 0.5,
        });
        return () => {
          trigger.current = null;
          setStep(0);
        };
      });

      mm.add(`not all and ${PINNED}`, () => {
        el.querySelectorAll<HTMLElement>("[data-step]").forEach((item, i) => {
          ScrollTrigger.create({ trigger: item, start: "top 60%", end: "bottom 60%", onToggle: (s) => s.isActive && setStep(i) });
          const figure = item.querySelector<HTMLElement>("[data-figure]");
          if (figure) ScrollTrigger.create({ trigger: figure, start: "top 82%", once: true, onEnter: () => (figure.dataset.seen = "") });
        });
      });
    },
    { scope: root, dependencies: [motion], revertOnUpdate: true },
  );

  /** Scrolls to the point where a step has finished moving. */
  const goTo = useCallback(
    (i: number) => {
      const t = trigger.current;
      if (!t) return;
      const rest = (starts[i + 1] ?? END) - 0.08;
      window.scrollTo({ top: t.start + (i === 0 ? 0 : rest / END) * (t.end - t.start), behavior: "smooth" });
    },
    [],
  );

  return { step, goTo };
}
