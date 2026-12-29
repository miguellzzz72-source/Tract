"use client";

import { useRef, useState } from "react";
import { type MotionChoice, setMotion } from "@/lib/motion-preference";
import styles from "./MotionPrompt.module.css";

const said: Record<MotionChoice, string> = {
  full: "Animations are on. You can turn them off in the footer.",
  reduced: "Animations stay off. You can turn them on in the footer.",
};

/** Shown only when the system asks for less motion and the visitor has not chosen yet. */
export function MotionPrompt() {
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
      <div className={styles.prompt} role="group" aria-label="Animations">
        <p>Your system asks for less motion, so this page is still.</p>
        <button type="button" onClick={() => choose("full")}>
          Play the animations
        </button>
        <button type="button" className={styles.quiet} onClick={() => choose("reduced")}>
          Keep it still
        </button>
      </div>
      <p ref={status} className="sr" role="status" tabIndex={-1}>
        {choice && said[choice]}
      </p>
    </>
  );
}
