# Parte de uso do produto e billing — desenho

Data: 28/12/2026. Estado: proposta, aguardando suas decisões (seção final).
O site de marketing é outra entrega (`website/`); este documento trata de **usar** o Tract.

## Intenção

Alguém chega, entende, começa sozinho e vê o primeiro resultado em minutos, tanto
rodando no próprio servidor quanto pagando pela versão hospedada. A referência é o
padrão comum nas grandes do setor: um console único, lista de primeiros passos,
ambiente de teste separado do real, chaves de API visíveis e gerenciáveis, e uso e
cobrança dentro do produto.

## Hoje

- Uma tela HTML (`/reconciliation/ui`), sem login; o usuário cola a chave de API.
- Cadastro self-serve existe no PR 2, sem separação de dados por conta.
- Billing: planos, cota por linha, trial, checkout Paddle e licença offline.
- Um deploy atende uma organização.

## Duas edições, um só código

| | Self-hosted | Cloud (paga) |
|---|---|---|
| Onde roda | no servidor do cliente | operado por você |
| Acesso | chave mestra e usuário local | e-mail e senha ou link mágico |
| Contas | uma organização | várias, isoladas |
| Limites | nenhum; licença define o direito de uso | cota por plano |
| Cobrança | licença comercial, verificada offline | assinatura pelo Paddle |
| Console | o mesmo | o mesmo, mais "Plano e uso" |

A diferença é configuração (`billing.enabled` e um `edition`), nunca um fork.

**Licença:** BSL-1.1, que não é open source. Desde 29/12/2026 (branch
`chore/production-use-grant`) libera produção grátis até 300 linhas de extrato e 300
lançamentos de ledger por mês, sem revenda como serviço.

## Jornada

1. **Entrar.** Cloud: criar conta, confirmar e-mail. Self-hosted: `docker compose up`,
   abrir `/app`, criar o primeiro usuário com a chave mestra.
2. **Primeiro resultado sem configurar nada:** botão "usar dados de exemplo".
3. **Lista de primeiros passos:** conectar fonte ou subir extrato → importar o livro →
   rodar a conciliação → resolver um achado → assinar o primeiro fechamento.
4. **Rotina:** abrir o console e ver o que precisa de atenção hoje.

## Console (`/app`)

| Área | Conteúdo | API existente |
|---|---|---|
| Início | primeiros passos, achados abertos, último fechamento | parcial |
| Conciliações | runs, pares com explicação, revisar e rejeitar | sim |
| Achados | filtros por gravidade, resolver, preparar ajuste | sim |
| Fechamentos | assinar, histórico, exportar | sim; exportar não |
| Fontes | conectar provedor, subir arquivo, agenda | sim |
| Desenvolvedores | chaves, webhooks, exemplos | chaves e hooks sim |
| Plano e uso | plano, barra de uso, faturas, licença | sem faturas |
| Configurações | organização, usuários, notificações | não |

Estados obrigatórios em cada área: vazio (com a próxima ação), carregando, erro com o
que fazer, e sem permissão.

**Teste e produção:** um seletor no topo. Dados de teste não contam na cota.

**Tecnologia:** React, no mesmo projeto do studio (`web/`), embutido no binário, para
o self-hosted continuar sendo um só executável.

## Billing no produto

- Uso visível o tempo todo; aviso em 80% e 100% da cota.
- Plano grátis: bloqueia ao estourar, com o que fazer. Pago: nunca bloqueia, mostra o
  excedente estimado.
- Trial de 14 dias iniciado dentro do console, sem cartão.
- Upgrade, troca mensal/anual e cancelamento pelo checkout e portal do Paddle.
- Self-hosted: tela "Licença" para colar o token e ver validade e plano. Licença
  vencida avisa; nunca impede ler ou exportar os próprios dados.
- Pix e boleto: fora deste desenho.

## Ordem de construção

1. **Isolamento por conta** (bloqueia a Cloud). Todo dado de reconciliação ganha dono.
2. **Login e usuários** (dono, financeiro, só leitura).
3. **Console:** início, conciliações, achados, fechamentos, fontes.
4. **Plano e uso** e licença.
5. Teste/produção, webhooks na tela, exportações.

Cada etapa vira um plano próprio e termina utilizável. O self-hosted já se beneficia
das etapas 2 e 3 sem a 1.

## Não fazer agora

SSO, permissões customizadas, app móvel, múltiplas moedas de cobrança, marketplace de
integrações.

## Decisões suas

1. **Licença.** Decidida: liberação de produção até o limite do plano Free.
2. **Cloud agora ou depois?** Recomendo self-hosted com console primeiro, Cloud depois
   do isolamento.
3. **Idioma do console:** recomendo português primeiro, com inglês preparado.
