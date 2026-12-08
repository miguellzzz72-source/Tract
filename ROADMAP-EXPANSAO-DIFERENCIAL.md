# Tract — Roadmap de expansão e diferencial competitivo

Documento vivo. Consolida as quatro ideias de produto, a ordem de construção, a posição da Tract frente às alternativas do mercado e o que isso tem a ver com receita.

Data de referência: 07/12/2026. Dados de concorrência do relatório de due diligence (06/12/2026).

---

## 1. Tese em uma frase

**A Tract deixa de ser "mais um ledger" e passa a ser o sistema onde dinheiro é registrado, movimentado, programado e operado — sem trocar de ferramenta em cada etapa.**

Hoje a api de um fintech típica é uma colagem: ledger + fila + orquestrador + adaptadores de PSP + regras escritas à mão + planilha de reconciliação. Cada emenda é um ponto de inconsistência. A aposta é que um núcleo contábil correto permite construir as camadas em cima — e que ninguém consegue copiar as camadas de cima sem antes ter o núcleo.

---

## 2. Onde a Tract está hoje (linha de base)

| Item | Estado |
|---|---|
| Motor de partidas dobradas | Pronto — `big.Int`, precisão explícita, ~41k LOC de produção |
| Correção e durabilidade | Fuzz de invariantes, immutability trigger, hash chain opcional, locking ordenado, optimistic version |
| Domínio já coberto | Ledgers, balances, identities, transactions, inflight, refunds, reconciliation, lineage, monitors, webhooks, search |
| API e operação | API REST completa (contrato em `openapi/tract.yaml`), CLI Cobra, migrações em `sql/`, Asynq/Redis, OTel/Prometheus, manifests K8s |
| Modelo de negócio | Apache-2.0 no core; Cloud e Support como camadas comerciais (ainda a construir neste repositório) |
| **Financial Workflow Engine** | Fases 1a–1d **implementadas** — tipos, validador de grafo, executor durável, journal, retry, compensação, `PostgresStore`, CLI, 16 rotas HTTP e editor visual em `/studio`. Endurecido em 07/12 (ver §4.1). |
| **Reconciliação automática** | Fases 5a–5e **implementadas** — ingestão universal, casamento com explicação, exceções, resolução com lançamento preparado e fechamento assinado. 34 rotas, 4 tabelas, aditiva: não toca no pipeline de reconciliação que já existia (ver §4.2–4.6). |
| **Connectivity / DSL / AI-native** | Não iniciados. Desenhados no documento de arquitetura. |

A base técnica é sólida. O que falta para diferenciar não é mais contabilidade — é **orquestração, programação e conectividade**.

---

## 3. As quatro camadas (o que cada uma entrega ao cliente)

### 3.1 Financial Workflow Engine — o kernel

Fluxos financeiros que sobrevivem a crash, retry e intervenção humana, com histórico auditável.

- Grafo como **dado** (JSON), não código — é isso que viabiliza editor visual e versionamento.
- Execução **journal-based**: cada passo registra seu resultado; na retomada, o executor lê o journal e continua. Sem replay determinístico, sem servidor de orquestração extra.
- Idempotência derivada do próprio ledger: `reference = run_id:node_id`. Retry colide com a `UNIQUE` do Postgres, o executor transforma o 409 em sucesso. **Não existe janela de dupla postagem.**
- Recuperação por **lease no Postgres** (`locked_until`), não no Redis — a durabilidade não depende de componente volátil.
- Compensação declarada por nó e executada em ordem inversa; o validador rejeita grafos com operação irreversível antes de uma reversível.
- Erro de negócio (`PermanentError`) não é retentado. Cartão recusado é decisão, não timeout.

**Por que o cliente paga por isso:** hoje ele escreve esse controle à mão — e escreve errado. O valor é a garantia, não a comodidade.

### 3.2 Programmable Financial Logic — a DSL

Linguagem declarativa para descrever movimentações e regras. O produto real é o **compilador/validador**, não a sintaxe.

O validador recusa, antes de executar:

- distribuição que não soma 100% ou que perde centavo no arredondamento;
- conta referenciada inexistente;
- moeda ou precisão inconsistentes entre pernas;
- `require_funds` com origem em overdraft;
- operação que move dinheiro sem idempotência;
- caminho que gera saldo negativo sem declaração explícita;
- nó irreversível antes de nó reversível.

**Decisão de arquitetura:** a DSL **compila para uma definição de workflow**. Ela não é um segundo runtime — se fosse, seriam duas máquinas de estado divergentes para manter. É o mesmo JSON que o editor visual lê e escreve.

**Por que o cliente paga por isso:** erro de compilação no deploy é barato; erro de runtime com dinheiro real é caro.

### 3.3 Universal Payment Connectivity — os adaptadores

Uma interface normalizada para Pix, adquirentes brasileiros, bancos, Open Finance, provedores internacionais e stablecoins — AbacatePay, Stripe, Adyen, Pagar.me, entre outros.

O que é implementado e o que é transformado:

