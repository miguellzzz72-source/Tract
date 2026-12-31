import { Enter } from "@/components/motion/Enter";
import { CodeBlock } from "@/components/ui/CodeBlock";
import { Container, Section } from "@/components/ui/Section";
import { order } from "@/lib/order";
import { site } from "@/site.config";
import styles from "./Pt.module.css";

const request = `Leia ${site.url}/llms.txt.

Depois transforme a planilha que vou anexar no modelo de vendas do Tract: um CSV com as colunas data;valor;referencia;descricao e uma linha por venda. Tarifas, estornos e saídas vão com sinal de menos.

Não invente nenhum valor. Se faltar alguma coisa, me pergunte.`;

export function Assistant() {
  return (
    <Section ground="black" labelledBy="assistant-title">
      <Container>
        <Enter className={styles.split}>
          <div className={styles.words}>
            <h2 id="assistant-title" data-move="write">Planilha bagunçada? Peça para a sua IA arrumar.</h2>
            <p data-move="write" style={order(1, 140)}>
              Copie este pedido, cole no Claude, no ChatGPT ou no assistente que você usa e anexe a planilha. Ele devolve o
              arquivo pronto para enviar ao Tract.
            </p>
            <p className={styles.small} data-move="write" style={order(2, 140)}>
              Se a planilha tiver nome ou CPF de clientes, apague essas colunas antes. O Tract não precisa delas.
            </p>
          </div>
          <div data-move="right" style={order(0, 320)}>
            <CodeBlock title="Pedido para o assistente" code={request} prose locale="pt" />
          </div>
        </Enter>
      </Container>
    </Section>
  );
}
