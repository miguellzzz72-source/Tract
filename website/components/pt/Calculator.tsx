"use client";

import { Estimator, type EstimatorText } from "@/components/pricing/Estimator";
import { linesPt, moneyPt } from "@/lib/plans";

const text: EstimatorText = {
  title: "Quanto dá o seu mês",
  label: "Linhas de extrato por mês",
  slider: "Linhas de extrato por mês, controle deslizante",
  hint: "Conte cada entrada e cada saída do extrato. Uma venda e a taxa dela costumam ser duas.",
  verdict: (e) => (e.total === 0 ? "O plano Free dá conta" : `O ${e.plan.name} sai mais barato`),
  after: (e) =>
    e.total === 0
      ? `Cabem ${linesPt(e.plan.lines ?? 0)} linhas por mês.`
      : e.extraLines > 0
        ? `por mês: ${moneyPt(e.base)} do plano e ${linesPt(e.extraLines)} linhas a mais, a ${moneyPt(e.plan.extra ?? 0)} cada.`
        : `por mês, com ${linesPt(e.plan.lines ?? 0)} linhas incluídas.`,
  onRequest: "Sob consulta",
  stops: (included) => `Para em ${included}`,
  note: () => "Conta feita com os preços desta página. É uma estimativa, e não uma proposta.",
  money: moneyPt,
  lines: linesPt,
  start: "250",
};

export const Calculator = () => <Estimator billing="monthly" text={text} />;
