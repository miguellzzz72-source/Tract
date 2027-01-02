import { Enter } from "@/components/motion/Enter";
import type { Locale } from "@/lib/shell";
import { order } from "@/lib/order";
import styles from "./Adds.module.css";

const words = {
  pt: {
    paid: "Repasse do cartão",
    day: "27/12",
    total: "731,58",
    sales: [["Venda 201", "24/12", "210,33"], ["Venda 202", "24/12", "180,27"], ["Venda 203", "25/12", "340,98"]],
    verdict: "Causa provada",
    says: "Este depósito paga 3 vendas de uma vez. Somadas, elas dão R$ 731,58.",
    note: "Dados inventados. O texto da causa é o que o Tract escreve.",
  },
  en: {
    paid: "Card payout",
    day: "Dec 27",
    total: "731.58",
    sales: [["Order 201", "Dec 24", "210.33"], ["Order 202", "Dec 24", "180.27"], ["Order 203", "Dec 25", "340.98"]],
    verdict: "Proved cause",
    says: "This deposit pays 3 sales at once. Together they are $731.58.",
    note: "Illustrative data. The cause is worded as Tract words it.",
  },
} as const;

/** One deposit beside the sales it pays. Each sheet is as tall as its money, so they fill it exactly. */
export function Adds({ locale }: { locale: Locale }) {
  const t = words[locale];
  const rows = t.sales.map(([, , amount]) => `${Number(amount.replace(",", "."))}fr`).join(" ");
  return (
    <Enter as="figure" className={`${styles.figure} num`}>
      <div className={styles.sheets}>
        <p className={styles.deposit} data-move="left">
          <span>{t.paid}</span>
          <span>{t.day}</span>
          <b>{t.total}</b>
        </p>
        <ul className={styles.sales} style={{ gridTemplateRows: rows }}>
          {t.sales.map(([name, day, amount], i) => (
            <li key={name} data-move="right" style={order(i, 160)}>
              <span>{name}</span>
              <span>{day}</span>
              <b>{amount}</b>
            </li>
          ))}
        </ul>
      </div>
      <p className={styles.says}>
        <b>{t.verdict}</b> {t.says}
      </p>
      <figcaption>{t.note}</figcaption>
    </Enter>
  );
}
