# Plano — Projeção dos eventos de pagamento

> Objetivo: fechar o ciclo do receiver. Hoje `POST /payments/webhooks/:provider`
> grava o evento em `tract.payment_webhook_events` (`processed_at` NULL) e nada o
> consome. Este worker lê os eventos, atualiza um **estado por recurso** e marca
> o evento como processado. **Não move dinheiro**: ledger e workflows não mudam.

## Escopo

- **Dentro:** projeção `payment_webhook_events` → `payment_states`
  (provider, resource_id → estado), worker agendado (asynq), métricas, testes.
- **Fora:** aplicar no ledger (account mapping), acordar workflows, endpoint de
  leitura/UI.

## Modelo

Nova tabela `tract.payment_states` (migration `1795800000`):

```sql
CREATE TABLE tract.payment_states (
    provider    TEXT        NOT NULL,
    resource_id TEXT        NOT NULL,
    state       TEXT        NOT NULL,
    event_type  TEXT        NOT NULL,
    event_id    TEXT        NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, resource_id)
);
CREATE INDEX payment_states_updated_idx ON tract.payment_states (updated_at);
```

- Um evento pode carregar vários `resource_ids` (ex.: checkout session traz
  `cs_…` e `pi_…`); cada um recebe o mesmo estado.
- **Upsert** (`ON CONFLICT DO UPDATE`) = idempotente por natureza; reprocessar um
  evento reescreve o mesmo estado.
- Evento `Recognized:false` ou `state=''` não projeta nada — apenas é marcado
  como processado (o registro fica na tabela de eventos).

## Store (`internal/paymentevents`)

```go
type Store interface {
    Record(...)                     // existente
    Prune(...)                      // existente
    Pending(ctx, limit int) ([]Record, error)   // processed_at IS NULL, oldest first
    MarkProcessed(ctx, provider, eventID string) error
    ApplyState(ctx, state StateRecord) error    // upsert em payment_states
}

type StateRecord struct {
    Provider   string
    ResourceID providers.ExternalID
    State      providers.PaymentState
    EventType  string
    EventID    string
    UpdatedAt  time.Time
}
```

- `Pending` ordena por `(received_at, provider, event_id)` — determinístico.
- `MarkProcessed` só atualiza `processed_at` uma vez
  (`WHERE processed_at IS NULL`) — idempotente.
- MemoryStore ganha os três métodos para testes.

## Worker (`paymentevents.Project`)

Função pura, testável, usada pelo handler asynq:

```go
func Project(ctx context.Context, store Store, batch int, now time.Time) (ProjectionReport, error)
```

1. `Pending(batch)`; para cada evento:
   - `Recognized && State != ""` → `ApplyState` para cada `ResourceID`;
   - `MarkProcessed` sempre (mesmo sem estado — o evento não volta);
2. Falha em um evento → registra no report e **não** marca processado (retry no
   próximo tick); continua com os demais.
3. Report: pending, projected, skipped, failed — vira métrica no handler.

**Ordem:** aplica a ordem de chegada (mais antigo primeiro). Stripe pode entregar
fora de ordem; o estado é last-write-wins por chegada. Documentado como limitação
até existir timestamp do provider no evento.

## Agendamento (asynq, molde do recon prune)

- Config `Queue.PaymentsProjectionQueue` (`new:payments-projection`) e
  `PaymentsProjectionSchedule` (`* * * * *`, 5 campos).
- `cmd/workers.go`: entrada no scheduler existente (junto do prune) e
  `mux.HandleFunc(queue, b.projectPaymentEvents)`.
- Handler: abre `paymentevents.NewPostgresStore(ds.Conn)`, chama `Project` com
  batch 100, adiciona métricas. Sem DB → log e `asynq.SkipRetry`? Não: erro para
  retry quando o DB volta.
- Métrica `tract.payments.projection.total{result=processed|skipped|failed}`,
  registrada no `Init`.

## Testes

- Store (memory + sqlmock): `Pending` ordem/limite, `MarkProcessed` idempotente
  (segunda chamada não altera), `ApplyState` upsert.
- `Project`: projeta evento reconhecido em todos os resource IDs; ignora estado
  vazio; falha em um não impede os outros e não marca processado; batch respeita
  limite; report soma certo.
- Config: defaults da queue/schedule aplicados (`setQueueDefaults`).
- Handler: coberto pela função pura + wiring compilado (vet); sem teste de
  asynq end-to-end neste ambiente sem DB.

## Fases ✅ (10/12/2026)

1. ✅ Store + migration + testes (memory + projeção).
2. ✅ `Project` + métrica + testes.
3. ✅ Config/queue/scheduler/handler em `cmd/workers.go`.
4. ✅ Docs + review final.

## Revisão incorporada (Opus, 10/12/2026)

- **M1 — quarentena de evento envenenado.** `payment_webhook_events` ganhou
  `attempts`/`last_error`; `Pending` exclui eventos que atingiram
  `DefaultMaxAttempts` (10). Falha por evento → `RecordFailure` + continua;
  falha de `Pending` → run retorna erro para o asynq retentar.
- **M2 — scheduler independente.** `startReconPullScheduler` só cria o scheduler
  se **qualquer** dos três cron estiver setado; pull vazio não desliga a
  projeção. Handler registrado no `initializeWebhookTaskHandlers` (mux certo).
- **M3 — estado sem recurso.** `StateRecord.Validate` recusa provider/resource/
  state vazios; evento reconhecido com `State != ""` e zero resource IDs é
  **falha** (não marca processado), evitando perda silenciosa.
- **M4 — migration.** Header Apache, `IF NOT EXISTS` em tabela/índice, bloco
  `+migrate Down` (drop index/tabela/colunas).
- Opcional aceito nesta fase: ordem de chegada (last-write-wins); o receiver não
  persiste `event.created`, então a projeção não reordena por tempo do provider.
  É read-model e não move dinheiro — guard de monotonicidade fica como próximo
  refinamento.

## Verificação

```bash
go test ./internal/paymentevents/ ./internal/metrics/ -count=1
go vet -p 1 ./cmd/
go test ./config/ -count=1
```
