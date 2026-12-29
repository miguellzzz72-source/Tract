# Conferência de taxas e prazos — plano de implementação

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `tract reconcile --contract contrato.json` aponta taxa cobrada acima do contrato e repasse atrasado.

**Architecture:** Função pura que roda depois do matching, sobre os registros preparados e os pares já calculados em `ReconcileLocal`. O resultado vai num campo opcional de `LocalReport`, renderizado em HTML e JSON. O matching não muda.

**Tech Stack:** Go (biblioteca padrão, `math/big`), cobra, `html/template`, WASM.

**Spec:** `docs/superpowers/specs/2026-12-28-conferencia-taxas-prazos-design.md`

## Global Constraints

- Branch `feat/fee-and-payout-audit`. Há trabalho sem commit que não é deste plano (cadastro): use `git add` só com os caminhos da tarefa, nunca `git add -A` ou `.`.
- Commits sem `Co-Authored-By`.
- Nenhuma dependência nova. Arquivos novos abaixo de 500 linhas.
- Sem contrato, relatório HTML, JSON e resumo do terminal idênticos aos atuais.
- Dinheiro em `*big.Int` de unidades menores; nunca float.
- Tolerância da taxa: 1 unidade menor. Textos ao usuário em pt-BR.
- Na dúvida, "não conferida" com motivo; nunca acusar.
- Testes: `go test -buildvcs=false ./reconciliation/ ./cmd/ -run <nome>`. A suíte completa de `./cmd` exige Postgres.

## Review Focus

1. Contrato salvo pelo Bloco de Notas ou PowerShell (BOM UTF-8): deve ser lido normalmente.
2. Estorno de taxa (linha positiva "Estorno taxa Pix"): não conta como venda; o grupo fica não conferido.
3. Número com vírgula (`"0,99"`): erro que cita o campo e pede ponto.
4. Erro de digitação em `reconhecer`: o relatório mostra o meio com 0 vendas, em vez de parecer tudo certo.
5. `--out` ou `--json` apontando para o arquivo do contrato: recusar sem sobrescrever.

---

### Task 1: Contrato

**Files:** Create `reconciliation/contract.go`, `reconciliation/contract_test.go`

**Interfaces — Produces:**

```go
type Contract struct {
	FeeTerms []string         // termos_taxa, já normalizados
	Holidays map[string]bool  // "2006-01-02"
	Methods  []ContractMethod // meios
}
type ContractMethod struct {
	Name         string   // nome
	Terms        []string // reconhecer, normalizados
	RateBps      int      // percentual
	Fixed, Min   *big.Int // fixo, minimo; ausente = 0
	TermDays     *int     // prazo_dias; nil = só confere taxa
	BusinessDays bool     // dias == "uteis"; padrão "corridos"
}
func ParseContract(data []byte, precision int) (*Contract, error)
func (m ContractMethod) ExpectedFee(gross *big.Int) *big.Int
func (c *Contract) MethodFor(description string) (ContractMethod, bool)
func foldText(s string) string // minúsculas, sem acentos pt-BR
```

- [ ] **Step 1: Testes que falham**

Contrato de teste (const `testContract`): o JSON de exemplo do spec.

```go
// TestExpectedFee (precision 100)
// Pix: 9900 -> 98; 990 -> 49 (mínimo)
// Cartão: 19990 -> 837
// percentual "1.00", gross 150 -> 2 (metade para cima)

// TestMethodFor
// "PIX RECEBIDO - Pedido #1" -> Pix
// "Cartao de Credito - Pedido #2" -> Cartão de crédito
// "Transferência" -> false
// "cartão" (meio A) e "cartão de crédito" (meio B): vence B
// mesmo termo em dois meios -> false

// TestParseContractRejects: erro para campo desconhecido, "0,99" (mensagem contém
// "percentual" e "ponto"), valor negativo, meio sem reconhecer, sem meios,
// "dias": "semanas", feriado "02/11/2026", termos_taxa ausente

// TestParseContractBOM: "\ufeff"+testContract é aceito
```

