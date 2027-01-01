import { Enter } from "@/components/motion/Enter";
import { CopyButton } from "@/components/ui/CopyButton";
import { Container, Section } from "@/components/ui/Section";
import { order } from "@/lib/order";
import { TOTAL } from "@/lib/sample-proof";
import { site } from "@/site.config";
import styles from "./Assistant.module.css";

const request = `Leia ${site.url}/llms.txt.

Depois transforme a planilha que vou anexar no modelo de vendas do Tract: um CSV com as colunas data;valor;referencia;descricao e uma linha por venda. Tarifas, estornos e saídas vão com sinal de menos.

Não invente nenhum valor. Se faltar alguma coisa, me pergunte.`;

/** The three lines left in lib/sample-proof.ts, as the assistant would list them. */
const left = [
  ["04/12", "Pix sem venda registrada", "210,00"],
  ["05/12", "Tarifa do banco que ninguém lançou", "−29,90"],
  ["04/12", "Venda 2044, que não caiu", "180,10"],
] as const;

/** The one dark thing on the sheet: the same answer, asked in words. */
export function Assistant() {
  return (
    <Section id="assistentes" ground="paper" labelledBy="assistant-title">
      <Container>
        <div className={styles.island} data-ground="carbon">
          <div className={styles.words}>
            <h2 id="assistant-title">Pergunte ao Claude o que não bateu.</h2>
            <p>
              Ligue a sua conta ao assistente e pergunte com as suas palavras. Ele responde com as linhas do seu extrato, e
              não consegue mudar nada.
            </p>
            <p className={styles.small}>
              Funciona em qualquer plano do Claude. No ChatGPT, só nos planos Business, Enterprise e Edu.
            </p>
          </div>
          <Enter as="figure" className={`${styles.chat} num`}>
            <p className={styles.ask} data-move="right">
              O que não bateu em dezembro?
            </p>
            <div className={styles.answer} data-move="open" style={order(0, 420)}>
              <p>Os dois lados somam R$ {TOTAL}, mas três linhas ficaram sem par:</p>
              <ul>
                {left.map(([date, text, amount]) => (
                  <li key={amount}>
                    <span>{date}</span>
                    <span>{text}</span>
                    <b>{amount}</b>
                  </li>
                ))}
              </ul>
              <p>
                210,00 menos 29,90 dá 180,10, o valor exato da venda 2044. Comece vendo se aquele Pix é dela.
              </p>
            </div>
            <figcaption>Conversa ilustrativa, com dados inventados.</figcaption>
          </Enter>
        </div>
        <div className={styles.tidy}>
          <h3>A planilha de vendas está bagunçada?</h3>
          <p>
            Copie um pedido pronto, cole no assistente que você usa e anexe a planilha. Ele devolve o arquivo no modelo do
            Tract. Antes, apague as colunas com nome ou CPF de clientes.
          </p>
          <div className={styles.copy}>
            <span>Pedido para arrumar a planilha</span>
            <CopyButton text={request} label="Pedido para arrumar a planilha" locale="pt" />
          </div>
          <details>
            <summary>Ler o pedido antes</summary>
            <p>{request}</p>
          </details>
        </div>
      </Container>
    </Section>
  );
}
