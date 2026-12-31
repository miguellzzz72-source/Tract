import { Enter } from "@/components/motion/Enter";
import list from "@/components/pricing/Plans.module.css";
import { TextLink } from "@/components/ui/Button";
import { order } from "@/lib/order";
import { linesPt, moneyPt, type Plan, type PlanId, plans } from "@/lib/plans";
import { mailto, preview, signUpHref } from "@/site.config";

const who: Record<PlanId, string> = {
  free: "Para conferir o seu próprio extrato",
  starter: "Para quem fecha o mês na mão",
  pro: "Para quem recebe muitos pagamentos por dia",
  enterprise: "Para volume grande ou regras próprias",
};

function Price({ plan }: { plan: Plan }) {
  if (plan.monthly === null) return <b>Sob consulta</b>;
  if (plan.yearly === null) return <b>Grátis</b>;
  return (
    <>
      <b>{moneyPt(plan.monthly)}</b>
      <span>por mês, ou {moneyPt(plan.yearly)} por ano</span>
    </>
  );
}

/** Every plan with what it costs and a way in. The same list on the home and pricing pages. */
export function PlanList({ heading: Heading = "h3" }: { heading?: "h2" | "h3" }) {
  return (
    <>
      <Enter as="ul" className={`${list.plans} num`}>
        {plans.map((p, i) => (
          <li key={p.id} data-move="row" style={order(i)}>
            <Heading>{p.name}</Heading>
            <p className={list.price}>
              <Price plan={p} />
            </p>
            <dl>
              <div>
                <dt>{who[p.id]}</dt>
                <dd>{p.lines === null ? "Linhas sem limite" : `${linesPt(p.lines)} linhas de extrato por mês`}</dd>
              </div>
              <div>
                <dt>Se passar disso</dt>
                <dd>{p.extra !== null ? `${moneyPt(p.extra)} por linha` : p.lines === null ? "Não muda nada" : "Para e avisa"}</dd>
              </div>
            </dl>
            <p className={list.ask}>
              {preview && p.id !== "free" ? (
                <TextLink href={mailto(`Quero o plano ${p.name}`)}>{p.monthly === null ? "Conversar" : "Quero este"}</TextLink>
              ) : p.monthly === null ? (
                <TextLink href={mailto("Tract Enterprise")}>Conversar</TextLink>
              ) : (
                <TextLink href={signUpHref}>{p.monthly === 0 ? "Criar conta grátis" : `Começar no ${p.name}`}</TextLink>
              )}
            </p>
          </li>
        ))}
      </Enter>
      <p className={list.terms}>
        Toda conta começa com 14 dias do plano Pro, sem cartão. Depois continua no Free.{" "}
        {preview
          ? "O Tract está em fase de teste, e os planos pagos ainda não estão à venda. Se quiser um, escreva e avisamos quando abrir."
          : "Você só paga se escolher outro plano."}
      </p>
    </>
  );
}
