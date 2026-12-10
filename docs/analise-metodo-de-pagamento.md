# Análise: qual o melhor método de pagamento para o Tract

> Documento gerado em 10/12/2026, com base na análise do código-fonte do Tract
> (ledger de dupla entrada + reconciliação para marketplaces e PSPs).

## TL;DR

Não existe "um único melhor método" — o Tract opera em **dois eixos distintos**:

| Eixo | Melhor escolha | Por quê |
|---|---|---|
| **Trilho que o Tract deve SUPORTAR** (clientes: marketplaces/PSPs) | **Pix** como âncora + **cartão** como segundo trilho | Pix já está implementado via AbacatePay, é barato, instantâneo e de risco baixíssimo; cartão é obrigatório para escala global |
| **Como o Tract deve COBRAR pelo próprio SaaS** | **Cartão em assinatura via Merchant of Record (Paddle)** + Pix local como co-trilho BR | MoR resolve assinatura, cross-border e impostos sem custódia; Pix maximiza conversão no público brasileiro (ver §4 — Lemon Squeezy está encerrando) |

**O maior valor arquitetural não é o método — é a abstração `Provider` + a
reconciliação provider-agnostic.** Pix é o adapter de referência; cartão é o
próximo. O pré-requisito para qualquer estratégia multi-rail é o **registry de
providers** (hoje o Tract injeta um único provider por processo).

---

## 1. O que existe hoje

**Posicionamento correto do projeto:** o Tract **não é** processador nem
custodiante de fundos. É *system of record*: ledger, workflow durável e
reconciliação. O provedor move o dinheiro; o Tract registra request, IDs
externos e estado normalizado. Isso mantém o projeto fora de licença financeira
e viabiliza o modelo Apache-2.0.

### Contrato `Provider`
`internal/providers/provider.go` — interface enxuta com 8 métodos:
`InitiatePayment`, `Authorize`, `Capture`, `Refund`, `Payout`, `Transfer`,
`ParseWebhook`, `Classify`.

- Dinheiro normalizado: `Money{MinorUnits *big.Int, Currency, Precision}` — nunca float.
- Estados: `pending / settled / authorized / requires_capture / failed / disputed / refunded / cancelled / expired / no_payment_due`.
- Erros classificados: `retryable`, `terminal`, `unknown` (plus `UnsupportedOperationError`, `AmbiguousResultError`, `InvalidRequestError`, `UnknownStateError`).
- `PaymentAction` já carrega `PixCopyPaste`, `QRCodeBase64`, `RedirectURL`, `ExpiresAt` — o shape antecipa tanto Pix quanto checkout de cartão.

### Único adapter: AbacatePay (`internal/providers/abacatepay/`)

- **Entrada: somente Pix transparente** (`InitiatePayment` rejeita qualquer método ≠ `PIX`).
- `Authorize` / `Capture`: existem na interface mas retornam *unsupported* (AbacatePay não faz hold de cartão).
- `Refund`: **apenas estorno total**.
- `Payout`: saque para chave Pix própria (mín. R$ 3,50). `Transfer`: Pix para terceiro (mín. R$ 1,00), com validação de sintaxe de chave.
- `ParseWebhook`: HMAC-SHA256 sobre o body cru (`X-Webhook-Signature`) **+** segredo de auth (`X-Webhook-Secret`, constant-time).
- Reconciliação: connector dedicado lê `GET /v2/bank-statement/list` (cursor, fuso `America/Sao_Paulo`, centavos inteiros, sinal em `balanceEffect`, múltiplos movimentos por transação).

### Como o pagamento é disparado
- Não há endpoint REST de pagamento. Paga-se definindo um **workflow** com nó `payment.*` (`internal/workflowactivities/`).
- O **DSL financeiro aceita apenas `ledger.transfer`** (+ compensação `ledger.refund`) em `dsl/compile.go` — pagamento não é *first-class* no DSL ainda.
- **Um único provider por processo**, escolhido por config (`payments.abacatepay_api_key`). Não existe registry/roteamento.
- Webhooks de saída existem só para eventos do ledger — não para eventos de pagamento.
- A reconciliação recebe webhooks para **autenticar e disparar um pull** (evita duplicidade entre webhook e extrato).