```go
type Provider interface {
    Authorize(ctx, req) (AuthResult, error)
    Capture(ctx, authID, amount) (CaptureResult, error)
    Refund(ctx, captureID, amount) (RefundResult, error)
    Payout(ctx, req) (PayoutResult, error)
    ParseWebhook(body, headers) (Event, error)
    Classify(err) ErrorClass   // retryable | terminal | unknown
}
```

O trabalho fácil é um `http.Post`. O valor está em duas coisas chatas:

1. **Taxonomia normalizada de erro** — sem classificar, o workflow retenta um cartão recusado para sempre ou desiste de um timeout que devia retentar.
2. **Mapeamento de estado** — `authorized`, `requires_capture`, `pending`, `settled` significam coisas diferentes em cada provedor. Sem vocabulário único, o workflow não consegue decidir.

O split de pagamento já é primitiva nativa: `Sources`/`Destinations` aceitam `"85%"`, valor fixo ou `"left"` (`model.Distribution`). O marketplace de exemplo usa exatamente isso.

**Por que o cliente paga por isso:** trocar de PSP deixa de ser reescrita de três meses e vira configuração. No Brasil, isso vale muito.

### 3.4 AI-native Financial Infrastructure — o operador

Camada final, construída por último e com modelo mais forte. Não é chatbot nem "IA para escrever SQL".

- Lê o **journal real** das execuções, não suposições.
- Escreve definições de workflow e programas na DSL — sempre submetidos ao compilador e ao validador antes de virarem versão ativa.
- Investiga falhas: "por que este run compensou?", "qual passo ficou preso?", "qual regra causou o saldo negativo?".
- Sugere otimizações com base em histórico de retry e latência por provedor.

**Guarda-corpo obrigatório:** IA nunca posta direto no ledger. Ela propõe uma definição; o validador aceita ou recusa; um humano publica. Caso contrário, o diferencial de correção se desfaz na última camada.

---

## 4. Matriz de diferencial

Posicionamento público dos concorrentes em 06/12/2026. "Não nativo" significa ausência na oferta principal — não afirma impossibilidade.

| Dimensão | TigerBeetle | Formance Ledger | Modern Treasury / Stripe Ledger | Temporal / Inngest | **Tract com as 4 camadas** |
|---|---|---|---|---|---|
| Núcleo contábil | Excelente, low-level, altíssima performance | Forte, programável (Numscript) | Forte, proprietário | Nenhum | Forte, open-source, com reconciliação e lineage embutidos |
| Workflow financeiro durável | Não nativo | Não nativo | Parcial, fechado | Genérico — não entende ledger | **Nativo, journal-based, herda exactly-once do ledger** |
| Definição como dado + editor visual | Não | Não | Parcial, produto fechado | UI de code-first | **Grafo JSON versionado, mesma fonte do compilador e do editor** |
| DSL com validação estática | Não | Sim (Numscript) | Não | Não | **Sim — e emite definição de workflow, não runtime paralelo** |
| Conectividade de pagamento normalizada | Não | Não | Sim, porém fechada e enterprise | Não | **Sim, aberta; erro e estado normalizados, foco Pix/BR + global** |
| Operador AI sobre o journal | Não | Não | Iniciativas fechadas | Não | **Sim, mas gated pelo compilador e por aprovação humana** |
| Self-host / open-source | Sim (Apache-2.0) | Sim (MIT) | Não | Parcial | **Sim (Apache-2.0)** |
| Custo de trocar de PSP | Alto | Alto | Médio (dentro do ecossistema) | Irrelevante | **Baixo — camada de adaptadores isolada** |

### O que é difícil de copiar

1. **O journal e a `reference` são a mesma garantia.** Quem copia só o workflow, sem o ledger, não consegue oferecer exactly-once sem servidor extra.
2. **DSL, editor e executor compartilham um único JSON.** Não há divergência entre "o que o usuário desenhou" e "o que rodou".
3. **Adaptadores falam a linguagem do kernel**, não HTTP cru. Erro classificado é contrato, não detalhe de implementação.
4. **A IA lê o que aconteceu de verdade.** Ela opera sobre o journal, não sobre uma aproximação mental do estado.

### Onde ainda somos frágeis (não esconder)

- **Mindshare:** TigerBeetle ~28× mais stars; Formance ~2,4×. Documentação, SDKs e comunidade são batalha real.
- **Sem multi-tenancy no core** — SaaS exige isolamento por conta fora do core ou via Cloud.
- **Sem prova pública de SOC 2 / ISO nem auditoria independente do motor.**
- **Bus factor alto** e **nenhuma receita validada publicamente**.
- O core sozinho é commodity; **o diferencial está inteiro nas quatro camadas**. Sem elas, a Tract compete por preço e DX.

---

## 5. Sequência de construção

Ordem deliberada: **1 → 3 → 2 → 4**. O kernel primeiro; a DSL depois, porque ela revela quais atividades a connectivity precisa expor; os adaptadores depois, porque já sabemos o contrato; a IA por último, porque precisa de journal maduro e modelo mais forte.

