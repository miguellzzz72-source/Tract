import { Enter } from "@/components/motion/Enter";
import list from "@/components/pricing/Plans.module.css";
import { TextLink } from "@/components/ui/Button";
import { order } from "@/lib/order";
import { linesPt, moneyPt, type Plan, type PlanId, plans } from "@/lib/plans";
import { buyHref, mailto, selling, signUpHref } from "@/site.config";

const who: Record<PlanId, string> = {
  free: "Para conferir o seu próprio extrato",
  starter: "Para quem fecha o mês na mão",
  pro: "Para quem recebe muitos pagamentos por dia",
  enterprise: "Para volume grande ou regras próprias",
};

function team({ people, connections }: Plan) {
  if (people === null) return "Pessoas e conexões sem limite";
  return `${people} pessoas e ${connections === null ? "conexões sem limite" : connections === 1 ? "1 conexão" : `${connections} conexões`}`;
}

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
                <dt>{p.extra !== null ? `Linha a mais, ${moneyPt(p.extra)}` : p.lines === null ? "Com o que a sua operação pedir" : "No limite, para e avisa"}</dt>
                <dd>{team(p)}</dd>
              </div>
            </dl>
            <p className={list.ask}>
              {p.monthly === null ? (
                <TextLink href={mailto("Tract Enterprise")}>Conversar</TextLink>
              ) : (
                <TextLink href={p.monthly === 0 ? signUpHref : buyHref(p.id)}>{p.monthly === 0 ? "Criar conta grátis" : `Assinar o ${p.name}`}</TextLink>
              )}
            </p>
          </li>
        ))}
      </Enter>
      <p className={list.terms}>
        Toda conta começa com 14 dias do plano Pro, sem cartão. Depois continua no Free.{" "}
        {!selling
          ? "O Tract está em fase de teste: dá para montar o plano e ver a conta, e o pagamento ainda não abriu."
          : "Você só paga se escolher outro plano."}
      </p>
    </>
  );
}
