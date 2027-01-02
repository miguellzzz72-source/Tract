import shared from "@/components/home/Shared.module.css";
import { QuestionList, type Question } from "@/components/pricing/Faq";
import { Calculator } from "@/components/pt/Calculator";
import { Ending } from "@/components/pt/Ending";
import { PlanGrid } from "@/components/pt/PlanGrid";
import { PlanTable } from "@/components/pt/PlanTable";
import { providers } from "@/components/pt/text";
import { TextLink } from "@/components/ui/Button";
import { Container, Section } from "@/components/ui/Section";
import { pageMeta } from "@/lib/metadata";
import { mailto, preview, selling, site, startHref } from "@/site.config";

export const metadata = pageMeta({
  title: "Preços",
  description: "Grátis até 300 linhas de extrato por mês. Planos pagos a partir de R$ 497 por mês, por Pix e sem fidelidade.",
  path: "/precos/",
  locale: "pt",
});

const testing: Question = {
  q: "O que quer dizer fase de teste?",
  a: "Que o Tract é novo e ainda roda num servidor simples. O aplicativo pode demorar perto de um minuto para abrir e pode ficar fora do ar. Guarde os arquivos originais e apague nomes e CPF de clientes antes de enviar.",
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
    a: !selling
      ? "Não. Nesta fase de teste ninguém paga nada. Quando os planos abrirem, o pagamento será por Pix, e nada será cobrado sozinho."
      : "Não. O plano pago é pago por Pix, dentro da sua conta. Nada é cobrado sozinho: cada período é um Pix que você decide pagar.",
  },
  {
    q: "O que é uma conexão?",
    a: `Um meio de pagamento ligado direto ao Tract, como ${providers}. Ele busca os pagamentos sozinho todo dia. Extrato enviado em arquivo não conta.`,
  },
  {
    q: "E se o meu plano acabar?",
    a: "A conta volta para o Free. Tudo o que você já conferiu continua lá, e ninguém da equipe perde o acesso. Só não dá para acrescentar mais do que o Free permite.",
  },
  {
    q: "E se eu quiser sair?",
    a: "Você baixa tudo o que a empresa tem no Tract, em planilhas que abrem no Excel, com um botão em Minha conta. Vale em qualquer plano, inclusive no Free.",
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
            <h1 id="prices-title">Pague pelo tamanho da sua operação.</h1>
            <p>Todos fazem a mesma conferência. Mudam o volume, a equipe e o que se liga ao seu sistema.</p>
          </div>
          <PlanGrid />
          <Calculator />
        </Container>
      </Section>
      <Section ground="mist" labelledBy="compare-title">
        <Container>
          <PlanTable />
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