| Fase | Entrega | Critério de pronto | Estado |
|---|---|---|---|
| **0** | Base contábil, CLI, migrações, correção | API rodando, invariantes testados | ✅ Pronto |
| **1a** | Schema + tipos + validador de grafo | `go build` limpo, testes de validação | ✅ Pronto e commitado |
| **1b** | Executor durável (journal, lease, retry, compensação) | run sobrevive a kill e retoma sem dupla postagem | ✅ Implementado; recuperação provada por teste de integração contra Postgres (`TestIntegrationKillAndResume`), compensação retomável, lease renovado por heartbeat |
| **1c** | API HTTP (definir, publicar, iniciar, inspecionar, replay) | exemplo marketplace roda ponta a ponta via HTTP | ✅ 16 rotas, ciclo de vida versionado, execução inline e assíncrona, journal por HTTP |
| **1d** | Editor visual (React + React Flow) | grafo editável salva a mesma definição JSON | ✅ `web/` servido em `/studio`, validação ao vivo contra o servidor, journal do run na mesma tela |
| **5a** | Reconciliação — ingestão universal | três caminhos de entrada normalizados, dinheiro exato, reingestão idempotente | ✅ 10 rotas, `reconciliation/` com 46 asserções de teste, verificado contra Postgres real |
| **5b** | Reconciliação — matching automático | par casado com explicação do porquê | ✅ 6 rotas, 84 asserções de teste, `e2e_recon_match.py` 25/25 repetível contra ledger real |
| **5c** | Reconciliação — exceções | exceção com explicação e fechamento assinado | ✅ 4 rotas, 5 tipos de exceção, 24 asserções de teste |
| **5d** | Reconciliação — resolução | lançamento preparado, com regra explícita e aprovador autorizado | ✅ 10 rotas, 2 tabelas, 27 testes no pacote + 13 de API, `e2e_recon_match.py` 86/86 repetível contra ledger real |
| **5e** | Reconciliação — fechamento | snapshot imutável do dia | ✅ 4 rotas, 1 tabela, 20 testes no pacote + 9 de API, `e2e_recon_match.py` 113/113 repetível contra ledger real |
| **3** | DSL + compilador + validador estático | DSL do exemplo compila para definição válida | ⬜ Planejado |
| **2** | Adaptadores (Pix, AbacatePay, Stripe, Adyen, Pagar.me) | erro normalizado, testes com mock e webhook | ⬜ Planejado |
| **4** | AI-native | diagnostica run real e propõe definição aprovada pelo validador | ⬜ Planejado, depende de modelo mais forte |

### Próximos passos imediatos

1. ~~Aplicar a migração e rodar o exemplo contra o ledger ao vivo.~~ **Feito em 07/12:** migração aplicada, split 85/15 e compensação com refund verificados (soma dos saldos = 0).
2. ~~Gravar um teste de kill-and-resume contra o `PostgresStore`.~~ **Feito em 07/12:** `TestIntegrationKillAndResume` mata o worker entre a postagem e o journal; outro worker reivindica e retoma sem postar duas vezes.
3. ~~Expor as rotas HTTP de workflows.~~ **Feito em 07/12:** 16 rotas, execução inline e assíncrona.
4. ~~Editor visual.~~ **Feito em 07/12:** `web/` servido em `/studio`.
5. Verificação ponta a ponta contra a stack viva: `e2e_workflow.py` (36 asserções) — ciclo de vida, versionamento, journal, compensação com dinheiro real, cancelamento, arquivamento.
6. ~~Fechar a última capacidade da reconciliação (5e).~~ **Feito em 07/12:** 4 rotas, `sql/1794900000.sql`, 20 testes de pacote + 9 de API; `e2e_recon_match.py` em 112 asserções contra a stack real, repetível — resíduo zera com o ajuste aprovado e a segunda assinatura é recusada.
7. Endurecer a reconciliação com outra passagem de "procura defeito, conserta, procura de novo" — a camada de casamento ainda é escopada por moeda e janela, não por ledger (§4.6 e README, "Known limitation").

### 4.1 Endurecimento da Fase 1 (07/12)

A verificação ponta a ponta encontrou defeitos que nenhum teste unitário pegava, porque estavam na camada SQL e na política de versão. Todos corrigidos com teste de regressão:

