"use client";

import { type RefObject, useRef, useState } from "react";
import { ease, gsap, ScrollTrigger, useGSAP } from "@/lib/motion";
import { useMotion } from "@/lib/motion-preference";
import type { Hop, Journey } from "./parts";

const TRAVEL = 0.66;

const stretchesOf = (board: HTMLElement, hop: number) =>
  Array.from(board.querySelectorAll<HTMLElement>(`[data-hop="${hop}"] [data-stretch]`));
const headOf = (board: HTMLElement, hop: number) => board.querySelector<HTMLElement>(`[data-hop="${hop}"] [data-head]`);

function draw(board: HTMLElement, hop: number, value: number) {
  stretchesOf(board, hop).forEach((el) => el.style.setProperty("--draw", String(value)));
  headOf(board, hop)?.style.setProperty("--draw", String(value));
}

/** One entry travels along one wire, and the wire is inked behind it. */
function travel(board: HTMLElement, packet: HTMLElement, hop: Hop, index: number) {
  const { offsetWidth: w, offsetHeight: h } = board;
  const stretches = stretchesOf(board, index);
  const head = headOf(board, index);
  const legs = hop.points.slice(1).map((to, i) => {
    const from = hop.points[i] ?? to;
    return { from, to, size: Math.hypot(((to[0] - from[0]) * w) / 100, ((to[1] - from[1]) * h) / 100) };
  });
  const total = legs.reduce((sum, leg) => sum + leg.size, 0);
  const state = { p: 0 };

  const place = () => {
    let left = state.p * total;
    legs.forEach((leg, i) => {
      const share = gsap.utils.clamp(0, 1, left / leg.size);
      stretches[i]?.style.setProperty("--draw", String(share));
      if (left >= 0 && (left <= leg.size || i === legs.length - 1)) {
        const x = leg.from[0] + (leg.to[0] - leg.from[0]) * share;
        const y = leg.from[1] + (leg.to[1] - leg.from[1]) * share;
        packet.style.transform = `translate(${x}%, ${y}%)`;
        left = -1;
      } else if (left >= 0) left -= leg.size;
    });
    head?.style.setProperty("--draw", state.p > 0.96 ? "1" : "0");
  };
  return gsap.fromTo(state, { p: 0 }, { p: 1, duration: TRAVEL, ease: ease.travel, onStart: place, onUpdate: place });
}

/** The whole journey, or one hop of it with the rest left drawn. */
function build(board: HTMLElement, journey: Journey, setStep: (step: number | null) => void, only?: number) {
  const packet = board.querySelector<HTMLElement>("[data-packet]");
  const tl = gsap.timeline({
    onComplete: () => {
      delete packet?.dataset.on;
      if (only === undefined) setStep(null);
    },
  });
  if (!packet) return tl;
  journey.hops.forEach((hop, i) => {
    const plays = only === undefined || i === only;
    draw(board, i, plays ? 0 : 1);
    if (!plays) return;
    const target = board.querySelector(`[data-part="${hop.to}"]`);
    tl.call(() => {
      packet.dataset.on = "";
      setStep(i);
    })
      .add(travel(board, packet, hop, i))
      // The part takes the weight of what lands on it, as the ledger does in the hero.
      .fromTo(target, { y: 0 }, { y: 3, duration: 0.07, ease: "power1.out", immediateRender: false }, ">-0.04")
      .to(target, { y: 0, duration: 0.12, ease: "power2.out", clearProps: "transform" }, ">");
  });
  return tl;
}

/**
 * Plays a journey over the diagram: once when it comes into view, again when the visitor picks
 * another one, and hop by hop when they pick a step. It never repeats on its own. Without motion
 * the whole path is simply drawn and a step is marked where it is.
 */
export function useTrace(root: RefObject<HTMLElement | null>, journey: Journey) {
  const motion = useMotion();
  const [step, setStep] = useState<number | null>(null);
  const timeline = useRef<gsap.core.Timeline | null>(null);
  const seen = useRef(false);

  const play = (only?: number) => {
    if (!root.current) return;
    seen.current = true;
    timeline.current?.kill();
    timeline.current = build(root.current, journey, setStep, only);
  };

  useGSAP(
    () => {
      const board = root.current;
      if (!board || !motion) return;
      if (seen.current) play();
      else {
        journey.hops.forEach((_, i) => draw(board, i, 0));
        ScrollTrigger.create({ trigger: board, start: "top 62%", once: true, onEnter: () => play() });
      }
      return () => {
        timeline.current?.kill();
        timeline.current = null;
        journey.hops.forEach((_, i) => draw(board, i, 1));
        delete board.querySelector<HTMLElement>("[data-packet]")?.dataset.on;
        setStep(null);
      };
    },
    { scope: root, dependencies: [motion, journey], revertOnUpdate: true },
  );

  const show = (i: number) => {
    if (motion) play(i);
    else setStep(step === i ? null : i);
  };

  return { step, show, replay: () => play() };
}
