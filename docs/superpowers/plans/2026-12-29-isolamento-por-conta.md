# Isolamento por conta — plano de implementação

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Contas criadas pelo cadastro não veem nem alteram dados de conciliação de ninguém além delas.

**Architecture:** O `Api` e os workers deixam de receber um `reconciliation.Store` e passam a receber um `reconciliation.Stores`, cujo único acesso a dados é `For(owner)`. Esquecer o dono vira erro de compilação. No PostgreSQL cada consulta filtra por `owner_id`; em memória há um `MemoryStore` por conta.

**Tech Stack:** Go, PostgreSQL, gin.

**Spec:** `docs/superpowers/specs/2026-12-29-isolamento-por-conta-design.md`

## Global Constraints

- Trabalhar em um worktree, branch `feat/account-isolation`, criada de `origin/feat/self-serve-signup` com `origin/main` integrado (merge sem conflitos). Outras sessões usam a pasta principal: não trocar de branch nela.
- Conta de cadastro = dono de chave com prefixo `acct_`. Qualquer outro dono, chave mestra ou modo inseguro usa `default`. Não consultar o billing para decidir isso.
- Id de outra conta responde **404**, igual a id inexistente.
- No self-hosted (`default`) o comportamento atual não muda; os testes existentes passam sem alterar asserções.
- Sem dependências novas; arquivos novos abaixo de 500 linhas; commits sem `Co-Authored-By`; sem push sem pedir.
- Não há PostgreSQL local: testes de banco leem `TRACT_TEST_POSTGRES_DSN`, pulam sem ela, e rodam no CI. Um teste pulado não conta como verificado; dizer isso no relatório.

## Review Focus

1. Deploy existente com chave de dono `ana@finance` continua vendo os dados de `default`.
2. Chave filha criada por uma conta (`api-keys:write`) mantém o dono `acct_`.
3. Billing desligado depois do cadastro: chaves `acct_` continuam isoladas.
4. `?source_id=` de outra conta em listagens devolve lista vazia ou 404, nunca dados.
5. Relatório de piloto sem `source_id` inclui só fechamentos da própria conta.

---

### Task 1: Armazenamento por conta

**Files:** Create `sql/1796400000.sql`, `reconciliation/stores.go`, `reconciliation/stores_test.go`. Modify `reconciliation/store_postgres*.go`, `reconciliation/store.go`.

**Interfaces — Produces:**

```go
const DefaultOwner = "default"
type Stores interface {
	For(owner string) Store                                        // owner vazio = DefaultOwner
	Owners(ctx context.Context) ([]string, error)                  // donos com fontes, ordenados
	SourceOwner(ctx context.Context, sourceID string) (string, error) // ErrSourceNotFound se não houver
}
func NewPostgresStores(db *sql.DB) Stores
func NewMemoryStores() Stores
```

(Usar o erro de "fonte não encontrada" que o pacote já define.) `NewPostgresStore(db)` passa a ser removido ao fim da Task 3; `NewMemoryStore()` continua.

- [ ] **Step 1: Teste comum às duas implementações** `testStoreIsolation(t, Stores)`, chamado por `TestMemoryStoresIsolation` e `TestPostgresStoresIsolation` (pula sem DSN). Para **cada método de `Store`**: criar em A, chamar com B e exigir não encontrado ou vazio; e B não altera o que é de A (`UpdateSource`, `ReviewPair`, `ResolveException`, `Approve`/`RejectAdjustment`, `DeactivateAdjustmentRule`, `CreateClose`, gravações filhas com `run_id`/`source_id` de A). Também:

```go
// A e B importam lançamento com external_id "PED-1": stored == 1 para cada
// Owners() == []string{"acct_a","acct_b"}; SourceOwner(fonteDeA) == "acct_a"
// mesmo event id de webhook em fontes de A e B: ambos novos
```

- [ ] **Step 2:** `go test -buildvcs=false ./reconciliation/ -run Isolation`; esperado: não compila.
- [ ] **Step 3: Migração** `+migrate Up/Down` no formato das existentes: `owner_id TEXT NOT NULL DEFAULT 'default'` nas tabelas `reconciliation_{sources,ingests,records,candidates,runs,pairs,exceptions,adjustment_rules,adjustment_drafts,closes,webhook_events}`; trocar `UNIQUE(external_id)` dos candidates por `UNIQUE(owner_id, external_id)`; chave dos webhook events passa a `(source_id, event_id)`; índices `(owner_id, ...)` nas listagens.
- [ ] **Step 4: Implementar.** `PostgresStore` ganha campo `owner`; toda consulta filtra e toda escrita carimba; escrita que referencia um pai verifica que o pai é do mesmo dono. `MemoryStores` = `map[string]*MemoryStore` com mutex. `PruneWebhookEvents` apaga só do dono da visão.
- [ ] **Step 5:** `go test -buildvcs=false ./reconciliation/`; esperado PASS.
- [ ] **Step 6:** commit `feat(reconcile): scope the reconciliation store by account`.

### Task 2: API

**Files:** Create `api/account_scope.go`, `api/account_scope_test.go`. Modify `api/api.go`, `api/reconciliation_*.go`, `api/billing.go`, `cmd/server.go`, helpers de teste de `api/`.