| Defeito | Sintoma | Correção |
|---|---|---|
| Upsert só atualizava `graph` | renomear um draft devolvia 200 e não gravava nada | `SET name, status, graph` |
| Filtro de status depois da janela de versão | `?status=active` escondia o v1 ativo quando existia um v2 draft | filtro dentro do `ROW_NUMBER`, selecionando qual versão representa a família |
| Run sem `?version=` usava a versão mais nova | abrir o editor (cria draft) tirava o workflow de serviço | resolve a versão **ativa** mais recente |
| `PUT` ignorava `?version=` | editava o draft mais novo em vez do pedido | passa a honrar o parâmetro |
| `UNIQUE (name, version)` | dois workflows não podiam se chamar "payment"; estourava 500 | migração 1794200000 remove a constraint; violação vira `409 WFL_CONFLICT` |
| `UpdateRun` sobrescrevia run terminal | cancelar durante a execução era desfeito: o run "ressuscitava" como `completed` | guarda no `WHERE`; compensação é a exceção explícita |
| Cancelamento não interrompia o próximo nó | o run seguia executando depois do cancel | releitura do status entre nós |
| `CancelRun` aceitava run compensando | reversão interrompida pela metade | recusa com `409` |
| `MemoryStore` devolvia ponteiros internos | a guarda de run terminal valia no Postgres e não nos testes | passa a devolver cópias (`Run.Clone`) |
| `POST /versions` era upsert | dois cliques simultâneos perdiam uma edição em silêncio | `CreateVersion` insert-only → `409` |
| `.csv` detectado pelo registro do Windows | mesmo extrato subia no Linux e falhava no Windows (`application/vnd.ms-excel`) | tipo decidido pela extensão, não pelo SO |
| Arquivo inválido respondia 500 | cliente não sabia qual coluna faltava | `400` com a mensagem do campo; download truncado responde `413` |

Cobertura: `workflow` com 6 testes de integração contra Postgres real, `PostgresStore` com sqlmock em todos os métodos, suíte `api` inteira verde, `e2e_workflow.py` 36/36 executável repetidamente.

### 4.2 Reconciliação automática — fatia 1: ingestão universal (07/12)

A Tract de hoje já tem uma reconciliação: você manda uma lista de transações externas e ela casa contra o ledger. O que ela **não** tem é o que torna a operação de um cliente grande possível: ingestão de qualquer formato, dinheiro que não arredonda, e reingestão que não duplica.

A regra da fatia foi **aditiva**. Nenhuma rota antiga mudou; `POST /reconciliation/upload`, `/reconciliation/start` e `/reconciliation/:id` continuam respondendo exatamente como antes. O módulo novo vive em `/reconciliation/sources` e `/reconciliation/ingests`.

| Capacidade | Como ficou |
|---|---|
| **Três entradas, uma normalização** | `file` (upload CSV/JSON), `http` (a Tract puxa), `push` (o provedor posta). Todas caem na mesma tabela `reconciliation_records` |
| **Dinheiro exato** | `amount_minor BIGINT` + `precision` explícita (potência de dez). Na API, `amount` e `amount_minor` são **strings**, nunca números — um cliente que faz `parseFloat` arredondaria o único campo onde arredondar muda a resposta |
| **Idempotência** | `UNIQUE (source_id, external_id)` + `ON CONFLICT DO NOTHING`. Sem id do provedor, deriva-se um de `referência\|valor\|data\|descrição` (SHA-256) |
| **Ingestão parcial** | 4000 linhas com 3 ruins é um mês normal: as 3997 entram, as 3 são reportadas, o ingest fica `completed`. Só um ingest que não guardou **nada** é `failed` |
| **Delimitador e locale detectados** | `;` (Excel pt-BR), `,` (US), `\t` (ERP) saem do cabeçalho, não de suposição. Vírgula ambígua é **recusada**, não adivinhada |
| **Ruído de apresentação** | `−0,10` (U+2212 do Excel), `(450,00)` (convenção contábil), `1 234,56` (espaço fixo pt-BR) e `R$ 1.234,56` são lidos corretamente. Sinal duplo (`(-1,00)`, `--1`) é recusado |
| **Conector com defesa de SSRF** | fonte `http` exige `allowed_hosts`; `guardURL` recusa loopback, privado, link-local e esquema não-http(s) |

Defeitos encontrados e corrigidos durante a fatia:

| Defeito | Sintoma | Correção |
|---|---|---|
| Sinal tipográfico e parênteses contábeis rejeitados | linha com `−0,10` ou `(450,00)` era descartada em silêncio — justamente a linha que não fecha | `sanitizeNumeric` normaliza U+2212, espaços de milhar e símbolo de moeda; parênteses viram sinal negativo |
| `abc` reportava "empty amount" | operador procurava célula vazia que não existia | sentinelas separados: `ErrEmptyValue`, `ErrNotANumber`, `ErrAmountSign` |
| `ErrInvalidSource` respondia `RECON_UPLOAD_FAILED` | erro de validação do payload apontava para um arquivo que não existia | passa a responder `GEN_VALIDATION` |
| Fonte inativa respondia 400 genérico | cliente não distinguia "arquivo errado" de "ative a fonte" | `409 RECON_SOURCE_INACTIVE` |
| `pull` em fonte de arquivo respondia 400 genérico | idem | `RECON_SOURCE_KIND_MISMATCH` |

Cobertura: 46 asserções em `reconciliation/` (exatidão de dinheiro, locale, ruído de apresentação, idempotência, ingestão parcial, guarda de SSRF) e 45 em `api/reconciliation_v2_api_test.go` (tabela de rotas, CRUD, três caminhos de ingestão, todos os códigos de erro, dinheiro como string). Verificado contra Postgres real: 5 linhas com ruído → `completed`, soma em unidades menores `201932`; reenvio do mesmo arquivo → `0` registros, `5` duplicados; sem chave → `401`.