---

## 2. Comparativo de métodos de pagamento

### Eixo A — trilhos para os clientes do Tract (Brasil primeiro)

| # | Método | Taxas | Liquidação | Risco | Encaixe no Tract | Veredito |
|---|---|---|---|---|---|---|
| 1 | **Pix** | ~0–1% | Segundos, D+0, 24/7 | Baixíssimo (push irrevogável) | Excelente — já modelado e reconciliado | **Âncora do mercado BR** |
| 2 | **Cartão de crédito** | 3–5% BR / ~2,9%+ US | D+30 BR / T+2 US | Alto (disputa/chargeback) | Bom — usa `authorized`/`capture` já previstos | **2º trilho obrigatório** |
| 3 | **Boleto** | Flat R$ 1–3 + % | D+1 a D+3; expira | Baixo | Bom (`pending→expired`) | Nicho B2B / ticket alto |
| 4 | **Carteiras** (Apple/Google Pay, Mercado Pago) | via PSP | via PSP | Herda do cartão | Neutro | Vem "de graça" via PSP — não construir separado |
| 5 | **Crypto / stablecoin** | Baixo on-chain, caro no off-ramp | Rápido on-chain, lento p/ BRL | Irreversível, regulação incerta | Neutro | **Evitar no início** |

### Eixo B — como cobrar pelo próprio SaaS

| # | Estratégia | Por quê |
|---|---|---|
| 1 | **Cartão em assinatura via MoR** (**Paddle**) | Cobra em BRL/USD de qualquer país, resolve imposto/VAT, assinatura nativa, zero ops fiscal — ideal para fundador solo no BR com ambição global/YC. ⚠️ Lemon Squeezy encerra em 31/03/2027; Stripe Managed Payments não aceita empresa no Brasil (ver §4) |
| 2 | **Pix recorrente via PSP local** (Asaas/Pagar.me/AbacatePay) | Melhor conversão e menor taxa no público BR |
| 3 | **Stripe direto** | Controle total, mas assume imposto e ops |
| 4 | **Boleto** p/ faturas B2B anuais | Ticket alto, comprador PJ |
| 5 | **Crypto** | Não cobrar o SaaS em crypto |

**Dogfooding como narrativa de produto:** cobrar via MoR/PSP, mas lançar cada
fatura e repasse **no próprio ledger** e reconciliar o payout do provedor com o
connector de reconciliação. Vira case de venda: *"rodamos nosso financeiro no
Tract"*.

---

## 3. Recomendação final

1. **Pix é o melhor método possível para o produto e para o público brasileiro.**
   Menor custo, liquidação instantânea, risco quase nulo, melhor encaixe no
   ledger. Já implementado — deve ser o connector de referência e o motor de
   aquisição inicial.

2. **Cartão via Merchant of Record é o melhor motor de cobrança do SaaS global**
   — na prática, **Paddle**, que aceita vendedor brasileiro, resolve assinatura,
   cross-border e impostos sem custódia e já oferece Pix Automático para compradores
   no Brasil. (Lemon Squeezy não é mais opção: encerra em 31/03/2027. Stripe
   Managed Payments não aceita empresa sediada no Brasil.) Pix local entra como
   co-trilho BR.

3. **Manter o core provider-agnostic.** O produto não é Pix nem cartão: é a
   abstração `Provider` + reconciliação. Cartão é o segundo adapter porque
   exercita `Authorize`/`Capture` que o contrato já tem (e o AbacatePay não cobre).

### Caminho de implementação (ordem de prioridade)

1. **Registry multi-provider** — pré-requisito de tudo.
   `cmd/workflow.go`, `cmd/server.go`, `internal/workflowactivities/ledger.go`,
   `internal/workflowactivities/payments.go`, `config/config.go` (mapa
   `nome→Provider` + `provider` no config do nó).
2. **Connector de reconciliação Stripe** — `reconciliation/stripe.go` + liberar
   `kind` em `model.go`/`pull.go`/`ingest.go` + rota em `api/reconciliation_connect.go`.
