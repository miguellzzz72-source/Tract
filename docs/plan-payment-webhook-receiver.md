# Plano — Receiver HTTP de webhooks de pagamento

> Objetivo: ligar `Provider.ParseWebhook` a uma rota HTTP autenticada, idempotente
> e provider-agnostic, com dedup durável no Postgres. Hoje o parser existe, mas não
> há rota nem registro de deliveries: um evento de liquidação não tem onde chegar.
> Não há projeção de estado nesta fase — o log durável de eventos é a entrega.

## Estado atual (referências)

| Peça | Onde | Situação |
|---|---|---|
| Parser por provider | `internal/providers/abacatepay/webhook.go` | Verifica secret (header/query) + assinatura HMAC; erros são strings soltas |
| Contrato | `internal/providers/provider.go` | `ParseWebhook(WebhookRequest) (Event, error)` |
| Precedente de receiver | `api/reconciliation_webhook.go` | Rota pública, 202, dedup via `RecordWebhookEvent`, métricas |
| Precedente de store | `reconciliation/store*.go` + `sql/1795100000.sql` | Tabela + INSERT idempotente |
| Registry | `internal/providers/registry.go` | `Resolve(name)` para escolher o provider |
| Wiring | `cmd/server.go:247-253` | Registry já construído no startup |

## Design

### 1. Erros tipados no contrato (`internal/providers`)

Adapters hoje devolvem strings; o receiver precisa distinguir "nosso problema"
(5xx/retry) de "problema do outro lado" (4xx, sem retry). Sentinels:

```go
var (
    ErrWebhookNotConfigured = errors.New("webhook receiver is not configured")
    ErrWebhookUnauthorized  = errors.New("webhook authentication failed")
    ErrInvalidWebhook       = errors.New("invalid webhook delivery")
)
```

O adapter AbacatePay passa a envolver os erros existentes:
- secret não configurado → `ErrWebhookNotConfigured`;
- secret ausente/errado ou assinatura inválida → `ErrWebhookUnauthorized`;
- envelope/JSON/versão/campos inválidos → `ErrInvalidWebhook`.

(Eventos não reconhecidos continuam **sucesso** com `Recognized: false`, como hoje.)

### 2. Store de eventos (`internal/paymentevents/`)

```go
type Record struct {
    Provider    string
    EventID     string
    Type        string
    State       providers.PaymentState
    Recognized  bool
    ResourceIDs []providers.ExternalID
    Raw         json.RawMessage
    ReceivedAt  time.Time
}

type Store interface {
    // Record reports whether this delivery is new. A duplicate is a success.
    Record(ctx context.Context, rec Record) (duplicate bool, err error)
    Prune(ctx context.Context, before time.Time) (int64, error)
}
```

- `PostgresStore`: `INSERT ... ON CONFLICT (provider, event_id) DO NOTHING`;
  `RowsAffected == 0` ⇒ duplicado. `resource_ids` em JSONB; `raw` vazio → `NULL`
  (JSONB não aceita `json.RawMessage` vazio).
- `MemoryStore` para testes.
- **`EventID` vazio é recusado pelo store** (`ErrInvalidWebhook`) — defesa em
  profundidade, mesmo padrão do `RecordWebhookEvent` da reconciliação.
- **`ReceivedAt`**: o receiver define `time.Now().UTC()`; o store recusa zero
  (senão o prune apagaria a linha imediatamente).
- `DefaultRetention = 30 dias`; `Prune` pronta, **wiring de cron fica para depois**
  (a tabela nasce com índice em `received_at`; dá para pendurar no job de prune da
  reconciliação).
- **Dedup cobre retries do provider** (mesmo delivery ID). Um reenvio manual gera
  ID novo — o consumidor de projeção futuro deve ser idempotente por
  `(resource, state)`, não por `event_id`.

### 3. Migration `sql/1795600000.sql`

```sql
-- Licensed under the Business Source License 1.1. See LICENSE.md. (header como nas migrations recentes)
CREATE TABLE IF NOT EXISTS tract.payment_webhook_events (
    provider     TEXT        NOT NULL,
    event_id     TEXT        NOT NULL,
    event_type   TEXT        NOT NULL,
    state        TEXT        NOT NULL,
    recognized   BOOLEAN     NOT NULL DEFAULT false,
    resource_ids JSONB       NOT NULL DEFAULT '[]'::jsonb,
    raw          JSONB,
    received_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    processed_at TIMESTAMPTZ,
    PRIMARY KEY (provider, event_id)
);
CREATE INDEX IF NOT EXISTS payment_webhook_events_received_idx
    ON tract.payment_webhook_events (received_at);
-- Fila de consumo futura: "o que ainda não foi projetado".
CREATE INDEX IF NOT EXISTS payment_webhook_events_pending_idx
    ON tract.payment_webhook_events (processed_at, received_at);
```

`recognized` evita inferir reconhecimento via `state = ''`; `processed_at` marca a
fronteira do consumidor de projeção futuro. Mesmo padrão de licença/`+migrate Up|Down`
das migrations existentes.

### 4. API (`api/payment_webhook.go`)

