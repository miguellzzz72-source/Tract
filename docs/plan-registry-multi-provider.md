# Plano de implementação — Registry multi-provider de pagamentos

> Objetivo: destravar estratégia multi-rail (Pix + cartão + boleto) permitindo
> mais de um `Provider` no mesmo processo e a escolha do provider por nó do
> workflow. Hoje o Tract injeta **um único provider** construído a partir da
> config e fechado sobre as atividades.

## Estado atual (pontos de acoplamento)

| Superfície | Onde | Situação |
|---|---|---|
| Config | `config/config.go:234` (`PaymentsConfig`) | Só `AbacatePayAPIKey` |
| Construção do provider | `cmd/workflow.go:72-90` (`paymentProviderFromConfig`) | Retorna **um** `providers.Provider` |
| Injeção | `cmd/workflow.go:173,288`, `cmd/server.go:247-253` | Passa o provider único para `workflowactivities.New` |
| Registro de atividades | `internal/workflowactivities/ledger.go:45` (`New`) | 6 atividades `payment.*` fechadas sobre o provider |
| Entrada do nó | `internal/workflowactivities/payment_input.go:30` | Lê amount/method/destination do config do nó — **não** lê `provider` |
| Teste afetado | `cmd/dsl_integration_test.go:88-90` | Constrói provider único |

## Design

### 1. Tipo `Registry` (novo: `internal/providers/registry.go`)

Fica no pacote raiz `providers` (que **não** importa adapters — sem ciclo, já
que `abacatepay` importa `providers`):

```go
var (
    ErrUnknownProvider       = errors.New("unknown payment provider")
    ErrProviderNotConfigured = errors.New("payment provider is not configured")
)

type Registry struct {
    byName      map[string]Provider
    defaultName string
}

func NewRegistry(defaultName string) *Registry
func (r *Registry) Register(name string, p Provider) error // nome vazio ou duplicado → erro
func (r *Registry) Resolve(name string) (Provider, error)  // "" → default
func (r *Registry) Default() (Provider, error)             // sem default → ErrProviderNotConfigured
func (r *Registry) Names() []string                        // ordenado, para logs/diagnóstico
```

Regras (semântica fixada na revisão de 10/12/2026):
- **Concorrência:** `sync.RWMutex`; `Register`/`Resolve`/`Names` seguros sob acesso
  concorrente (teste com `-race`). Registro só no startup, mas sem data race.
- **Normalização:** nome = `TrimSpace` + `ToLower` em `Register`, `Resolve` e
  `NewRegistry` — `"AbacatePay"`, `" abacatepay "` e `"abacatepay"` são o mesmo.
- **Validação:** `Register` rejeita nome vazio, provider `nil` e duplicado
  (duplicado **não sobrescreve** — erro).
- **Erros distintos:** `Resolve("")` sem default ou com default não registrado →
  `ErrProviderNotConfigured`; nome explícito desconhecido → `ErrUnknownProvider`
  (com a lista de registrados na mensagem).
- `Names()` devolve **cópia** ordenada (mesmo padrão de `workflowactivities.Names()`).
- `Default()` é alias documentado de `Resolve("")`.

### 2. Config (`config/config.go` → `PaymentsConfig`)

```go
type PaymentsConfig struct {
    DefaultProvider     string `json:"default_provider"      envconfig:"TRACT_PAYMENTS_DEFAULT_PROVIDER"`
    AbacatePayAPIKey    string `json:"abacatepay_api_key"    envconfig:"TRACT_PAYMENTS_ABACATEPAY_API_KEY"`
    // Reservados para o próximo adapter (fase Stripe); inertes até lá.
    StripeAPIKey        string `json:"stripe_api_key"        envconfig:"TRACT_PAYMENTS_STRIPE_API_KEY"`
    StripeWebhookSecret string `json:"stripe_webhook_secret" envconfig:"TRACT_PAYMENTS_STRIPE_WEBHOOK_SECRET"`
    StripeBaseURL       string `json:"stripe_base_url"       envconfig:"TRACT_PAYMENTS_STRIPE_BASE_URL"`
}
```

- Em `setDefaultValues()`: `DefaultProvider` vazio → `"abacatepay"`.
- Campos explícitos por provider (não `map`) porque `envconfig` não expressa
  mapas aninhados de forma confiável em variáveis de ambiente.
- **Backward compatible:** configs e env vars existentes continuam funcionando.

### 3. Builder (substituir `paymentProviderFromConfig`)

Novo `paymentProvidersFromConfig(cfg) (*providers.Registry, error)` em `cmd/`:

```go
reg := providers.NewRegistry(cfg.Payments.DefaultProvider)
abacate, err := abacatepay.New(abacatepay.Config{ /* igual a hoje */ })
if err != nil { return nil, err }
if err := reg.Register("abacatepay", abacate); err != nil { return nil, err }

if cfg.Payments.StripeAPIKey != "" {
    // fase Stripe: stripe.New(...) + reg.Register("stripe", ...)
}

if _, err := reg.Resolve(""); err != nil { return nil, err } // default precisa existir
return reg, nil
```

- `abacatepay` continua **sempre** registrado (mesmo comportamento de hoje:
  `abacatepay.New` não valida API key; chamadas falham no HTTP).
- **Preservar a fiação atual do AbacatePay na íntegra:** `Payments.AbacatePayAPIKey`
  + `Reconciliation.AbacatePayBaseURL` + `Reconciliation.WebhookSecret`, mantendo a
  regra `API key vazia → baseURL ""` (`cmd/workflow.go:76-85`). Sem isso, sandbox
  e verificação de webhook se perdem silenciosamente.
