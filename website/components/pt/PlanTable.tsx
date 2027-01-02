import { linesPt, moneyPt, type Plan, plans } from "@/lib/plans";
import styles from "./PlanTable.module.css";

const none = "Não tem";
const free = "Sem limite";

function history(days: number | null) {
  if (days === null) return "Sem prazo";
  return days >= 730 ? `${Math.round(days / 365)} anos` : days >= 365 ? "1 ano" : `${days} dias`;
}

const extra = (cents: number | null) => (cents === null ? none : `${moneyPt(cents)} por mês`);
const upTo = (n: number | null) => (n === null ? free : linesPt(n));

/** Each line is something the server really holds back, or somebody really does. See billing/plans.go. */
const groups: { title: string; rows: [string, (p: Plan) => string][] }[] = [
  {
    title: "Conferir",
    rows: [
      ["Linhas de extrato por mês", (p) => upTo(p.lines)],
      ["Linha acima do limite", (p) => (p.lines === null ? "Incluída" : p.extra === null ? "Para e avisa" : moneyPt(p.extra))],
      ["Meios de pagamento conectados", (p) => upTo(p.connections)],
      ["Conexão a mais", (p) => (p.connections === null ? "Incluída" : extra(p.extraConnection))],
      ["Tarifas do contrato conferidas", () => "Sim"],
      ["Fechamento assinado", () => "Sim"],
      ["Baixar todos os dados em planilha", () => "Sim"],
    ],
  },
  {
    title: "Trabalhar em equipe",
    rows: [
      ["Pessoas na conta", (p) => upTo(p.people)],
      ["Pessoa a mais", (p) => (p.people === null ? "Incluída" : extra(p.extraPerson))],
      ["Login da empresa (Google, Microsoft, Okta)", (p) => (p.companyLogin ? "Sim" : none)],
      ["Histórico de quem fez o quê", (p) => history(p.historyDays)],
    ],
  },
  {
    title: "Ligar ao seu sistema",
    rows: [
      ["API e chaves por permissão", () => "Sim"],
      ["Transações no livro próprio", (p) => upTo(p.transactions)],
      ["Licença para os seus servidores", (p) => (p.id === "pro" || p.id === "enterprise" ? "Sim" : none)],
    ],
  },
];

/** The plans next to each other. On a phone it scrolls sideways, with the names in place. */
export function PlanTable() {
  return (
    <>
      <h2 id="compare-title" className={styles.title}>
        Plano por plano.
      </h2>
      <div className={styles.scroll} tabIndex={0} role="region" aria-labelledby="compare-title">
        <table className={`${styles.table} num`}>
          <thead>
            <tr>
              <td />
              {plans.map((p) => (
                <th key={p.id} scope="col">
                  {p.name}
                </th>
              ))}
            </tr>
          </thead>
          {groups.map((group) => (
            <tbody key={group.title}>
              <tr>
                <th scope="rowgroup" colSpan={plans.length + 1}>
                  <span>{group.title}</span>
                </th>
              </tr>
              {group.rows.map(([name, value]) => (
                <tr key={name}>
                  <th scope="row">{name}</th>
                  {plans.map((p) => {
                    const text = value(p);
                    return (
                      <td key={p.id} data-none={text === none || undefined}>
                        {text}
                      </td>
                    );
                  })}
                </tr>
              ))}
            </tbody>
          ))}
        </table>
      </div>
    </>
  );
}
