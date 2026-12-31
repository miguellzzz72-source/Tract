"use client";

import { type RefObject, useState } from "react";
import { gsap, ScrollTrigger, useGSAP } from "@/lib/motion";
import { useMotion } from "@/lib/motion-preference";
import { bank, beats, sales } from "@/lib/sample-proof";

/** Where each beat begins, in timeline units. The last one holds long enough to be read. */
const LINES = 1.35;
const MONEY = 3.05;
const END = 4.5;

/** The static page shows the end of the story, so that is where it rests. */
const RESTING = beats.length - 1;

function build(root: HTMLElement) {
  const q = gsap.utils.selector(root);
  const row = (id: string) => q(`[data-row="${id}"]`);
  const tl = gsap.timeline({ defaults: { ease: "power2.inOut" } });

  // The totals are already on screen. The papers unroll and show what they are made of.
  tl.fromTo(q("[data-sheet]"), { "--open": 0 }, { "--open": 1, duration: 0.75, ease: "power1.inOut" }, 0.3);

  // Every line crosses to the place beside its pair, and the pair is ticked as it lands.
  [...bank, ...sales].forEach((line) => {
    const at = LINES + 0.1 + line.to * 0.1;
    tl.fromTo(row(line.id), { "--slot": line.from }, { "--slot": line.to, duration: 0.5 }, at);
    if (!line.odd) tl.fromTo(row(line.id), { "--met": 0 }, { "--met": 1, duration: 0.2, ease: "power2.out" }, at + 0.45);
  });

  // The two papers close, and what has no pair is left standing out.
  tl.fromTo(q("[data-sheets]"), { "--gap": 1 }, { "--gap": 0, duration: 0.4 }, MONEY - 0.25)
    .fromTo(q("[data-odd]"), { "--odd": 0 }, { "--odd": 1, duration: 0.35, stagger: 0.12, ease: "power2.out" }, MONEY)
    .fromTo(q("[data-none]"), { "--odd": 0 }, { "--odd": 1, duration: 0.3 }, MONEY + 0.1)
    .fromTo(q("[data-sum] > *"), { "--in": 0 }, { "--in": 1, duration: 0.2, stagger: 0.09, ease: "power2.out" }, MONEY + 0.35)
    .set({}, {}, END);
  return tl;
}

/** Plays the proof with the scroll, and says which beat it is on. */
export function useProof(track: RefObject<HTMLDivElement | null>) {
  const [beat, setBeat] = useState<number>(RESTING);
  const motion = useMotion();

  useGSAP(
    () => {
      const el = track.current;
      if (!el || !motion) return;
      const tl = build(el);
      const say = () => setBeat(tl.time() < LINES ? 0 : tl.time() < MONEY ? 1 : 2);
      ScrollTrigger.create({ trigger: el, start: "top 80%", end: "bottom bottom", scrub: 0.4, animation: tl });
      tl.eventCallback("onUpdate", say);
      say();
      return () => setBeat(RESTING);
    },
    { scope: track, dependencies: [motion], revertOnUpdate: true },
  );

  return beat;
}
