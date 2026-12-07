# Tract — Arquitetura das quatro camadas

Documento de decisão. Escrito antes do código, de propósito.

---

## A tese central: não são quatro produtos, é um sistema com quatro faces

Você listou quatro coisas. Elas não são independentes — são camadas do mesmo organismo, e a ordem em que você as listou **não** é a ordem de construção.

```
                    ┌─────────────────────────────┐
                    │  4. AI-native (operador)    │  lê e escreve as camadas de baixo
                    └──────────────┬──────────────┘
                    ┌──────────────▼──────────────┐
                    │  3. DSL (compilador)        │  produz definições de workflow
                    └──────────────┬──────────────┘
                    ┌──────────────▼──────────────┐
                    │  1. Workflow Engine (kernel)│  executa, persiste, compensa
                    └──────────────┬──────────────┘
                    ┌──────────────▼──────────────┐
                    │  2. Connectivity (atividades)│  os passos que o kernel chama
                    └─────────────────────────────┘
```

- A **DSL** não é um runtime. É um *front-end de compilador* que emite uma definição de workflow. Se ela virar runtime próprio, você terá duas máquinas de estado para manter — e elas vão divergir.
- A **Connectivity** não é uma camada de orquestração. São as *atividades* que o kernel chama. Ela não sabe o que é um workflow.
- O **AI-native** não é um produto separado. É um operador que lê o journal e escreve definições.

Construir na ordem 1 → 3 → 2 → 4. O kernel primeiro porque tudo depende dele.

---

## Decisão 1: journaling, não replay determinístico

A pergunta óbvia é "por que não usar Temporal?". Duas razões.

**Temporal é pesado.** Exige servidor próprio (Cassandra/Postgres/MySQL), workers separados, e um modelo mental de replay determinístico que é a maior fonte de bugs em quem o adota. Para um ledger que já vive inteiro no Postgres, adicionar mais um banco e mais um serviço é regressão de operação.

**Replay determinístico resolve um problema que você não tem.** Temporal reexecuta o código do workflow para reconstruir estado, e por isso exige determinismo, versionamento disciplinado e isolamento de efeitos colaterais. Mas num ledger financeiro **todo passo já é uma chamada externa idempotente com uma `reference`**. Você não precisa reconstruir estado reexecutando: você precisa *lembrar do resultado*.

Então o modelo é **journal-based durable execution**: cada passo é registrado numa tabela com seu resultado. Crash? O executor relê o journal e continua do primeiro passo não-terminal. Sem replay, sem determinismo, sem cerimônia.

O DBOS valida exatamente esse padrão — workflows duráveis usando o Postgres que você já tem, sem servidor de orquestração. É a referência de design, não a dependência: vamos implementar, não acoplar, porque a definição do workflow precisa ser **dado** (para o editor visual), e o DBOS é *code-first* (funções Go anotadas). Dado e código não se misturam bem aqui.

### A sinergia que faz isso funcionar

O motivo de esse design ser seguro é que **o próprio ledger já resolve exactly-once**:

```
idempotency_key = run_id : node_id        (sem número da tentativa)
       ↓
reference da transação no Tract
       ↓
UNIQUE constraint no Postgres
```

O número da tentativa **não** entra na chave — se entrasse, cada retry geraria uma `reference` nova e postaria de novo. As N tentativas ficam registradas no journal; o ledger permite exatamente um lançamento. São duas constraints com propósitos diferentes, de propósito.

Se o worker morrer depois de postar a transação e antes de gravar o journal, a retomada tenta de novo com a mesma chave, o Tract devolve `409 TXN_DUPLICATE_REFERENCE`, e o executor trata isso como sucesso (busca a transação existente por `reference`). **Não existe janela para dupla postagem.** O motor de workflow herda a garantia que o ledger já tinha.

---

## Decisão 2: o schema

Três tabelas. Simples de propósito.

```sql
workflow_definitions   -- imutável, versionada
  id, name, version, status(draft|active|archived), graph JSONB, created_at
  UNIQUE(name, version)

workflow_runs
  id, definition_id, definition_version, status, input JSONB, context JSONB,
  current_node, error, locked_until, created_at, finished_at

workflow_steps         -- o journal. É aqui que a durabilidade mora.
  id, run_id, node_id, attempt, status(running|succeeded|failed|compensated),
  output JSONB, error, idempotency_key, started_at, finished_at
  INDEX(idempotency_key)              -- não única: uma chave, várias tentativas
  UNIQUE(run_id, node_id, attempt)    -- uma linha por tentativa
```

