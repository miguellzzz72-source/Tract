"use client";

import { type RefObject, useCallback, useRef, useState } from "react";
import { ease, gsap, ScrollTrigger, useGSAP } from "@/lib/motion";
import { useMotion } from "@/lib/motion-preference";
import { ODD, statement } from "@/lib/sample-day";

export const phases = [
  { title: "7 statement lines", detail: "against 6 ledger entries" },
  { title: "matched", detail: "on amount, reference, date and text" },
  { title: "1 finding", detail: "missing_in_ledger, −37.80" },
  { title: "Adjustment drafted", detail: "a person approves it" },
  { title: "Day closed", detail: "residual 0.00" },
] as const;

/** What the static composition shows: six pairs landed, one line pulled out. */
const RESTING = 2;

const PITCH = 64;
/** Seconds between two lines while the closed day is watched. */
const WATCH = 3.4;
const DEPTH = 54;
/** Matching runs in ledger order, so a line that crosses another goes underneath it. */
const order = statement.map((line, i) => ({ i, slot: line.slot })).filter((l) => l.i !== ODD).sort((a, b) => a.slot - b.slot);

function build(root: HTMLElement, setPhase: (n: number) => void, setMatched: (n: number) => void) {
  const q = gsap.utils.selector(root);
  const line = (i: number) => q(`[data-line="${i}"]`);
  const tl = gsap.timeline({ defaults: { ease: ease.land } });
  const at = (label: string, n: number) => tl.addLabel(label).call(setPhase, [n], label);

  // Lines arrive along their own row.
  at("arrive", 0);
  tl.call(setMatched, [0], "arrive");
  tl.to(q("[data-line]"), { "--x": 0, duration: 1.1, stagger: 0.07 }, "arrive+=0.15");

  // Each one drops, crosses to its partner, and lands.
  at("match", 1);
  tl.to(q("[data-world]"), { "--lift": 1, duration: 2.6, ease: ease.travel }, "match");
  order.forEach(({ i, slot }, n) => {
    const t = `match+=${0.1 + n * 0.3}`;
    const crosses = i !== slot;
    const el = line(i);
    tl.set(el, { zIndex: 20 + slot }, t);
    if (crosses) {
      tl.to(el, { "--z": 110, duration: 0.3, ease: "power2.inOut" }, t)
        .to(el, { "--y": slot * PITCH, duration: 0.34, ease: "power2.inOut" }, ">-0.06")
        .to(el, { "--z": 24, duration: 0.24, ease: ease.drop }, ">-0.04");
    } else {
      tl.to(el, { "--z": 24, duration: 0.5, ease: "power3.in" }, t);
    }
    // The ledger entry takes the weight, then the pair settles.
    const pair = [el, q(`[data-ledger="${slot}"]`)];
    tl.to(pair, { "--z": "-=5", duration: 0.07, ease: "power1.out" }, ">")
      .to(pair, { "--z": "+=5", duration: 0.4, ease: "power2.out" }, ">")
      .to(q(`[data-ledger="${slot}"] [data-tick]`), { "--draw": 1, duration: 0.35 }, "<")
      .call(setMatched, [n + 1], "<");
  });

  // One line has nowhere to land.
  at("finding", 2);
  tl.to(line(ODD), { "--f": 1, duration: 0.45, ease: ease.travel }, "finding")
    .to(q("[data-slot]"), { opacity: 1, duration: 0.3 }, "finding+=0.1")
    .to(line(ODD), { "--x": -170, "--z": 96, duration: 0.9 }, "finding+=0.3");

  // The correction arrives as a draft and only turns solid once approved.
  at("draft", 3);
  tl.to(q("[data-draft]"), { "--x": 0, duration: 0.9 }, "draft").to(q("[data-draft]"), { "--solid": 1, duration: 0.4 }, "draft+=1.1");

  // The rows close up and get strapped, like a counted bundle.
  tl.addLabel("land", "draft+=1.3")
    .to(line(ODD), { "--x": 0, duration: 0.6, ease: ease.travel }, "land")
    .set(line(ODD), { zIndex: 20 + ODD }, ">")
    .to(line(ODD), { "--z": 24, duration: 0.3, ease: ease.drop }, ">-0.05")
    .to(line(ODD), { "--f": 0, duration: 0.35 }, ">");
  at("close", 4);
  tl.to(q("[data-line], [data-ledger], [data-draft], [data-slot]"), {
    "--y": (_: number, el: HTMLElement) => {
      const { line: l, ledger: g } = el.dataset;
      const slot = l !== undefined ? (statement[Number(l)]?.slot ?? 0) : g !== undefined ? Number(g) : ODD;
      return slot * DEPTH + (3 * (PITCH - DEPTH));
    },
    duration: 0.6,
    ease: ease.travel,
  }, "close")
    .to(q("[data-world]"), { "--pan": matchMedia("(min-width: 56rem)").matches ? -48 : -24, duration: 0.8, ease: ease.travel }, "close")
    .set(q("[data-slot]"), { opacity: 0 }, "close")
    .to(q("[data-strap-top]"), { "--wrap": 1, duration: 0.5, ease: "power2.in" }, "close+=0.55")
    .to(q("[data-strap-front]"), { "--wrap": 1, duration: 0.25, ease: "power2.out" }, ">");

  // Reading time after each beat.
  tl.shiftChildren(0.25, true, tl.labels.match);

  // The closed day keeps a quiet watch: light crosses the strap, then one line at a time is
  // drawn out, read against its entry and put back. One pass over the seven rows, then rest.
  tl.addLabel("watch", "+=1.2").to(q("[data-strap-top]"), { "--shine": 1, duration: 1.4, ease: "power1.inOut" }, "watch");
  statement
    .map((l, i) => ({ i, slot: l.slot }))
    .sort((a, b) => a.slot - b.slot)
    .forEach(({ i, slot }, n) => {
      const t = 2 + n * WATCH;
      const tick = q(`[data-ledger="${slot}"] [data-tick]`);
      tl.to(line(i), { "--x": -44, duration: 1.1, ease: ease.travel }, `watch+=${t}`);
      if (tick.length) {
        tl.to(tick, { "--draw": 0, duration: 0.2 }, `watch+=${t + 0.6}`).to(tick, { "--draw": 1, duration: 0.5 }, `watch+=${t + 0.9}`);
      }
      tl.to(line(i), { "--x": 0, duration: 1, ease: ease.travel }, `watch+=${t + 1.6}`);
    });
  return tl;
}

