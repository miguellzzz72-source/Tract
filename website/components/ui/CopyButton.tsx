"use client";

import { useEffect, useState } from "react";
import styles from "./CodeBlock.module.css";

type State = "idle" | "done" | "failed";

const shown: Record<State, string> = { idle: "Copy", done: "Copied", failed: "Blocked" };
const spoken: Record<State, string> = {
  idle: "",
  done: "Copied",
  failed: "The browser blocked copying. Select the text instead.",
};

export function CopyButton({ text, label }: { text: string; label: string }) {
  const [state, setState] = useState<State>("idle");

  useEffect(() => {
    if (state === "idle") return;
    const timer = setTimeout(() => setState("idle"), 2000);
    return () => clearTimeout(timer);
  }, [state]);

  const copy = () => {
    /* The clipboard API is missing on plain http, so the call itself can throw. */
    Promise.resolve()
      .then(() => navigator.clipboard.writeText(text))
      .then(
        () => setState("done"),
        () => setState("failed"),
      );
  };

  return (
    <>
      <button type="button" className={styles.copy} aria-label={`Copy: ${label}`} onClick={copy}>
        <span key={state} className={styles.said}>
          {shown[state]}
        </span>
      </button>
      <span className="sr" role="status">
        {spoken[state]}
      </span>
    </>
  );
}
