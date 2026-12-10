# Plano — Pagamentos first-class no DSL

> Objetivo: permitir `payment.initiate|authorize|capture|refund|payout|transfer`
> em YAML financeiro, com validação offline do config, mantendo a regra que
> hoje só libera `ledger.transfer` (idempotência = step key) e `ledger.refund`
> como compensação.

## Por que é seguro agora

O `dsl/compile.go` recusa qualquer activity que não seja `ledger.transfer`
porque "não há estratégia de idempotência verificada". As atividades de
pagamento **usam o mesmo step key** (`workflow.StepKey(run, node)`, via
`in.IdempotencyKey`), e os adapters o enviam ao provider como `Idempotency-Key`
(Stripe) / `externalId` (AbacatePay). O campo `idempotency:` do YAML continua
aceitando apenas `step`; nenhuma key é autoral. Logo, habilitar as 6 atividades
não muda a garantia — apenas passa a verificá-la no compile.

**Compensação continua restrita a `ledger.refund`.** `compensate: payment.refund`
fica para uma fase seguinte: o caminho compensa pelo `run.Context` (payment_id),
mas isso precisa de teste executor-level próprio antes de ser liberado.

## Config do YAML (humano) → config do runtime

O autor escreve decimais como no transfer; o compilador converte para
`amount_minor` (string base-10) e valida offline. Campos comuns e específicos:

| Activity | Campos |
|---|---|
| `payment.initiate` | `amount`, `currency`, `precision`, `method`, `description?`, `expires_in?`, `provider?` |
| `payment.authorize` | idem (exige `method`) |
| `payment.capture` | `amount`, `currency`, `precision`, `authorization_id`, `description?`, `provider?` |
| `payment.refund` | `amount`, `currency`, `precision`, `payment_id`, `description?`, `provider?` |
| `payment.payout` | `amount`, `currency`, `precision`, `destination{network,type,value}`, `description?`, `provider?` |
| `payment.transfer` | idem payout |

- **`amount`**: decimal positivo (reusa `compileAmount`/`exactRuntimeDecimal`);
  vira `amount_minor` = string do inteiro. `precision` obrigatório (dinheiro
  nunca é inferido).
- **`currency`**: 3 letras maiúsculas (novo diagnostic `INVALID_CURRENCY`).
- **`method`**: string (`PIX`) **ou** objeto `{type, instrument_reference}`
  (Stripe `authorize` exige `pm_…`). Ausente em initiate/authorize → erro.
- **`expires_in`**: duração humana (`10m`) → `expires_in_seconds` inteiro.
- **`destination`**: objeto `{network,type,value}` com campos não-vazios.
- **`provider`**: string opcional; a resolução/validação de nome fica com o
  registry em runtime.

## Implementação

- Novo `dsl/payment.go`: `compilePayment(activity, configValue) (json.RawMessage)`
  com allowlist de campos por activity, `amount`→`amount_minor`, method/destination
  structs, diagnóstico por campo (reusa `REQUIRED_FIELD`, `INVALID_AMOUNT`,
  `WRONG_TYPE`, `UNKNOWN_FIELD`; novos `INVALID_CURRENCY` e `INVALID_EXPIRY`).
- `dsl/compile.go`: switch do nó action ganha os 6 casos; comentário de
  idempotência atualizado (step key + dedup no provider). `compensate` inalterado.
- Sem mudanças no executor ou nas atividades.

## Testes

- Tabela por activity: YAML mínimo → `Config` JSON com `amount_minor`,
  `currency`, `precision`, `method`/`destination` corretos (inclui method como
  string e como objeto).
- Erros: amount ausente/inválido, precision ausente, currency minúscula/curta,
  method ausente em initiate/authorize, destination incompleto, `expires_in`
  inválido, campo desconhecido por activity.
- Activity desconhecida continua `MISSING_IDEMPOTENCY`; `compensate` diferente de
  `ledger.refund` continua recusado.
- Compile completo de um workflow com trigger + `payment.initiate` e
  `ValidateIssues` verde.

## Verificação

```bash
go test ./dsl/ -count=1
go test ./dsl/ ./workflowactivities/ ./cmd/ -run 'Payment|DSL|Compile' -count=1 -p 1
```

## Revisão incorporada (Opus, 10/12/2026) ✅ implementada

- **M1 — idempotência por atividade.** Só initiate/authorize/payout/transfer
  encaminham o step key ao provider; **capture/refund não recebem key** e
  deduplicam por operação (`capture:<id>:<amount>` / `refund:<id>:<amount>` no
  Stripe; lookup no AbacatePay). Decisão: **habilitar as 6**, com o comentário do
  compilador corrigido para dizer a verdade por operação.
- **M2** precision validado como **potência de dez** (e faixa `1<<53`) offline.
- **M3** `precision` exigido **antes** de `compileAmount`; `amount_minor` só sai
  como string quando há inteiro de minor units.
- **M4** `expires_in` exige **segundos inteiros** (`1500ms` → erro).
- **M5** obrigatórios offline por activity: `method` (initiate/authorize),
  `authorization_id` (capture), `payment_id` (refund), `destination`
  (payout/transfer), currency `^[A-Z]{3}$`, `provider` sem espaços.
- Extras: round-trip test em `workflowactivities` alimentando o `Config`
  compilado direto nos parsers das atividades; `INVALID_DURATION` reusado para
  `expires_in`; allowlist por activity garante que `method` em payout/capture é
  `UNKNOWN_FIELD`.
