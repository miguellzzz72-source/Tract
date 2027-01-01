"use client";

import { useRouter } from "next/navigation";
import { type KeyboardEvent, useDeferredValue, useEffect, useMemo, useRef, useState } from "react";
import { Icon } from "./Icon";
import styles from "./Search.module.css";

type Entry = { title: string; page: string; href: string; text: string };

const plain = (s: string) => s.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase();

/** Every word has to appear. A title is worth more than the text, and its beginning more than its middle. */
function find(entries: Entry[], question: string) {
  const words = plain(question).split(/\s+/).filter(Boolean);
  if (words.length === 0) return entries.filter((e) => !e.href.includes("#"));
  return entries
    .map((e) => {
      const title = plain(e.title);
      const rest = plain(`${e.page} ${e.text}`);
      let score = 0;
      for (const w of words) {
        if (title.startsWith(w)) score += 12;
        else if (title.includes(w)) score += 8;
        else if (rest.includes(w)) score += 1;
        else return { e, score: 0 };
      }
      return { e, score };
    })
    .filter((r) => r.score > 0)
    .sort((a, b) => b.score - a.score)
    .slice(0, 12)
    .map((r) => r.e);
}

export function Search() {
  const dialog = useRef<HTMLDialogElement>(null);
  const list = useRef<HTMLUListElement>(null);
  const router = useRouter();
  const [entries, setEntries] = useState<Entry[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [question, setQuestion] = useState("");
  const [at, setAt] = useState(0);
  const asked = useDeferredValue(question);
  const results = useMemo(() => find(entries ?? [], asked), [entries, asked]);

  const open = () => {
    dialog.current?.showModal();
    if (entries) return;
    setFailed(false);
    fetch("/docs/busca.json")
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error(String(r.status)))))
      .then(setEntries, () => setFailed(true));
  };

  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      if (!(e.ctrlKey || e.metaKey) || e.key.toLowerCase() !== "k") return;
      e.preventDefault();
      document.getElementById("docs-busca")?.click();
    };
    addEventListener("keydown", onKey);
    return () => removeEventListener("keydown", onKey);
  }, []);

  const go = (href: string) => {
    dialog.current?.close();
    router.push(href);
  };
  const onKeyDown = (e: KeyboardEvent) => {
    const step = { ArrowDown: 1, ArrowUp: -1 }[e.key];
    if (step && results.length > 0) {
      e.preventDefault();
      const next = (at + step + results.length) % results.length;
      setAt(next);
      list.current?.children[next]?.scrollIntoView({ block: "nearest" });
    }
    if (e.key === "Enter" && results[at]) {
      e.preventDefault();
      go(results[at].href);
    }
  };

  return (
    <>
      <button id="docs-busca" type="button" className={styles.open} onClick={open}>
        <Icon name="buscar" />
        <span>Buscar</span>
        <kbd>Ctrl K</kbd>
      </button>
      <dialog
        ref={dialog}
        className={styles.dialog}
        aria-label="Buscar na documentação"
        onClose={() => {
          setQuestion("");
          setAt(0);
        }}
        onClick={(e) => e.target === dialog.current && dialog.current?.close()}
      >
        <div className={styles.box}>
          <div className={styles.field}>
            <Icon name="buscar" />
            <input
              type="text"
              role="combobox"
              aria-expanded
              aria-controls="docs-resultados"
              aria-activedescendant={results[at] ? `docs-r${at}` : undefined}
              aria-label="Buscar na documentação"
              placeholder="O que você procura?"
              autoComplete="off"
              spellCheck={false}
              value={question}
              onChange={(e) => {
                setQuestion(e.target.value);
                setAt(0);
              }}
              onKeyDown={onKeyDown}
            />
            <button type="button" onClick={() => dialog.current?.close()}>
              Fechar
            </button>
          </div>
          <ul ref={list} id="docs-resultados" role="listbox" aria-label="Resultados" className={styles.results}>
            {results.map((r, i) => (
              <li key={`${r.href}${r.title}`} id={`docs-r${i}`} role="option" aria-selected={i === at} onPointerMove={() => setAt(i)} onClick={() => go(r.href)}>
                <span>{r.title}</span>
                <span>{r.page}</span>
              </li>
            ))}
          </ul>
          <p className={styles.said} role="status">
            {failed
              ? "A busca não carregou. Confira a internet e abra de novo."
              : entries && results.length === 0
                ? `Nada com “${asked}”. Tente uma palavra só, como estorno ou assinatura.`
                : ""}
          </p>
        </div>
      </dialog>
    </>
  );
}
