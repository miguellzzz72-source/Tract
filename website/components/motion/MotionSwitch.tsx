"use client";

import { setMotion, useMotion } from "@/lib/motion-preference";
import styles from "./MotionSwitch.module.css";

/** Turns the animations on or off, whatever the system says, and remembers it. */
export function MotionSwitch({ label }: { label: string }) {
  const on = useMotion();
  return (
    <button
      type="button"
      role="switch"
      aria-checked={on}
      className={styles.switch}
      onClick={() => setMotion(on ? "reduced" : "full")}
    >
      <span>{label}</span>
      <span className={styles.track} aria-hidden="true">
        <span className={styles.thumb} />
      </span>
      {/* Written from the page flag in CSS, so it is right before the bundle loads. */}
      <span className={styles.state} aria-hidden="true" />
    </button>
  );
}