3. **Adapter `internal/providers/stripe/`** — os 8 métodos completos
   (checkout cartão/Pix, authorize/capture reais, refund total/parcial,
   Payout/Transfer via Connect), usando `redirect_url` já previsto.
4. **Receiver HTTP de pagamento** — ligar `ParseWebhook` a uma rota idempotente
   com dedup durável (hoje só existe o parser).
5. **DSL first-class para pagamento (fase 2)** — estender `dsl/compile.go`.
6. **Billing do SaaS fora do core** — hub fino sobre o MoR, lançando no ledger e
   reconciliando payouts.
7. **Boleto (fase 3)** — somente com demanda B2B comprovada.

---

## 4. Comparativo detalhado de taxas (verificado em dez/2026)

### 4.1 Receber no Brasil — exemplo sobre R$ 100

| Trilho | Provedor | Taxa | Líquido | Liquidação |
|---|---|---|---|---|
| **Pix** | **AbacatePay** | **R$ 0,80 fixo** (~0,80%) | R$ 99,20 | segundos, D+0 |
| Pix | Stripe Brasil | 1,19% (mín. R$ 0,50) | R$ 98,81 | até T+2 |
| Cartão doméstico | AbacatePay | 3,5% + R$ 0,60 (D+30) | R$ 95,90 | D+30 (D+1 = 5,42% + R$ 0,60) |
| Cartão doméstico | Stripe Brasil | 3,99% + R$ 0,39 | R$ 95,62 | conforme plano |
| Cartão internacional | Stripe Brasil | +2% sobre a taxa doméstica (~5,99% + R$ 0,39) | ~R$ 93,62 | — |
| Boleto | AbacatePay | R$ 2,50 (R$ 0,80 se pago via Pix) | R$ 97,50 | D+1 a D+3 |
| Boleto | Stripe Brasil | R$ 3,45 | R$ 96,55 | D+1 a D+3 |
| Chargeback | Stripe Brasil | R$ 55,00 por evento | — | — |

**Insight decisivo — taxa fixa vs percentual:** a taxa fixa da AbacatePay no Pix
ganha do percentual da Stripe a partir de **~R$ 67** por transação
(`0,80 / 0,0119`). Em tickets altos a diferença explode:

| Ticket | Pix AbacatePay | Pix Stripe | Vencedor |
|---|---|---|---|
| R$ 10 | R$ 0,80 (8,0%) | R$ 0,50 (mínimo, 5,0%) | Stripe |
| R$ 100 | R$ 0,80 (0,80%) | R$ 1,19 (1,19%) | AbacatePay |
| R$ 1.000 | R$ 0,80 (**0,08%**) | R$ 11,90 (1,19%) | AbacatePay |
| R$ 10.000 | R$ 0,80 (**0,008%**) | R$ 119,00 (1,19%) | AbacatePay |

Conclusão: para o público-alvo do Tract (marketplaces, tickets médios/altos),
**Pix via AbacatePay é imbatível em custo** — e o connector já existe no repo.

### 4.2 Cobrar o SaaS globalmente — exemplo sobre US$ 20/mês

| Opção | Taxa efetiva | Custo em US$ 20 | Imposto global | Vendedor no BR? |
|---|---|---|---|---|
| **Paddle (MoR)** | **5% + US$ 0,50** | **US$ 1,50 (7,5%)** | Paddle calcula, recolhe e assume | ✅ Sim (Brasil fora da lista de exclusão) |
| Stripe direto (conta BR, cartão intl.) | ~5,99% + R$ 0,39 + Stripe Tax | ~US$ 1,30 + ops | Você recolhe em cada país | ✅ Sim |
| Stripe Managed Payments (MoR) | 3,5% + processamento (~2,9% + US$ 0,30) | ~US$ 1,28 | Stripe assume | ❌ **Não** — só empresa em US/CA/EU/UK/AU/JP/SG/HK/CH/NO/LI |
| Lemon Squeezy (MoR) | 5% + US$ 0,50 | — | — | ❌ **Encerrando em 31/03/2027; sign-ups fechados** |