### 4.3 Reconciliação automática — fatia 2: casamento com explicação (07/12)

O motor que já existia casa por **regra booleana**: pega a primeira transação interna que satisfaz as condições e para. Três consequências, todas visíveis em produção: não há nota de por que casou, a transação interna não é marcada como usada (duas linhas externas podem apontar para o mesmo lançamento e as duas dizerem "casado"), e a ordem de chegada decide o resultado.

A fatia 2 troca isso por um **score aditivo com evidência nomeada**, consumo único e atribuição global.

| Capacidade | Como ficou |
|---|---|
| **Score explicável** | 60 valor + 20 referência + 15 data + 5 descrição. O score é sempre a soma dos sinais; cada sinal cita a evidência ("amount differs by 2.00, within the 2.90 tolerance") |
| **Consumo único** | Uma transação do ledger sustenta no máximo um registro. `Consumed` é explícito e testado |
| **Atribuição global** | Todos os pares são pontuados antes de qualquer consumo; o melhor par do conjunto leva as duas pontas. Sem isso, o resultado depende da ordem de chegada e a reapuração de um mês fechado muda |
| **Três estados honestos** | `matched` (≥85, sem rival a 1 ponto), `review` (≥60), `ambiguous` (rival livre a 1 ponto — o matcher admite que não sabe) |
| **Agrupamento** | Um registro sem par simples é testado contra **somas** de 2 a 4 lançamentos, com penalidade por membro extra e orçamento de nós. Prefere o menor grupo |
| **Revisão assinada** | `confirmed`/`rejected` exige nome do revisor; a segunda decisão é recusada com `409` no `WHERE`, não em leitura-e-escrita |
| **Run persistido** | O run guarda a configuração usada e todos os pares com sinais. Recalcular responderia outra pergunta: o que o matcher decidiria hoje, contra um ledger que andou |

Defeitos encontrados e corrigidos nesta fatia:

| Defeito | Sintoma | Correção |
|---|---|---|
| `precise_amount` comparado com unidade menor do extrato | o ledger guarda `amount × precision`; comparar direto é erro de fator 100 — 100,00 nunca casava com o próprio lançamento e casava com um de 1,00 | `NormalizeMinor` explícito, recusa arredondar; testado |
| `TEXT[]` lido como `[]string` | `GET /runs/:id/pairs` respondia 500 em toda leitura | `pq.StringArray` na leitura |
| Atribuição sequencial por registro | inverter a ordem de entrada mudava o par escolhido | pontua tudo, ordena, consome do melhor para o pior; desempate final pelo id |
| Janela sem declaração não barrava nada | transação de um ano atrás casava por valor + referência | `DefaultWindow` de 7 dias vale como portão e como escala da evidência |
| Limiar único | tudo era "casado", inclusive o duvidoso | dois limiares: `review` (60) e `auto` (85), com `ambiguous` separado |
| `MinScore` calibrado baixo demais para taxa | 97,10 contra 100,00 com tolerância 2,90 caía abaixo do limiar | piso do sinal de valor subiu para 50/60; o caso da taxa agora pontua 65 |
| Registro sem par só era contado | o operador via "1 sem par" e não descobria qual linha era | o run grava uma linha por registro; `?status=unmatched` devolve a lista |
| Aviso de ambiguidade reusava o nome do sinal de valor | uma UI mostraria "amount" duas vezes no mesmo par | sinal próprio `ambiguity`, com zero pontos |

Cobertura: 18 testes do algoritmo (exatidão, taxa, moeda, janela, agrupamento, determinismo, explicação que fecha com o score), 11 de orquestração e persistência (run, falha de ledger, ingestão de outra fonte, ciclo de revisão), 12 de API (rotas, 503 sem ledger, validação, 409, 422, filtros). `e2e_recon_match.py`: 25 asserções contra o ledger real, repetível — 2 casados automaticamente (98 e 91 pontos), 1 na fila de revisão, 1 sem par, nenhuma transação consumida duas vezes, confirmação assinada e segunda decisão recusada.

**Limitação conhecida e próxima correção:** o casamento é escopado por moeda e janela de tempo, não por ledger. Num deployment com vários ledgers na mesma moeda isso é largo demais. Está documentado no README em vez de escondido, porque muda o que um "casado" significa.

### 4.4 Reconciliação automática — fatia 3: exceções (07/12)

Um run que explica 98% do extrato ainda deixou 2% que alguém precisa decidir. O valor não está em contar esses 2%: está em dizer exatamente o que há de errado em cada um. Uma exceção aqui carrega tipo, severidade e uma frase que nomeia os números — porque "1 sem par" é um status, e "a linha do extrato de 999,00 em 07/12 não tem lançamento no ledger dentro da janela" é uma tarefa.