- [ ] **Step 2:** rodar `-run 'ExpectedFee|MethodFor|ParseContract'`; esperado: não compila.
- [ ] **Step 3: Implementar.** `json.Decoder` com `DisallowUnknownFields`; percentual com `ParseTolerancePercent`; fixo e mínimo com `ParseAmount(..., precision, FormatPlain)`. Erros embrulham `ErrInvalidSource` e citam o campo. Esperado = `max(Min, (gross*RateBps + 5000)/10000 + Fixed)`.
- [ ] **Step 4:** mesmo comando; esperado PASS.
- [ ] **Step 5:** commit de `reconciliation/contract.go`, `contract_test.go`, o spec e este plano: `feat(reconcile): parse PSP fee contracts`.

### Task 2: Conferência

**Files:** Create `reconciliation/contract_check.go`, `contract_check_test.go`; modify `reconciliation/local.go` (campos e uma chamada)

**Interfaces — Consumes:** Task 1. **Produces:**

```go
// LocalOptions.Contract *Contract
// LocalReport.Contract *ContractReport `json:"contract,omitempty"`
type ContractReport struct {
	SalesChecked  int             `json:"sales_checked"`
	Overcharged   string          `json:"overcharged_total"` // soma de cobrado-esperado
	LateTotal     string          `json:"late_total"`        // soma do bruto das vendas atrasadas
	Methods       []MethodSummary `json:"methods"`           // todos do contrato, na ordem
	Over, Under   []FeeFinding    // json "over", "under"
	Late          []LateFinding   // json "late"
	Unchecked     []UncheckedLine // json "unchecked"
}
type MethodSummary struct{ Name string; Sales int }
type FeeFinding struct{ RecordID, Reference, Method, Gross, Charged, Expected, Difference string }
type LateFinding struct{ RecordID, Reference, Method, Gross, SoldOn, PaidOn string; Days, TermDays int }
type UncheckedLine struct{ RecordID, Reference, Description, Check, Reason string } // Check: "taxa" | "prazo"
func checkContract(c *Contract, statement []*Record, ledgerByID map[string]*Record, pairs []*Pair, precision int, currency string) *ContractReport
func paymentDelayDays(sold, paid time.Time, business bool, holidays map[string]bool) int
```

(Ajuste o tipo de `pairs` ao de `Match(...).Pairs`.) Campos JSON em snake_case.

Motivos (texto exato): `sem referência`, `mais de uma venda na mesma referência`, `estorno de taxa`, `meio de pagamento não reconhecido`, `sem linha de taxa`, `outra moeda`, `par não confirmado`, `livro sem um único lançamento positivo`.

Regras: venda = linha positiva sem termo de taxa. Taxa = linhas negativas da mesma referência com termo de taxa (podem ser várias). "sem linha de taxa" só quando o esperado > 1. Prazo usa o par `matched` da venda; datas comparadas por dia de calendário UTC; atraso quando dias > `TermDays`. Em dias úteis, contar os dias após a venda até o repasse, exceto sábado, domingo e feriados.

- [ ] **Step 1: Testes que falham** (via `ReconcileLocal`, extrato e livro montados em memória, contrato da Task 1)

```go
// TestContractOvercharge: Pix 9900 com taxa -150 -> Over[0] Charged "1.50",
//   Expected "0.98", Difference "0.52"; Overcharged "0.52"
// TestContractRoundingTolerance: taxa -99 -> Over e Under vazios
// TestContractUndercharge: taxa -50 -> Under 1; Overcharged "0.00"
// TestContractUnchecked: um caso por motivo acima
// TestContractFeeReversal: venda + taxa + "Estorno taxa Pix" +0.99 -> "estorno de taxa"
// TestContractRefundIgnored: linha negativa "Estorno Pix" não soma na taxa
// TestContractLate: venda 01/11, repasse 04/11, prazo 1 -> Late Days 3, LateTotal "99.00"
// TestContractOnTime: repasse 02/11 -> Late vazio; repasse antes da venda -> vazio
// TestPaymentDelayBusinessDays: sex 06/11/2026 -> ter 10/11 = 2; com feriado 09/11 = 1
// TestContractMethodWithoutSales: meio sem venda aparece em Methods com Sales 0
// TestNoContractNoSection: report.Contract == nil e o JSON não tem "contract"
```