- **Defensivo para config zero-value:** `DefaultProvider` vazio → `"abacatepay"`
  também no builder (o `dsl_integration_test.go:88` usa `&config.Configuration{}`,
  que não passou por `validateAndAddDefaults`).
- Nome do default que não existe no registry → `panic`/erro no startup, com
  mensagem que distingue "default não registrado" de "nome desconhecido" e lista
  `Names()` (`cmd/server.go` já faz `panic` em erro de configuração de pagamentos).

### 4. Escolha por nó (`internal/workflowactivities/`)

- `payment_input.go`: adicionar campo `provider string` ao `paymentInput`,
  lido do **config do nó** (`"provider": "stripe"`) com fallback para
  `in.Context["provider"]` — config vence contexto, mesma regra de `amount`.
  Valor presente precisa ser string sem espaços nas pontas.
- `payments.go`: cada atividade recebe `*providers.Registry` e resolve no início:

```go
provider, err := reg.Resolve(args.provider)
if err != nil {
    return nil, workflow.Permanent(err) // nome errado não melhora com retry
}
```

  O provider resolvido é usado tanto na chamada quanto em
  `paymentActivityError(provider, ...)` (para `Classify`).
- `ledger.go`: `func New(engine *tract.Tract, registry *providers.Registry) ...`
  (pacote `internal`, sem quebra externa; atualizar os 4 call sites).
- Workflow sem `provider` no nó → default (`abacatepay`): **zero mudança de
  comportamento** para definições existentes.

## Fases e critérios de aceite

### Fase 0 — Baseline
- [ ] `go build ./...` e `go test ./...` verdes antes de tocar no código.

### Fase 1 — `Registry` + testes ✅ (implementada em 10/12/2026)
- [x] `internal/providers/registry.go` + `registry_test.go`.
- [x] Testes: default, explícito, desconhecido, duplicado, registro vazio,
      `Names()` ordenado/cópia, normalização de nome, `nil` receiver, concorrência.
- [x] `go build`, `go test` e `go test -race` do pacote `internal/providers` verdes.

### Fase 2 — Config ✅ (implementada em 10/12/2026)
- [x] `DefaultProvider` + default `"abacatepay"` + `TrimSpace`. Campos Stripe
      reservados foram **adiados para a fase do adapter** (config inerte não tem uso).
- [x] Testes em `config/payments_test.go`: default, trim, arquivo JSON e env
      (com env sobrepondo o arquivo). Nota registrada: a limitação do `envconfig`
      v1.4.0 é com mapas **aninhados de structs**; campos explícitos é a escolha certa.

### Fase 3 — Builder e injeção ✅ (implementada em 10/12/2026)
- [x] `paymentProvidersFromConfig` substitui `paymentProviderFromConfig`,
      preservando os 3 campos do AbacatePay e a regra key vazia → baseURL vazio.
- [x] Call sites atualizados: `cmd/workflow.go` (run e worker), `cmd/server.go`,
      `cmd/dsl_integration_test.go`.
- [x] Default defensivo para config zero-value e erro de startup claro (com
      `Names()`) quando `DefaultProvider` não resolve.

### Fase 4 — Seleção por nó ✅ (implementada em 10/12/2026)
- [x] `resolvePaymentProvider` em `payment_input.go`: nome via config → contexto,
      validado (não-string/espaços → `InvalidRequestError` + `Permanent`),
      normalizado trim+lowercase.
- [x] **Ordem de resolução:** provider resolvido antes de `resolvePaymentInput`;
      config ilegível cai no **default** para preservar o `Classify` do caminho de
      input malformado (`TestMalformedPaymentActivityJSONIsTerminal`).
- [x] 6 atividades resolvem o provider por invocação; desconhecido → `Permanent`
      sem HTTP e sem `Classify`, com os registrados na mensagem.
- [x] `"provider": <nome>` no output das 6 atividades.
- [x] Compensação documentada e testada: mesmo nó herda o config; nó separado repete.
- [x] Os **10** call sites de `New` em `payments_test.go` migrados via helper
      `testActivities` (os 4 em `cmd/` também).
- [x] Testes: per-node nas **6** atividades, precedência config > contexto,
      validação de input, desconhecido e **executor-level** provando **1** tentativa
      (`TestExecutorDoesNotRetryUnknownProvider`).

### Fase 5 — Docs e exemplo ✅ (implementada em 10/12/2026)
- [x] Seção "Selecting a provider" em `docs/connectivity-abacatepay.md`, com
      `default_provider`, campo `provider`, precedência, erros e compensação.
- [x] Exemplos de nó com e sem `provider`.

### Fora de escopo (próximo plano)
- Adapter `internal/providers/stripe/`, connector `reconciliation/stripe.go`,
  receiver HTTP idempotente de webhooks de pagamento (ver
  `docs/analise-metodo-de-pagamento.md` §3).

## Verificação

```bash
go build ./...
go test ./internal/providers/... ./internal/workflowactivities/... ./cmd/...
```

Critério final: nenhum workflow existente muda de comportamento (sem `provider`
→ AbacatePay) e um nó pode escolher `provider` explicitamente.

## Riscos e decisões

- **Erro de provider desconhecido é terminal** — um typo no nome não deve
  retentar três vezes; falha na primeira tentativa com mensagem clara.
- **Default obrigatório no startup** — evita descoberta tardia em produção.
- **`envconfig` + mapas** — por isso campos explícitos por provider; quando
  houver 3+ adapters, reavaliar um `providers.json` carregado no startup.
- **Definições são imutáveis por versão** — adicionar `provider` ao config do
  nó é retrocompatível; nenhuma migração de dados necessária.
- **Sem `tenant_id` no core** — o registry é do deployment, não do cliente;
  multi-tenant continua fora do core (ver análise §5).
