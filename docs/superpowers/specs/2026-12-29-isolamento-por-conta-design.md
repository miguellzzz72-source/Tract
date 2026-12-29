# Isolamento por conta — desenho

Data: 29/12/2026. Estado: aguardando aprovação.

## Intenção

Várias contas no mesmo deploy, sem uma ver ou alterar nada da outra. É a condição
para ligar o cadastro público (PR 2) e vender a versão hospedada.

## Hoje

- A interface de armazenamento da conciliação (`reconciliation/store.go`) não recebe
  dono em nenhum método. Listagens devolvem tudo.
- Lançamentos importados têm `external_id` único **no deploy inteiro**: duas contas
  com o mesmo número de pedido colidiriam.
- A conta de cada fonte escolhe um `ledger_id` livremente, e no modo `ledger` o
  matcher lê as transações desse ledger.
- A chave do cadastro só alcança conciliação, billing e chaves de API. Billing e
  chaves já são separados por dono.

## Escopo

Isolar **a conciliação**. O ledger, workflows, identidades e hooks continuam de uma
organização só: a chave de cadastro não os alcança, e assim deve continuar.

Na edição self-hosted nada muda para quem usa: existe uma conta, a `default`.

## Abordagens

1. **Coluna `owner_id` e armazenamento já preso ao dono (recomendo).** O handler pede
   `store.For(owner)` e recebe uma visão que só enxerga aquela conta. Não há como
   esquecer o filtro, porque não existe método sem dono. Os workers percorrem conta
   por conta.
2. Row-Level Security do PostgreSQL. Proteção no próprio banco, mas cada requisição e
   cada job precisa fixar a conta na conexão, e um erro nisso é silencioso com pool.
   Pode ser acrescentada depois como segunda barreira.
3. Um deploy por cliente (`scripts/provision-client.sh`). Sem código, mas sem
   cadastro público.

## Desenho (abordagem 1)

**Banco.** `owner_id TEXT NOT NULL DEFAULT 'default'` em fontes, ingests, registros,
lançamentos importados, runs, pares, achados, regras e rascunhos de ajuste,
fechamentos e eventos de webhook. A unicidade de lançamentos passa a ser
`(owner_id, external_id)`; a de eventos de webhook inclui a fonte. Dados existentes
ficam com `default`.

**Armazenamento.** `For(owner)` devolve o `Store` atual, já filtrado. Toda leitura
filtra, toda escrita carimba, e um id de outra conta responde **404**, igual a um id
inexistente.

**Quem é o dono.** O da chave de API. A chave mestra usa `default`.

**Ledger.** Contas que não são `default` conciliam **somente contra o livro
importado** (modo `erp`), e `config.ledger_id` é recusado. Isso fecha a leitura do
ledger do operador e dispensa o cliente de configurar
`TRACT_RECONCILIATION_CANDIDATE_SOURCE`.

**Sem chave.** Webhooks de provedor descobrem a conta pela fonte. Jobs agendados
percorrem as contas; notificações vão para o destino da própria conta ou para nenhum,
nunca para o destino global do operador.

**Acrescentado no planejamento.** O reconciliador antigo (`/reconciliation/upload`,
`/matching-rules`, `/start`, `/start-instant`, `/reconciliation/:id`) é alcançado pela
chave de cadastro e lê o ledger inteiro: contas recebem 403. Webhooks de provedor
usam um segredo único do deploy, então não são aceitos para fontes de contas, que
usam o pull agendado. Conta de cadastro é o dono com prefixo `acct_`; qualquer outro
dono de chave continua em `default`.

**Trava.** Com `signup_enabled` ligado, o servidor não sobe se `server.secure` estiver
desligado.

## Como provar

Um teste cria as contas A e B com dados e, **para cada rota** que a chave de cadastro
alcança, tenta com B ler, listar, alterar e apagar o que é de A. A lista de rotas vem
do roteador, então uma rota nova sem cobertura faz o teste falhar. Roda contra
PostgreSQL de verdade no CI.

## Fora

Usuários e papéis dentro da conta, limites de taxa por conta, exclusão de conta e
isolamento do ledger.

## Ordem

1. Migração e `For(owner)`, com o self-hosted inalterado.
2. Handlers, webhooks e workers usando a visão da conta.
3. Teste de todas as rotas e revisão separada de segurança.
4. Só então integrar o PR 2 e permitir `signup_enabled`.