- [ ] **Step 2:** rodar `-run 'Contract|PaymentDelay'`; esperado: não compila.
- [ ] **Step 3: Implementar.** Em `ReconcileLocal`, depois dos pares: `if opts.Contract != nil { report.Contract = checkContract(...) }`. Listas na ordem do extrato.
- [ ] **Step 4:** `go test -buildvcs=false ./reconciliation/`; esperado PASS.
- [ ] **Step 5: Teste com o piloto.** `TestContractPilotReference` em `contract_check_test.go`: lê `../demo/pilot-reference` com `ReconcileLocalFiles` e o contrato Pix 0.99 mín 0.49 D+1, crédito 3.99+0.39 D+30, débito 3.99+0.39 D+2. Exige `len(Over)==0`, `len(Late)==0`, `SalesChecked>0`. Depois altera em memória uma única linha "Taxa Pix" em +1,00 e exige exatamente um item em `Over`. Se o piloto contradisser o esperado, investigar e relatar antes de ajustar o teste.
- [ ] **Step 6:** commit: `feat(reconcile): check fees and payout terms against the contract`.

### Task 3: CLI, relatório, navegador e README

**Files:** Modify `cmd/reconcile.go`, `cmd/reconcile_test.go`, `reconciliation/report_html.go`, `report_template.html`, `report_html_test.go`, `cmd/reconcile-wasm/main.go`, `README.md`

**Interfaces — Consumes:** `ParseContract`, `LocalOptions.Contract`, `LocalReport.Contract`.
**Produces:** flag `--contract <arquivo>`; `tractReconcile(nomeExtrato, bytesExtrato, nomeLivro, bytesLivro, contratoJSON?)`.

- [ ] **Step 1: Testes que falham**

```go
// TestReconcileContractFlag: resumo contém "cobrado a mais: R$ 0,52" e
//   "repasses atrasados: 1"; HTML contém "Taxas e prazos"
// TestReconcileInvalidContract: erro e nenhum arquivo de relatório criado
// TestReconcileOutputOverContract: --out == contrato -> erro, contrato intacto
// TestReconcileContractDoesNotAffectFailOn: só achado de contrato, --fail-on low -> sem erro
// TestReportWithoutContract (report_html_test.go): HTML sem "Taxas e prazos"
```

- [ ] **Step 2:** rodar `-run 'Reconcile|Report'` nos dois pacotes; esperado FAIL.
- [ ] **Step 3: Implementar.**
  - CLI: ler e validar o contrato junto dos outros arquivos, antes de gerar saída; incluí-lo na checagem de `sameReconcilePath`; duas linhas no resumo, só com contrato.
  - HTML: `{{with .Contract}}` após "Divergências": totais, vendas por meio, tabelas de cobrança a mais, atrasos e cobrança a menor, e não conferidas dentro de `<details>` com contagem por motivo. Nota fixa: "O prazo é contado da data do lançamento no livro, que deve ser a data da venda." Usar o `money` e o `brDate` existentes.
  - WASM: quinto argumento string opcional (ausente, `undefined` ou vazio = sem contrato); erro de contrato volta como `{ok:false}`.
  - README: subseção em "Try it in two minutes" com o comando e o exemplo de contrato, dizendo que a página do site ainda não tem o campo.
- [ ] **Step 4: Verificar.**
  - `go test -buildvcs=false ./reconciliation/` e `./cmd/ -run Reconcile`: PASS.
  - `GOOS=js GOARCH=wasm go build -buildvcs=false -o /tmp/r.wasm ./cmd/reconcile-wasm`: sem saída.
  - Rodar o comando real sobre `demo/pilot-semireal/bank-csv` com um contrato e olhar o HTML.
- [ ] **Step 5:** commit dos sete arquivos: `feat(reconcile): add --contract to the offline report`.
