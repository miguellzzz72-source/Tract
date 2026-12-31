"use client";

import { useRef, useState } from "react";
import { type MotionChoice, setMotion } from "@/lib/motion-preference";
import type { Locale } from "@/lib/shell";
import styles from "./MotionPrompt.module.css";

const texts = {
  en: {
    group: "Animations",
    ask: "Your system asks for less motion, so this page is still.",
    play: "Play the animations",
    still: "Keep it still",
    full: "Animations are on. You can turn them off in the footer.",
    reduced: "Animations stay off. You can turn them on in the footer.",
  },
  pt: {
    group: "Animações",
    ask: "Seu sistema pede menos movimento, então esta página está parada.",
    play: "Ver as animações",
    still: "Deixar parada",
    full: "Animações ligadas. Dá para desligar no rodapé.",
    reduced: "Animações desligadas. Dá para ligar no rodapé.",
  },
};

/** Shown only when the system asks for less motion and the visitor has not chosen yet. */
export function MotionPrompt({ locale }: { locale: Locale }) {
  const text = texts[locale];
  const status = useRef<HTMLParagraphElement>(null);
  const [choice, setChoice] = useState<MotionChoice | null>(null);

  const choose = (next: MotionChoice) => {
    setChoice(next);
    /* The buttons are about to go, so focus moves to the sentence that replaces them. */
    status.current?.focus({ preventScroll: true });
    setMotion(next);
  };

  return (
    <>
      <div className={styles.prompt} role="group" aria-label={text.group}>
        <p>{text.ask}</p>
        <button type="button" onClick={() => choose("full")}>
          {text.play}
        </button>
        <button type="button" className={styles.quiet} onClick={() => choose("reduced")}>
          {text.still}
        </button>
      </div>
      <p ref={status} className="sr" role="status" tabIndex={-1}>
        {choice && text[choice]}
      </p>
    </>
  );
}