export function useHeroTimeline(root: RefObject<HTMLDivElement | null>) {
  const [phase, setPhase] = useState<number>(RESTING);
  const [matched, setMatched] = useState(order.length);
  const [playing, setPlaying] = useState(false);
  const [live, setLive] = useState(false);
  const [done, setDone] = useState(false);
  const timeline = useRef<gsap.core.Timeline | null>(null);
  const held = useRef(false);
  const motion = useMotion();

  useGSAP(
    () => {
      const el = root.current;
      if (!el || !motion) return;
      const tl = build(el, setPhase, setMatched);
      timeline.current = tl;
      tl.eventCallback("onComplete", () => {
        setPlaying(false);
        setDone(true);
      });
      setPlaying(true);
      setPhase(0);
      setLive(true);
      // Nothing runs while the scene is out of view.
      ScrollTrigger.create({
        trigger: el,
        start: "top bottom",
        end: "bottom top",
        onToggle: ({ isActive }) => {
          if (!held.current && tl.progress() < 1) tl.paused(!isActive);
        },
      });
      // Turning motion off brings back the static composition, caption included.
      return () => {
        timeline.current = null;
        held.current = false;
        setPhase(RESTING);
        setMatched(order.length);
        setPlaying(false);
        setLive(false);
        setDone(false);
      };
    },
    { scope: root, dependencies: [motion], revertOnUpdate: true },
  );

  const toggle = useCallback(() => {
    const tl = timeline.current;
    if (!tl) return;
    if (tl.progress() === 1) {
      held.current = false;
      setDone(false);
      setPlaying(true);
      tl.restart();
      return;
    }
    held.current = !tl.paused();
    tl.paused(held.current);
    setPlaying(!held.current);
  }, []);

  return { phase, matched, live, playing, done, toggle };
}