| Tipo | Severidade | O que significa |
|---|---|---|
| `missing_in_ledger` | alta | o banco diz que o dinheiro andou e o livro não sabe |
| `orphan_in_ledger` | alta | o livro diz que o dinheiro andou e o extrato não menciona |
| `ambiguous_match` | média | mais de um lançamento explica a linha igualmente bem |
| `amount_mismatch` | média | o par foi aceito mas os valores diferem — normalmente uma taxa que alguém precisa lançar |
| `date_mismatch` | baixa | o par está a mais de dois dias — normalmente liquidação tardia, às vezes coincidência |

| Capacidade | Como ficou |
|---|---|
| **Detecção determinística** | as exceções saem da mesma passagem que gerou os pares, então nunca discordam deles. Mesma entrada, mesma lista, mesma ordem |
| **Explicação específica** | cada frase nomeia referência, valor e data; cada uma traz sugestão de próximo passo |
| **Órfãos limitados ao período** | o pool de candidatos é maior que o extrato de propósito; tratar tudo que não foi consumido como achado reportaria a transação da semana seguinte |
| **Fechamento assinado** | exige motivo escrito e responsável nomeado; a constraint do banco impede um achado meio-fechado. Segunda decisão → `409` |
| **Resumo para painel** | `GET /runs/:id/exceptions/summary` devolve abertos por severidade, sem paginar a lista |

Defeitos encontrados e corrigidos nesta fatia:

| Defeito | Sintoma | Correção |
|---|---|---|
| Data renderizada no fuso do servidor | linha de 07/12 aparecia como 06/12 na explicação — o off-by-one que faz o operador desconfiar do relatório inteiro | `calendarDate` renderiza em UTC; teste cobre ida e volta do CSV |
| Exceção sem motivo podia ser fechada | "resolvido" sem explicação é indistinguível de "ignorado sem olhar" | store recusa; constraint no banco reforça |
| Órfão sem período | padding da janela virava achado | `OrphansInPeriod` limita ao período do próprio extrato |

Cobertura: 11 testes de detecção (cada tipo, ordenação, determinismo, padding, data em UTC) e 7 de ciclo de vida e resumo; 8 asserções de API sobre o painel. `e2e_recon_match.py` passou a 40 asserções, repetível: exceção de linha sem par, exceção de taxa, explicação e sugestão em todas, resumo por severidade, fechamento assinado, segunda decisão recusada, achado fechado sai do resumo.

### 4.5 Reconciliação automática — fatia 3b: resolução, o lançamento preparado (07/12)

Um achado diz o que está errado. Um rascunho de ajuste diz o que fazer, na única forma que pode ser lançada: **duas linhas que somam zero**, datadas no dia em que o dinheiro andou, com um aprovador nomeado. Este módulo prepara esse lançamento e para aí. Ele nunca escreve no ledger.

Essa fronteira é o desenho inteiro. Um reconciliador que lança sozinho é um programa decidindo, sem ninguém olhando, que o livro estava errado e que sua própria aritmética estava certa — é assim que começa a maior parte dos incidentes de conciliação. Três coisas ficam entre o rascunho e o dinheiro:

| Portão | O que ele garante |
|---|---|
| **Regra explícita** | as duas contas, o teto e os aprovadores vêm do cliente, nunca são inferidos. Sem regra, sem rascunho (`404 RECON_RULE_NOT_FOUND`) |
| **Teto** | `max_amount` por lançamento. Uma regra que pode mover qualquer valor pode esvaziar uma conta depois de um parse ruim (`422 RECON_ADJUSTMENT_TOO_LARGE`) |
| **Aprovador da lista da própria regra** | a autorização vem da regra e é reconferida na hora de aprovar, então uma permissão revogada não sobrevive à revogação (`403 RECON_NOT_AUTHORIZED`) |

Só diferença de dinheiro é lançável. `ambiguous_match` e `date_mismatch` são perguntas sobre *qual* transação é esta; um lançamento responderia outra pergunta e deixaria a real em aberto — são recusados com `409`, e uma regra nem pode ser criada para eles.

A direção do ajuste é derivada, não configurada, e `ledger_account` é sempre a conta onde o dinheiro do extrato cai:

| Achado | O lançamento |
|---|---|
| `missing_in_ledger` | o valor assinado do extrato: um depósito de 999,00 debita o banco e credita a contrapartida |
| `amount_mismatch` | a diferença: 248,00 contra um livro de 250,00 credita 2,00 no banco e debita a taxa |
| `orphan_in_ledger` | a negação, estornando um lançamento que o banco nunca mostrou |

Duas invariantes são reforçadas duas vezes, no código e no schema, porque ambas são sobre dinheiro andando duas vezes: o lançamento fecha em zero, e um achado tem **no máximo um rascunho não recusado** (índice único parcial). Recusa é histórico, não cadeado: ela libera o achado para um rascunho melhor e o motivo fica preso a ela.

Rascunho aprovado ainda não é lançamento. Transformá-lo em lançamento é um ato separado, deliberado, de outro chamador.