- `Api` ganha `paymentProviders *providers.Registry` e `paymentEvents paymentevents.Store`.
- Builder `WithPayments(registry, store) *Api` (mesmo padrão de `WithWorkflow`).
- Rota registrada em `Router()`: **`POST /payments/webhooks/:provider`**.
- **Auth middleware (bloqueante):** adicionar `strings.HasPrefix(path, "/payments/webhooks/")`
  ao bypass existente em `api/middleware/auth.go` (junto do prefixo de
  reconciliação), com teste provando que só esse prefixo passa.
- **Métrica (bloqueante):** registrar `PaymentWebhookTotal` no `Init()` de
  `internal/metrics` (contadores de pacote são nil antes do init → panic).
  Nome `tract.payments.webhook.total`, atributos `provider` e `result`.
- Handler:
  1. store nil **ou** registry nil/`ErrProviderNotConfigured` → 503 (deployment
     sem DB/config, igual ao receiver de reconciliação);
  2. `registry.Resolve(:provider)`; `ErrUnknownProvider` → **404** (terminal);
  3. body com limite 1 MiB (`io.LimitReader(body, limit+1)`); acima → **413**;
  4. `provider.ParseWebhook` com body cru, headers e query;
  5. mapeamento de erro: `ErrWebhookNotConfigured` → **503** (retry quando
     configurar), `ErrWebhookUnauthorized` → **401**, `ErrInvalidWebhook` → **400**,
     **erro não tipado → 500 (retry)** — segue o precedente da reconciliação; 4xx
     faria o provider parar de retentar um evento real para sempre;
  6. `Event.ID` vazio → **400**;
  7. `Store.Record` (com `ReceivedAt` UTC); erro → **500** (retry);
  8. **202** com `{"status":"accepted"|"duplicate","event_id":…}` — duplicado também
     é 202, senão o provider retenta para sempre.
- Novos códigos em `internal/apierror`: `ErrPaymentWebhookUnauthorized` (401),
  `ErrPaymentWebhookUnavailable` (503), `ErrPaymentWebhookInvalid` (400), com
  entrada em `StatusForCode`.
- Log: provider, event id, type, `recognized`, duplicado — **nunca** body/secret.

### 5. Wiring (`cmd/server.go`)

No bloco que já constrói `paymentProviders` (linha ~247), criar
`paymentevents.NewPostgresStore(ds.Conn)` e chamar
`apiInstance.WithPayments(paymentProviders, eventStore)` junto do `WithWorkflow`.

## Segurança

- Rota é pública por necessidade (o provider chama de fora); a autenticação é o
  `ParseWebhook` de cada adapter — **fail-closed**: sem secret configurado, nada é
  aceito.
- Comparações de secret/assinatura já são constant-time no adapter.
- Limite de body evita alocação por POST anônimo; erros não ecoam assinatura/secret.
- Sem SSRF: não há fetch a partir do webhook.

## Fora de escopo (fases seguintes)

- Projeção do evento (ajustar ledger, acordar workflow, conciliar automaticamente).
  O registro durável é o handoff; um consumidor lê a tabela depois.
- Secret de webhook por provider no `PaymentsConfig` (entra com o adapter Stripe;
  hoje AbacatePay usa `Reconciliation.WebhookSecret`, documentado).
- Cron de prune e endpoint de consulta de eventos.
- OpenAPI da nova rota.

## Fases

### Fase 1 — Contrato + store ✅ (implementada em 10/12/2026)
- [x] Sentinels em `internal/providers/webhook_errors.go` + wrapping no adapter
      AbacatePay (teste table-driven com `errors.Is` para cada caminho).
- [x] `internal/paymentevents` (Store, PostgresStore, MemoryStore) + migration
      `1795600000` com header de licença. Store recusa `EventID` vazio e
      `ReceivedAt` zero; `Raw` vazio → `NULL`.
- [x] Testes de store (novo × duplicado × concorrente; prune; ID vazio; raw NULL).

### Fase 2 — Receiver + wiring ✅ (implementada em 10/12/2026)
- [x] `api/payment_webhook.go` + rota + `PaymentWebhookTotal` registrada no
      `Init`; códigos `PAY_WEBHOOK_*` novos; erros mapeados (não-tipado → 500).
- [x] Bypass do auth middleware para `/payments/webhooks/` + teste estendido.
- [x] `WithPayments` + wiring em `cmd/server.go` (mesmo pool do Postgres).
- [x] Rota documentada em `openapi/tract.yaml` (o teste de contrato exige).
- [x] Testes HTTP: novo, duplicado (inclui normalização de nome), desconhecido
      → 404, não configurado → 503, mapeamento 401/400/500, ID vazio → 400,
      evento não-reconhecido → 202, 413 (limite+1), exatamente no limite → 202,
      store falhando → 500.

### Fase 3 — Docs + review
- [x] Seção "Receiving deliveries" no `docs/connectivity-abacatepay.md` e
      atualização do parágrafo de "Webhook parsing".
- [ ] Review final (Opus) e correções.

## Verificação

```bash
go build ./...
go test ./internal/providers/... ./internal/paymentevents/ ./api/ ./cmd/ -count=1
go test -race ./internal/providers/ ./internal/paymentevents/ ./api/ -count=1
```
