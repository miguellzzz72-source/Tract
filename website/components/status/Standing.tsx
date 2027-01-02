"use client";

import { useEffect, useState } from "react";
import { Container } from "@/components/ui/Section";
import { type Day, days, isStale, type Measured, share } from "@/lib/status";
import { statusUrl } from "@/site.config";
import styles from "./Standing.module.css";

type State = { kind: "asking" } | { kind: "unknown" } | { kind: "measured"; measured: Measured; at: Date };

const dayOf = new Intl.DateTimeFormat("pt-BR", { day: "numeric", month: "long", timeZone: "UTC" });
const hourOf = new Intl.DateTimeFormat("pt-BR", { hour: "2-digit", minute: "2-digit" });
const nameOf = (day: string) => dayOf.format(new Date(day));

export function Standing() {
  const [state, setState] = useState<State>({ kind: "asking" });

  useEffect(() => {
    let left = false;
    const ask = async () => {
      try {
        const answer = await fetch(statusUrl, { signal: AbortSignal.timeout(10_000) });
        const measured = (await answer.json()) as Measured | null;
        if (!left) setState(measured ? { kind: "measured", measured, at: new Date() } : { kind: "unknown" });
      } catch {
        if (!left) setState({ kind: "unknown" });
      }
    };
    void ask();
    const timer = setInterval(() => void ask(), 120_000);
    return () => {
      left = true;
      clearInterval(timer);
    };
  }, []);

  const known = state.kind === "measured" && !isStale(state.measured, state.at) ? state : null;
  const up = known?.measured.agora.no_ar;
  return (
    <>
      <section className={styles.top} data-ground="black" aria-labelledby="status-title">
        <Container>
          <h1 id="status-title" role="status">
            {state.kind === "asking" ? "Conferindo…" : !known ? "Não sabemos agora." : up ? "O Tract está no ar." : "O Tract está fora do ar."}
          </h1>
          <p className={styles.lead}>
            {state.kind === "asking"
              ? "Perguntando ao robô que visita o aplicativo."
              : !known
                ? "O robô que faz a medição não respondeu. O aplicativo pode estar funcionando: tente abrir."
                : up
                  ? `Respondeu às ${hourOf.format(new Date(known.measured.agora.em))}, em ${(known.measured.agora.ms / 1000).toLocaleString("pt-BR", { maximumFractionDigits: 1 })} s.`
                  : `Não respondeu às ${hourOf.format(new Date(known.measured.agora.em))}. Conferimos de novo a cada cinco minutos.`}
          </p>
          <noscript>
            <p className={styles.lead}>Esta página precisa de JavaScript para ler a medição.</p>
          </noscript>
        </Container>
      </section>
      <section className={styles.sheet} data-ground="paper" aria-labelledby="days-title">
        <Container>
          <h2 id="days-title">Os últimos 90 dias</h2>
          {state.kind === "measured" ? <Days list={days(state.measured, state.at)} /> : <div className={styles.strip} aria-hidden="true" />}
          <p className={styles.note}>
            Um robô visita o aplicativo a cada cinco minutos e anota se ele respondeu. Uma atualização nossa também conta
            como falha, se pegar a visita. O Tract está em fase de teste e ainda não promete uma disponibilidade.
          </p>
        </Container>
      </section>
    </>
  );
}

function Days({ list }: { list: Day[] }) {
  const measured = list.filter((d) => d.all > 0);
  const good = measured.reduce((sum, d) => sum + d.good, 0);
  const all = measured.reduce((sum, d) => sum + d.all, 0);
  const bad = measured.filter((d) => d.good < d.all).reverse();
  return (
    <>
      <p className={styles.total}>
        <b>{share(good, all)}</b> das visitas respondidas desde {nameOf(measured[0]?.day ?? list[0]!.day)}.
      </p>
      <div className={styles.strip} role="img" aria-label={`${measured.length} dias medidos, ${bad.length} com alguma falha`}>
        {list.map((d) => (
          <span key={d.day} data-state={d.all === 0 ? "none" : d.good === d.all ? "good" : "bad"} title={`${nameOf(d.day)}: ${d.all === 0 ? "sem medição" : share(d.good, d.all)}`}>
            {d.all > 0 && <i style={{ height: `${Math.max(6, (d.good / d.all) * 100)}%` }} />}
          </span>
        ))}
      </div>
      <p className={styles.ends} aria-hidden="true">
        <span>{nameOf(list[0]!.day)}</span>
        <span>Hoje</span>
      </p>
      {bad.length > 0 ? (
        <ul className={`${styles.bad} num`}>
          {bad.map((d) => (
            <li key={d.day}>
              <span>{nameOf(d.day)}</span>
              <span>
                {d.all - d.good} de {d.all} visitas sem resposta
              </span>
              <b>{share(d.good, d.all)}</b>
            </li>
          ))}
        </ul>
      ) : (
        <p className={styles.clean}>Nenhuma visita ficou sem resposta.</p>
      )}
    </>
  );
}