**Como a taxa do MoR amortiza:** US$ 20 → 7,5% · US$ 50 → 6,0% · US$ 100 →
5,5% · US$ 1.000 → 5,05%. Para SaaS B2B de ticket médio, o MoR custa ~1,5–3 p.p.
a mais que Stripe direto — e devolve isso em imposto, fraude, disputa e suporte
que você **não** precisa operar.

**Pontos práticos do Paddle para um fundador no Brasil:**
- Aprovação não é automática (revisão de domínio, produto e políticas) — aplicar cedo.
- Payout mensal por wire USD/EUR/GBP ou Payoneer; mínimo de US$ 100/EUR 100/GBP 100 acumulado.
- Custos fora do headline: conversão de moeda (mid-market + 2–3%), US$ 15 por
  transferência internacional, chargeback até ~US$ 20 + valor disputado.
- Compradores no Brasil podem pagar com **Pix Automático** através do Paddle.

### 4.3 Alternativas a avaliar (MoR para vendedor BR)

| Alternativa | Status | Observação |
|---|---|---|
| **Paddle** | Recomendado | Aceita Brasil; assinatura + imposto + Pix Automático; maior custo por transação |
| Creem / Polar | A verificar | MoRs populares entre indie devs; confirmar suporte a vendedor BR e taxas atuais antes de decidir |
| FastSpring / Gumroad | A verificar | Aceitam BR historicamente, taxas/hold de payout variam |
| Stripe Managed Payments | **Indisponível** | Só empresas sediadas nos 37 países suportados (Brasil fora) — não é opção hoje |

**Regra de decisão:** se o objetivo é escala global com mínimo de ops fiscal →
**Paddle agora**. Se um dia a empresa tiver entidade nos EUA/UE → Stripe Managed
Payments passa a competir. Para o público BR puro → **Pix via AbacatePay**
(fixa) ou Stripe Brasil (percentual) direto, sem MoR.

### Fontes

- [Stripe Brasil — preços e tarifas](https://stripe.com/br/pricing)
- [AbacatePay — preços e taxas](https://www.abacatepay.com/pricing)
- [Paddle — pricing](https://www.paddle.com/pricing) · [Paddle no Brasil](https://www.paddle.com/billing/brazil) · [países suportados](https://www.paddle.com/help/start/intro-to-paddle/which-countries-are-supported-by-paddle)
- [Lemon Squeezy — pricing e aviso de encerramento](https://www.lemonsqueezy.com/pricing)
- [Stripe Managed Payments — pricing](https://stripe.com/managed-payments/pricing) · [elegibilidade](https://docs.stripe.com/payments/managed-payments/eligibility)

## 5. Riscos e o que evitar

- **Não virar custodiante/processador/PSP** — regulação BCB + PCI. O README acerta; manter isso é o que permite vender sem licença financeira.
- **Zero PAN** — nunca tocar dados de cartão; sempre tokenizar no provedor (checkout hospedado/redirect).
- **Não prometer idempotência que o provedor não dá** — AbacatePay não documenta idempotência de refund; o executor é *at-least-once*. Documentar `AmbiguousResultError`.
- **Webhook: verificar os dois fatores** (assinatura = integridade, secret = autenticação) e *fail-closed* sem secret.
- **Não usar field-map genérico para provedor crítico** — centavos, sinal e múltiplos movimentos exigem connector dedicado.
- **Single-tenant por design** — billing de vários clientes precisa de control-plane fora do core (ou 1 ledger por DB).
- **Chargeback de cartão** ainda não está modelado ponta a ponta (só o estado `disputed`); planejar lifecycle won/lost antes de cartão.
- **Boleto não é Pix** — latência D+1–D+3 e expiração mudam a conciliação.
- **AbacatePay é Brazil-only** — expansão internacional exige Stripe/Adyen; não acoplar DSL/validator a PIX.

---

**Resumo de uma linha:** Pix é o melhor método para o produto e para o público
brasileiro; cartão-via-MoR é o melhor para monetizar o SaaS globalmente; e o
maior diferencial arquitetural é o registry de providers + reconciliação
provider-agnostic, com Pix como referência e cartão como próximo adapter.
