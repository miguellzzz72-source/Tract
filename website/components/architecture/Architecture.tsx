"use client";

import { type CSSProperties, useRef, useState } from "react";
import { Wire } from "@/components/diagram/Wire";
import { Enter } from "@/components/motion/Enter";
import { Tabs } from "@/components/ui/Tabs";
import { order } from "@/lib/order";
import styles from "./Architecture.module.css";
import { type Journey, journeys, type Part, type PartId, parts, wires } from "./parts";
import { useTrace } from "./useTrace";

/* The columns and rows that the wires in parts.ts are drawn against. */
const COLUMNS = { 1: 0, 2: 36, 3: 72 };
const ROWS = { 1: 0, 2: 26, 3: 60, 4: 86 };
const place = (p: Part): CSSProperties => ({
  left: `${COLUMNS[p.col]}%`,
  top: `${ROWS[p.row]}%`,
  width: p.wide ? "100%" : "28%",
});

const nameOf = (id: PartId) => parts.find((p) => p.id === id)?.name ?? id;

type StepsProps = { journey: Journey; step: number | null; onShow: (i: number) => void; onReplay: () => void };

/** The journey in words. This list is the diagram for anyone who does not see it. */
function Steps({ journey, step, onShow, onReplay }: StepsProps) {
  return (
    <>
      <h3 className={styles.name}>{journey.name}</h3>
      <ol className={styles.steps}>
        {journey.hops.map((hop, i) => (
          <li key={hop.title}>
            <button type="button" aria-current={step === i ? "step" : undefined} onClick={() => onShow(i)}>
              <b>{hop.title}</b>
              <span className="sr">
                {" "}
                ({nameOf(hop.from)} to {nameOf(hop.to)}){" "}
              </span>
              <span>{hop.text}</span>
            </button>
          </li>
        ))}
      </ol>
      <button type="button" className={styles.replay} onClick={onReplay}>
        Play it again
      </button>
    </>
  );
}

/** What runs, what talks to what, and four things that happen in it. */
export function Architecture() {
  const board = useRef<HTMLDivElement>(null);
  const [active, setActive] = useState(0);
  const journey = journeys[active] ?? journeys[0]!;
  const { step, show, replay } = useTrace(board, journey);
  const used = new Set(journey.hops.flatMap((hop) => [hop.from, hop.to]));

  return (
    <Enter as="figure" className={styles.figure}>
      <Tabs
        label="What happens when you"
        layout="beside"
        onChange={setActive}
        tabs={journeys.map((j, i) => ({
          name: j.name,
          content: <Steps journey={j} step={i === active ? step : null} onShow={show} onReplay={replay} />,
        }))}
        figure={
          <div
            ref={board}
            className={styles.board}
            role="img"
            aria-label="Your systems and a read-only MCP server call the HTTP API. Workers take work from Redis and call the payment providers. The API and the workers load the same three modules: workflows, the ledger engine and reconciliation. Workflows post through the ledger engine, reconciliation reads its entries, and all three keep their facts in PostgreSQL."
          >
            {wires.map((w, i) => (
              <Wire key={i} points={w.points} arrow={w.arrow} />
            ))}
            {journey.hops.map((hop, i) => (
              <Wire key={`${journey.name}-${i}`} points={hop.points} hop={i} strong current={i === step} />
            ))}
            {parts.map((p) => (
              <div
                key={p.id}
                className={styles.part}
                data-tone={p.tone}
                data-used={used.has(p.id) || undefined}
                style={place(p)}
              >
                <div data-part={p.id} data-move="open" className={styles.slab} style={order(p.row + p.col, 0)}>
                  <b>{p.name}</b>
                  <span>{p.note}</span>
                </div>
              </div>
            ))}
            <div className={styles.packet} data-packet>
              <span />
            </div>
          </div>
        }
      />
      <figcaption className={styles.caption}>
        Drawn from the code, main paths only. The API and the workers load the same three modules. The API can also pull
        a source on request.
      </figcaption>
    </Enter>
  );
}