**Interfaces — Consumes:** Task 1. **Produces:**

```go
func (a Api) WithReconciliation(stores reconciliation.Stores) *Api // assinatura atual, novo tipo
func (a Api) accountOwner(c *gin.Context) string                   // regra do prefixo acct_
func (a Api) recon(c *gin.Context) reconciliation.Store             // For(accountOwner(c))
```

- [ ] **Step 1: Testes que falham**

```go
// TestAccountOwner: master, inseguro e dono "ana@finance" -> "default"; "acct_x" -> "acct_x"
// TestAccountRejectsLedgerID: conta acct_ criando/atualizando fonte com config.ledger_id -> 400
// TestAccountMatchesImportedLedgerOnly: com candidate source "ledger", conta acct_ casa
//   só com o livro importado dela; nunca com transações do ledger
// TestAccountCannotUseCoreReconciliation: acct_ em /reconciliation/upload,
//   /matching-rules (POST, PUT, DELETE), /start, /start-instant, GET /reconciliation/:id -> 403
// TestAccountWebhookRefused: entrega para fonte de acct_ -> 404 e nada gravado
```

- [ ] **Step 2:** `go test -buildvcs=false ./api/ -run 'Account'`; esperado FAIL.
- [ ] **Step 3: Implementar.** Substituir o campo `recon` pelo `Stores`. Para conta `acct_`: candidatos = `reconciliation.ERPCandidates{Store: view}`; `config.ledger_id` recusado; rotas do reconciliador antigo (`api/api.go:217-223`) respondem 403; webhook recusado, porque o segredo é um só por deploy (a conta usa o pull agendado). Webhook de fonte `default` resolve o dono com `SourceOwner`.
- [ ] **Step 4:** `go test -buildvcs=false ./api/ -run 'Account|Reconciliation|Signup|Billing|OpenAPI'`; esperado PASS, sem mudar asserções antigas.
- [ ] **Step 5:** commit `feat(api): serve reconciliation data through the caller's account`.

### Task 3: Workers

**Files:** Modify `cmd/workers.go`, `cmd/workers_test.go`, `reconciliation/pull.go` se necessário.

**Interfaces — Consumes:** `Stores`, `SourceOwner`. **Produces:**

```go
func pullAllAccounts(ctx context.Context, stores reconciliation.Stores, ...) (*reconciliation.PullReport, error)
```

- [ ] **Step 1: Testes que falham:** `TestPullAllAccounts` (A e B são puxadas, cada uma casa só com o próprio livro; falha de A não impede B), `TestAccountPullDoesNotNotifyOperator` (notificador global não recebe nada de `acct_`; recebe de `default`), `TestPruneAllAccounts`.
- [ ] **Step 2:** `go test -buildvcs=false ./cmd -run 'Accounts|Notify'`; esperado FAIL. Se o pacote exigir Postgres para iniciar, mover a lógica testada para `reconciliation/` e testar lá.
- [ ] **Step 3: Implementar** nos pontos de pull agendado, pull disparado por webhook e limpeza; remover `NewPostgresStore` e seus usos.
- [ ] **Step 4:** `go build ./... && go vet ./...` sem saída; testes da Step 2 PASS.
- [ ] **Step 5:** commit `feat(workers): run scheduled reconciliation per account`.

### Task 4: Prova de todas as rotas e trava

**Files:** Create `api/account_isolation_test.go`. Modify `cmd/server.go`, `cmd/server_test.go`, `README.md`, `.github/workflows/go.yml` só se o DSN de teste não estiver definido lá.

**Interfaces — Consumes:** Tasks 2 e 3; `signupKeyScopes` de `api/signup.go`.

- [ ] **Step 1: `TestEveryRouteIsolatesAccounts`.** Percorre `router.Routes()`; fica com as rotas que `signupKeyScopes` autoriza (mesma função de permissão do middleware). Uma tabela `rota -> caso` tem que cobrir todas: rota sem caso falha o teste com o nome dela. Cada caso semeia dados em A, chama com a chave de B (leitura, listagem, alteração, exclusão) e exige 404, 403 ou resposta sem nenhum id/valor de A; depois confere que os dados de A não mudaram. Inclui `/billing/*` e `/api-keys*`, e os cinco itens de Review Focus.
- [ ] **Step 2:** rodar; corrigir o que aparecer, com o teste vermelho primeiro.
- [ ] **Step 3: Trava.** Teste `TestSignupRequiresSecureMode`: `signup_enabled` com `server.secure=false` -> o servidor não inicia, erro cita as duas opções. Implementar em `cmd/server.go`.
- [ ] **Step 4:** README: o que uma conta enxerga, o que fica de fora (ledger, workflows, webhooks de provedor, reconciliador antigo).
- [ ] **Step 5:** `go test -buildvcs=false ./reconciliation/ ./billing/ ./api/ -run 'Isolat|Account|Signup|Billing|Reconciliation|OpenAPI'` e `go vet ./...`; esperado PASS. Commit `test(api): prove accounts cannot reach each other`.

## Fora deste plano

Cota do plano não é cobrada no pull agendado (comportamento atual). Tratar antes de cobrar pela Cloud.