Defeitos encontrados e corrigidos nesta fatia:

| Defeito | Sintoma | Correção |
|---|---|---|
| `LIMIT 0` no Postgres devolvia zero linhas | a regra recém-criada "não existia" e o preparo respondia `404`; o contrato do store diz que `limit 0` é "sem limite" | `LIMIT NULLIF($n, 0)` em todas as listagens, e o contrato escrito na interface `Store` |
| Período do órfão colapsava num instante | linhas de extrato são meia-noite UTC, então um lançamento das 14h do mesmo dia ficava fora do período e nunca era reportado — justamente o achado que o painel existe para mostrar | `periodOf` passa a cobrir dias inteiros; teste de ponta a ponta com transação da tarde |
| Data de lançamento atravessava como instante | um `time.Time` enviado para coluna `date` sofre o fuso da sessão: 07/12 vira 06/12 a oeste de Greenwich | a data cruza como literal `YYYY-MM-DD` com `::date` |
| Rascunho podia nascer aprovado | um caminho de código poderia inserir `approved` sem assinatura | store recusa qualquer status que não seja `draft`; o banco também |
| Conta única dos dois lados | regra com a mesma conta em `ledger_account` e `offset_account` geraria lançamento que não ajusta nada | validação na regra e constraint no schema |

Cobertura: 27 testes no pacote (direção do ajuste por tipo, teto exato e por precisão, pureza, validação de regra, JSON sem float, rascunho único, autorização reconferida, recusa com motivo, histórico) e 13 de API; `e2e_recon_match.py` passou a 86 asserções contra a stack real, repetível: sem regra não há rascunho, regra inválida recusada, lançamento fecha em zero, data é a da transação, memo cita o extrato, segundo rascunho recusado, aprovador anônimo/estranho recusado, aprovação final, teto, regra desativada, recusa com motivo liberando novo rascunho.

### 4.6 Reconciliação automática — fatia 4: o fechamento, o documento que vira registro (07/12)

Um fechamento é o instante em que a conciliação deixa de ser documento de trabalho e vira registro. É um snapshot imutável de um run: os números como estavam, os achados que estavam abertos quando alguém assinou, e quem assinou.

Duas coisas o tornam melhor que recalcular depois:

- **Ele não pode mentir.** Todo número é copiado do run no instante do fechamento e congelado ali. Um mês depois o ledger andou e os pares envelheceram; recalcular responderia "como isso estaria hoje", que não é a pergunta que um auditor faz.
- **Ele não pode ser assinado sobre uma pergunta aberta.** O fechamento recusa enquanto um achado de severidade alta estiver sem explicação ou um par que ninguém julgou estiver esperando — e nomeia exatamente quais. "Fechado" com uma linha de 999,00 que ninguém olhou é pior que "não fechado".

E ele declara a aritmética que aceitou:

| Número | O que é |
|---|---|
| `statement_total` | soma de todas as linhas do extrato |
| `ledger_total` | soma do lado do livro de cada par aceito |
| `difference` | extrato − livro: do que banco e livros discordam |
| `adjustment_total` | correções já aprovadas, somadas pelo lado do livro |
| `residual` | `difference − adjustment_total`: a parte que ninguém explicou |

`residual` diferente de zero é permitido — desde que venha com uma frase dizendo por quê (`422 RECON_CLOSE_NEEDS_NOTE`, e a recusa já informa o valor e os três insumos). Zero pode ser silencioso. Essa é a diferença entre formalidade e conciliação: o número fica no registro, na frente de quem assinou.

| Capacidade | Como ficou |
|---|---|
| **Um run, um fechamento** | índice único em `run_id`. A segunda assinatura perde no índice em vez de sobrescrever a primeira — e o `409` nomeia o fechamento que já existe, para o chamador ler o registro em vez de tentar de novo |
| **Recusa que ensina** | a mensagem lista os achados abertos e os pares não julgados por identificador e tipo; quem lê sabe o que fazer |
| **Aritmética conferível** | `residual = difference − adjustment_total` é constraint no banco, não convenção no código. Um snapshot cujos números não fecham é recusado |
| **Período é dia, não instante** | `DATE`, não `TIMESTAMPTZ`. Um período que muda de dia conforme o fuso do leitor é outro período |
| **Totais em `NUMERIC`, não `BIGINT`** | são somas: nenhum valor individual estoura `int64`, uma soma pode. `NUMERIC` é exato e sem teto |
| **Identificadores junto dos contadores** | `open_exception_ids` e `approved_adjustment_ids` ficam ao lado dos números que explicam. Um contador é uma afirmação; a lista é o que permite conferi-la meses depois |

Defeitos encontrados e corrigidos nesta fatia:

| Defeito | Sintoma | Correção |
|---|---|---|
| Servidor antigo segurava a porta 5001 | o binário novo morria com `bind: Only one usage of each socket address` e o e2e era respondido por código sem as rotas novas — 5 falhas que pareciam "a rota não existe" | `verify-slice3b.sh` mata qualquer `tract.exe` antes de subir, confere que o processo iniciado continua vivo e sonda uma rota que só existe no binário novo |
| `isNoClose` comparava texto | um erro de leitura embrulhado com contexto podia ser lido como "não há fechamento" | `errors.Is(err, ErrNoClose)` |
| `409` nomeava o run, não o fechamento | o chamador sabia que falhou, não o que ler | a mensagem carrega `close_id` e quem assinou |
| Extrato vazio não fechava | `periodOf` devolvia período zero e o store recusava com "must name the period it covers" — um mês sem movimento ficava sem fechamento possível | período cai no dia do próprio run, declarado no comentário, e `TestComputeCloseClosesAnEmptyStatement` cobre |
| **O sinal do ajuste dependia da ordem do array** | `LedgerDelta` lia `Lines[0]`; um rascunho com as duas linhas invertidas invertia a correção e o resíduo de um fechamento assinado mudava sem ninguém tocar em nada | o rascunho passa a gravar `ledger_account` (migração `1795000000`, backfill a partir da regra) e `LedgerDelta` procura a linha **por conta**, não por posição. Conta registrada sem linha correspondente bloqueia o fechamento em vez de contribuir com zero |

Cobertura: 20 testes no pacote (assinatura obrigatória, run não concluído, achado grave aberto, achado leve permitido com identificador no registro, par não julgado, aritmética exata, nota obrigatória, contadores por status, determinismo, delta do livro, segundo fechamento recusado, ausência como `ErrNoClose`, aritmética editada recusada, cópia defensiva, ordenação e filtro por fonte, `CloseRun` ponta a ponta, fonte alheia recusada, extrato vazio) e 9 de API; `e2e_recon_match.py` passou a 113 asserções contra a stack real, repetível: sem assinatura não fecha, achado grave bloqueia, recusa não deixa registro, resíduo zera depois do ajuste aprovado, `extrato − livro = diferença` e `diferença − ajustes = resíduo` conferidos em centavos, segunda assinatura recusada nomeando o fechamento existente, leitura por run e por id, listagem por fonte, `404` preciso para fechamento inexistente.

---

## 6. O que não vamos fazer

- Não vamos escrever motor de replay determinístico próprio: é projeto de anos e não resolve nosso problema.
- Não vamos acoplar Temporal: infra nova para um ledger Postgres-native é regressão operacional.
- Não vamos deixar a DSL virar runtime: ela compila, o kernel executa.
- Não vamos construir as quatro camadas em paralelo: acoplariam mal.
- Não vamos permitir que a IA publique direto no ledger.
- Não vamos fingir que "conectividade" é um `http.Post` por provedor: sem taxonomia de erro é inútil para orquestração.

---

## 7. Como isso vira dinheiro

O core open-source continua sendo a porta de entrada (self-host, Apache-2.0, sem atrito). A receita nasce onde a operação fica difícil:

| Oferta | O que é vendido | Por que o cliente paga |
|---|---|---|
| **Cloud — Workflows** | Execuções duráveis, journal, replay, editor visual | Parar de escrever e manter orquestração financeira à mão |
| **Cloud — Connectivity** | Adaptadores, webhooks normalizados, roteamento entre PSPs | Trocar de provedor sem reescrever o sistema; Pix e Open Finance prontos |
| **Cloud — DSL/Compile** | Validação estática, CI check, política de deploy | Evitar erro com dinheiro real |
| **Cloud — AI** | Diagnóstico de runs, sugestão de definições, explain | Reduzir tempo de investigação de incidente |
| **Enterprise / Support** | Multi-tenancy, SLA, SOC 2, auditoria do motor, instalação privada | Requisito de compra em fintech e banco |

**Cobrança sugerida:** por volume de execução de workflow + por conexão de provedor ativa, com tier enterprise por isolamento e conformidade. O ledger em si permanece commodity e gratuito — é o funil, não o produto.

**Sequência comercial:** vender Workflow primeiro (é onde a dor é imediata e o diferencial é visível), usar Connectivity para expansão de conta, e AI como upsell de maturidade.

---

## 8. Leitura para investidor (resumo)

A Tract já tem engenharia acima da média e um núcleo contábil correto — isso é necessário, mas não suficiente: ledger open-source é mercado disputado e o core sozinho não sustenta pricing. As quatro camadas transformam um componente de infraestrutura numa **plataforma de operação financeira**, com três efeitos:

1. **Aumenta o ticket** — de "banco de dados financeiro" para "sistema onde o dinheiro é operado".
2. **Cria lock-in legítimo** — definições de workflow, programas na DSL e integrações normalizadas passam a viver dentro da plataforma.
3. **Cria barreira de cópia** — as camadas dependem de um núcleo contábil correto e de um journal compartilhado; copiar uma peça isolada não reproduz a garantia.

O risco é de execução, não de tese: são quatro projetos sérios, e a ordem de construção existe justamente para não tentar os quatro de uma vez. A validação econômica ainda está pendente — o que se pode mostrar hoje é produto e arquitetura, não ARR.
