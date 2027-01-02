import shared from "@/components/home/Shared.module.css";
import styles from "@/components/pt/Pt.module.css";
import { TextLink } from "@/components/ui/Button";
import { Container, Section } from "@/components/ui/Section";
import { pageMeta } from "@/lib/metadata";
import { mailto, preview, site } from "@/site.config";

export const metadata = pageMeta({
  title: "Privacidade",
  description: "O que o Tract guarda, para que serve, onde fica e como pedir para apagar.",
  path: "/privacidade/",
  locale: "pt",
});

export default function Privacy() {
  return (
    <>
      <Section ground="black" labelledBy="privacy-title">
        <Container>
          <div className={shared.head}>
            <h1 id="privacy-title">O que fica guardado, e por quê.</h1>
            <p>Vale para o site e para as contas criadas no Tract na nuvem. Atualizado em 1 de janeiro de 2027.</p>
          </div>
        </Container>
      </Section>
      <Section ground="paper">
        <Container>
          <div className={styles.read}>
            <section>
              <h2>O que você nos dá</h2>
              <ul>
                <li>Seu nome, e-mail e o nome da empresa, para criar a conta e falar com você.</li>
                <li>O CNPJ ou CPF, o telefone e o país da empresa, só se você for assinar um plano. Servem para a cobrança e para falar com você.</li>
                <li>Sua senha, guardada de um jeito que nem nós conseguimos ler.</li>
                <li>
                  As linhas dos arquivos que você envia, com tudo o que estiver escrito nelas: data, valor, descrição e
                  número do pedido. O extrato pode trazer na descrição o nome de quem pagou.
                </li>
                <li>A chave do seu meio de pagamento, se você ligar um. Ela é guardada cifrada.</li>
                <li>
                  O endereço de aviso do seu navegador, se você ligar o resumo do dia, e o nome dele, como Chrome no
                  Android. O endereço é guardado cifrado e apagado quando você desliga.
                </li>
              </ul>
            </section>
            <section>
              <h2>O que o Tract anota sozinho</h2>
              <p>
                Quem entrou, quem mudou o quê e quando, com o endereço de internet usado. Serve para você conferir a sua
                própria conta e para nós percebermos um acesso indevido.
              </p>
            </section>
            <section>
              <h2>Para que usamos</h2>
              <p>
                Para fazer a conferência que você pediu, proteger a conta e atender você. Não vendemos seus dados, não
                mostramos anúncios e não usamos seus arquivos para treinar inteligência artificial.
              </p>
            </section>
            <section>
              <h2>Onde ficam</h2>
              <p>
                O aplicativo roda na Render e o banco de dados fica na Neon. São empresas de fora do Brasil, que guardam os
                dados por nossa conta. O site é entregue pela Cloudflare. O resumo do dia passa pela empresa do seu navegador, como
                Google, Apple, Microsoft ou Mozilla, e vai cifrado: ela leva o aviso e não consegue ler.
              </p>
            </section>
            {preview && (
              <section>
                <h2>Enquanto estamos em teste</h2>
                <p>
                  Não prometemos guardar o que você envia. Fique com os arquivos originais e apague nomes e CPF de clientes
                  antes de enviar.
                </p>
              </section>
            )}
            <section>
              <h2>Cookies</h2>
              <p>
                O aplicativo usa só os necessários para você entrar e continuar conectado. O site não usa cookies nem ferramentas de medição. Ele
                guarda no seu navegador apenas se você quer ver as animações e a linguagem que escolheu na documentação.
              </p>
            </section>
            <section>
              <h2>Seus direitos</h2>
              <p>
                Quem é dono da conta baixa todos os dados da empresa quando quiser, em planilhas, na tela Minha conta. Você
                também pode pedir a correção do que estiver errado ou o fim da conta e de tudo o que há nela. Escreva para <TextLink href={mailto("Privacidade")}>{site.email}</TextLink> com o e-mail da conta.
              </p>
            </section>
          </div>
        </Container>
      </Section>
    </>
  );
}
