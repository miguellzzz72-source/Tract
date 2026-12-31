"use client";

import { useEffect, useState } from "react";
import type { Locale } from "@/lib/shell";
import styles from "./CodeBlock.module.css";

type State = "idle" | "done" | "failed";

type Words = Record<State, string> & { blocked: string };

const words: Record<Locale, Words> = {
  en: { idle: "Copy", done: "Copied", failed: "Blocked", blocked: "The browser blocked copying. Select the text instead." },
  pt: { idle: "Copiar", done: "Copiado", failed: "Bloqueado", blocked: "O navegador bloqueou a cópia. Selecione o texto." },
};

export function CopyButton({ text, label, locale = "en" }: { text: string; label: string; locale?: Locale }) {
  const said = words[locale];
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
      <button type="button" className={styles.copy} aria-label={`${said.idle}: ${label}`} onClick={copy}>
        <span key={state} className={styles.said}>
          {said[state]}
        </span>
      </button>
      <span className="sr" role="status">
        {state === "failed" ? said.blocked : state === "done" && said.done}
      </span>
    </>
  );
}
