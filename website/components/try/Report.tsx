"use client";

import { useEffect, useRef } from "react";
import { Press } from "@/components/ui/Button";
import { Container } from "@/components/ui/Section";
import type { Summary } from "./engine";
import styles from "./Report.module.css";

type Props = { html: string; summary: Summary; onClear: () => void };

const FILE_NAME = "reconciliation-report.html";

const count = (n: number, one: string, many: string) => `${n.toLocaleString("en")} ${n === 1 ? one : many}`;

function download(html: string) {
  const url = URL.createObjectURL(new Blob([html], { type: "text/html" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = FILE_NAME;
  link.click();
  URL.revokeObjectURL(url);
}

export function Report({ html, summary, onClear }: Props) {
  const title = useRef<HTMLHeadingElement>(null);
  const frame = useRef<HTMLIFrameElement>(null);
  const grown = useRef<ResizeObserver | null>(null);

  useEffect(() => {
    title.current?.focus({ preventScroll: true });
    title.current?.scrollIntoView();
  }, [html]);

  useEffect(() => () => grown.current?.disconnect(), []);

  /* The report is as tall as its content, so the page has one scroll and not two. */
  function fit() {
    const page = frame.current?.contentDocument?.documentElement;
    if (!page || !frame.current) return;
    const el = frame.current;
    grown.current?.disconnect();
    grown.current = new ResizeObserver(() => {
      el.style.height = `${Math.ceil(page.getBoundingClientRect().height)}px`;
    });
    grown.current.observe(page);
  }

  const { cases } = summary;
  return (
    <section className={styles.report} data-ground="mist" aria-labelledby="report-title">
      <Container>
        <div className={styles.head}>
          <div>
            <h2 id="report-title" ref={title} tabIndex={-1}>
              {cases === 0
                ? "Every line is explained."
                : `${summary.sameTotal ? "Same total. " : ""}${count(cases, "case", "cases")} to look into.`}
            </h2>
            <p>
              {count(summary.statementLines, "statement line", "statement lines")},{" "}
              {count(summary.ledgerEntries, "ledger entry", "ledger entries")}, {summary.matched.toLocaleString("en")}{" "}
              matched.{summary.sameTotal && cases > 0 && " Both files add up to the same amount, and the lines still disagree."}
            </p>
          </div>
          <div className={styles.actions}>
            <Press onClick={() => download(html)}>Download the report</Press>
            <Press variant="outline" onClick={onClear}>
              Start over
            </Press>
          </div>
        </div>
      </Container>
      {/* No scripts run inside; same origin only lets this page read its height. */}
      <iframe ref={frame} title="Reconciliation report" sandbox="allow-same-origin" srcDoc={html} onLoad={fit} />
    </section>
  );
}
