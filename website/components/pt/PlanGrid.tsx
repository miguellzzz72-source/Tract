import { Button, TextLink } from "@/components/ui/Button";
import { linesPt, moneyPt, type Plan, type PlanId, plans } from "@/lib/plans";
import { buyHref, mailto, selling, signUpHref } from "@/site.config";
import styles from "./PlanGrid.module.css";

const who: Record<PlanId, string> = {
  free: "Para conferir o seu próprio extrato.",
  starter: "Para quem fecha o mês na mão.",
  pro: "Para quem recebe muitos pagamentos por dia.",
  enterprise: "Para volume grande ou regras próprias, com o preço combinado.",
};

const history = (days: number) => (days >= 730 ? `${Math.round(days / 365)} anos` : days >= 365 ? "1 ano" : `${days} dias`);

/** What changes from one plan to the next. Everything else is the same in all of them. */
function includes(p: Plan) {
  return [
    `${linesPt(p.lines ?? 0)} linhas de extrato por mês`,
    p.extra === null ? "No limite, para e avisa" : `Linha a mais por ${moneyPt(p.extra)}`,
    `${p.people} pessoas na conta`,
    p.connections === null
      ? "Meios de pagamento sem limite"
      : p.connections === 1
        ? "1 meio de pagamento ligado"
        : `${p.connections} meios de pagamento ligados`,
    `${history(p.historyDays ?? 0)} de histórico de quem fez o quê`,
    ...(p.companyLogin ? ["Entrada pelo login da empresa"] : []),
  ];
}

type Props = { title?: string; titleId?: string };

/** Three prices read across, and the one that is agreed in a line of its own. Shared by the home and /precos/. */
export function PlanGrid({ title, titleId }: Props) {
  const Name = title ? "h3" : "h2";
  return (
    <>
      {title && (
        <h2 id={titleId} className={styles.title}>
          {title}
        </h2>
      )}
      <ul className={`${styles.grid} num`}>
        {plans.map((p) =>
          p.monthly === null ? (
            <li key={p.id} className={styles.agreed}>
              <Name>{p.name}</Name>
              <p>{who[p.id]}</p>
              <TextLink href={mailto("Tract Enterprise")}>Conversar</TextLink>
            </li>
          ) : (
            <li key={p.id} className={styles.plan}>
              <Name>{p.name}</Name>
              <p className={styles.who}>{who[p.id]}</p>
              <p className={styles.price}>
                <b>{moneyPt(p.monthly)}</b> <span>por mês</span>
              </p>
              <p className={styles.year}>{p.yearly === null ? "Sem prazo para acabar" : `ou ${moneyPt(p.yearly)} por ano`}</p>
              <Button href={p.monthly === 0 ? signUpHref : buyHref(p.id)} variant={p.monthly === 0 ? "solid" : "outline"}>
                {p.monthly === 0 ? "Criar conta grátis" : `Assinar o ${p.name}`}
              </Button>
              <ul className={styles.has}>
                {includes(p).map((t) => (
                  <li key={t}>{t}</li>
                ))}
              </ul>
            </li>
          ),
        )}
      </ul>
      <p className={styles.terms}>
        Toda conta começa com 14 dias do plano Pro, sem cartão. Depois continua no Free.{" "}
        {selling
          ? "Você só paga se escolher outro plano."
          : "O Tract está em fase de teste: dá para montar o plano e ver a conta, e o pagamento ainda não abriu."}
        {title && (
          <>
            {" "}
            <TextLink href="/precos/">Comparar os planos</TextLink>
          </>
        )}
      </p>
    </>
  );
}