`workflow_steps` é *append-only* na prática: nunca se reescreve o passado, só se acrescenta tentativa. Isso dá replay de histórico e trilha de auditoria de graça.

---

## Decisão 3: recuperação por lease, não por fila

O worker pega um run com `UPDATE ... SET locked_until = now() + 30s WHERE locked_until < now()`. Se ele morrer, o lease expira e outro worker assume. Mesma ideia do Asynq, mas **no Postgres** — então a durabilidade não depende do Redis, que é volátil por definição. O Redis continua sendo o caminho rápido; o Postgres é a verdade.

---

## Decisão 4: compensação é declarada, não inferida

Cada nó pode declarar um `compensate` (a operação inversa). Quando um passo falha em definitivo, o executor percorre os passos concluídos **na ordem inversa** e executa as compensações. Compensações também são journaled e idempotentes.

A regra que evita bagunça: **se um nó não declara compensação, ele é declarado irreversível** — e o validador exige que nós irreversíveis só apareçam depois de todos os reversíveis, ou marca o workflow como `non_compensable`. Sem essa disciplina, compensação vira ficção.

---

## Decisão 5: onde mora o valor real da Connectivity

O trabalho fácil é escrever `http.Post` para a API do Stripe. O valor está em duas coisas chatas:

1. **Taxonomia normalizada de erro.** `retryable` vs `terminal` vs `unknown`. Se você não classifica, o workflow retenta um cartão recusado para sempre ou desiste de um timeout que deveria ter retentado.
2. **Mapeamento de estado.** "authorized", "requires_capture", "pending", "settled" significam coisas diferentes em cada provedor. Sem um vocabulário único, o workflow não consegue decidir nada.

Um adaptador de provedor que só traduz HTTP é inútil para orquestração. O contrato é:

```go
type Provider interface {
    Authorize(ctx, req) (AuthResult, error)   // segura o valor
    Capture(ctx, authID, amount) (CaptureResult, error)
    Refund(ctx, captureID, amount) (RefundResult, error)
    Payout(ctx, req) (PayoutResult, error)
    ParseWebhook(body, headers) (Event, error)
    Classify(err) ErrorClass                  // a parte que importa
}
```

---

## Decisão 6: a DSL é um compilador, e o validador é o produto

Você descreveu a DSL como YAML. Concordo, com uma condição: **o valor não é a sintaxe, é a análise estática.** Qualquer um escreve um parser. O que impede a bagunça é o validador recusar:

- distribuição que não soma 100% (ou que perde centavo no arredondamento)
- conta referenciada que não existe no ledger
- moeda e precisão inconsistentes entre pernas
- `require_funds: true` com conta de origem que permite overdraft
- idempotência ausente numa operação que move dinheiro
- caminho que pode gerar saldo negativo sem declaração explícita
- nó irreversível antes de nó reversível

Erros de compilação, não de runtime. É a diferença entre um sistema que falha no deploy e um que falha com dinheiro real.

---

## Sequência de construção

| Fase | Entrega | Critério de pronto |
|---|---|---|
| **1a** | Schema + tipos + validador de grafo | `go build` limpo, testes de validação |
| **1b** | Executor durável (journal, lease, retry, compensação) | run sobrevive a kill -9 e retoma |
| **1c** | API HTTP (definir, iniciar, inspecionar, replay) | fluxo do seu exemplo roda ponta a ponta |
| **1d** | Editor visual (React + React Flow) | grafo editável, salva a mesma definição JSON |
| **3** | DSL + compilador + validador | DSL do seu exemplo compila para definição válida |
| **2** | Adaptadores (Pix, Stripe, Adyen, Pagar.me) | erro normalizado, teste com mock |
| **4** | AI-native | por último, com modelo mais forte |

A ordem 1 → 3 → 2 é deliberada: a DSL dá forma à Connectivity (descobrimos quais atividades existem escrevendo a DSL), e não o contrário.

---

## O que NÃO vamos fazer

- **Não vamos escrever um motor de replay determinístico.** É um projeto de anos e não resolve nosso problema.
- **Não vamos acoplar o Temporal.** Infra nova para um ledger Postgres-native é regressão.
- **Não vamos deixar a DSL virar runtime.** Ela compila; o kernel executa.
- **Não vamos construir as quatro camadas em paralelo.** Elas se acoplariam mal.
- **Não vamos fingir que o editor visual é fácil.** É um app React com estado de grafo, undo/redo, versionamento e validação ao vivo. É a fase 1d, e merece sessão própria.
