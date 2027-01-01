"use client";

import { useEffect, useState } from "react";
import { Icon } from "./Icon";
import styles from "./Docs.module.css";

const said = { idle: "Copiar página", busy: "Copiando", done: "Copiada", failed: "Não deu para copiar" };

/** The page as text, ready for an assistant. */
export function CopyPage({ href }: { href: string }) {
  const [state, setState] = useState<keyof typeof said>("idle");

  useEffect(() => {
    if (state !== "done" && state !== "failed") return;
    const timer = setTimeout(() => setState("idle"), 2200);
    return () => clearTimeout(timer);
  }, [state]);

  const copy = async () => {
    setState("busy");
    try {
      const answer = await fetch(href);
      if (!answer.ok) throw new Error(String(answer.status));
      await navigator.clipboard.writeText(await answer.text());
      setState("done");
    } catch {
      setState("failed");
    }
  };
  return (
    <div className={styles.copy}>
      <button type="button" onClick={copy} disabled={state === "busy"}>
        <Icon name="copiar" />
        {said[state]}
      </button>
      <span className="sr" role="status">
        {state === "done" || state === "failed" ? said[state] : ""}
      </span>
      <a href={href}>Ver como texto</a>
    </div>
  );
}
