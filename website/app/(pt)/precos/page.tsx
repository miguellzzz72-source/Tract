import shared from "@/components/home/Shared.module.css";
import { QuestionList, type Question } from "@/components/pricing/Faq";
import { Calculator } from "@/components/pt/Calculator";
import { Ending } from "@/components/pt/Ending";
import { PlanList } from "@/components/pt/PlanList";
import { providers } from "@/components/pt/text";
import { TextLink } from "@/components/ui/Button";
import { Container, Section } from "@/components/ui/Section";
import { pageMeta } from "@/lib/metadata";
import { mailto, preview, site, startHref } from "@/site.config";

export const metadata = pageMeta({
  title: "Preços",
  description: "Grátis até 300 linhas de extrato por mês. Planos pagos a partir de R$ 497 por mês, sem fidelidade.",
  path: "/precos/",
  locale: "pt",
});

const testing: Question = {
  q: "O que quer dizer fase de teste?",
  a: "Que você usa de graça e nos conta o que faltou. O aplicativo pode demorar perto de um minuto para abrir e pode ficar fora do ar. Guarde os arquivos originais e apague nomes e CPF de clientes antes de enviar.",
};

const questions: Question[] = [
  ...(preview ? [testing] : []),
  {
    q: "O que é uma linha de extrato?",
    a: "Cada entrada ou saída que aparece no extrato: um Pix, uma tarifa, um depósito. Enviar o mesmo arquivo duas vezes conta uma vez só. As linhas da sua planilha de vendas não contam.",
  },
  {
    q: "Preciso saber programar ou instalar alguma coisa?",
    a: "Não. Tudo acontece no navegador, no computador ou no celular.",
  },
  {
    q: "Preciso colocar cartão?",
    a: preview
      ? "Não. Nesta fase de teste ninguém paga nada. Quando os planos abrirem, o pagamento será por Pix, e nada será cobrado sozinho."
      : "Não. O plano pago é pago por Pix, dentro da sua conta. Nada é cobrado sozinho: cada período é um Pix que você decide pagar.",
  },
  {
    q: "O que acontece se eu passar do limite?",
    a: "No Free, o Tract para de aceitar linhas novas e avisa. No Starter e no Pro ele continua, e a linha a mais custa o valor da tabela.",
  },
  {
    q: "Meu sistema não gera planilha. E agora?",
    a: "Dentro da conta há um modelo com as colunas certas para você preencher. Também dá para pedir a um assistente de IA que monte o arquivo.",
  },
  {
    q: "Dá para ligar direto no meu meio de pagamento?",
    a: `Sim: ${providers}. Você cola a chave de leitura uma vez, e o Tract busca os pagamentos todo dia.`,
  },
  {
    q: "O Tract mexe no meu dinheiro?",
    a: "Não. Ele lê o extrato e compara. Não paga, não transfere e não guarda dinheiro.",
  },
  {
    q: "Posso rodar o Tract nos servidores da minha empresa?",
    a: (
      <>
        Pode. O <TextLink href={startHref}>guia em inglês</TextLink> mostra como, e o uso em produção pede uma licença. Escreva
        para <TextLink href={mailto("Licença do Tract")}>{site.email}</TextLink>.
      </>
    ),
  },
];

export default function Prices() {
  return (
    <>
      <Section ground="black" labelledBy="prices-title">
        <Container>
          <div className={shared.head}>
            <h1 id="prices-title">Pague pelo tamanho do seu extrato.</h1>
            <p>Os planos fazem a mesma conferência. O que muda é quantas linhas do banco você confere por mês.</p>
          </div>
          <PlanList heading="h2" />
          <Calculator />
        </Container>
      </Section>
      <Section ground="paper" labelledBy="faq-title">
        <Container>
          <QuestionList title="Perguntas diretas." items={questions} />
        </Container>
      </Section>
      <Ending />
    </>
  );
}
