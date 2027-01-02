package takeout

// What goes in the file. Every query takes the account as $1 and must name owner_id, and every
// table that belongs to an account is either here or in leftOut: TestPostgresEveryTableIsTakenOrExcused
// fails for a new one until somebody decides.

type sheet struct {
	file, what, query string
	// sinceActivity sheets take the limit of the plan as $2.
	sinceActivity bool
}

// In the ledger, a reference and the name of a balance carry the account they are of. The API does
// not show that part, and neither does the file.
//
// The precision of an amount is a power of ten, so the division is exact.
const (
	stamp = `, 'YYYY-MM-DD HH24:MI:SS')`
	value = `/ precision, GREATEST(length(precision::text) - 1, 0))::text, '.', ',')`
)

var sheets = []sheet{
	{file: "conferencia/fontes.csv", what: "As contas de banco e os meios de pagamento que você conferiu.", query: `
		SELECT id AS fonte, name AS nome, kind AS tipo, currency AS moeda, active AS ativa,
			to_char(created_at` + stamp + ` AS criada_em
		FROM tract.reconciliation_sources WHERE owner_id = $1 ORDER BY created_at, id`},
	{file: "conferencia/extratos.csv", what: "Cada extrato que entrou, por arquivo ou pela conexão.", query: `
		SELECT id AS extrato, source_id AS fonte, status AS situacao, record_count AS linhas, skipped_count AS repetidas,
			rejected_count AS recusadas, error AS erro, to_char(created_at` + stamp + ` AS recebido_em
		FROM tract.reconciliation_ingests WHERE owner_id = $1 ORDER BY created_at, id`},
	{file: "conferencia/linhas-do-extrato.csv", what: "As linhas dos extratos, com o que o banco ou o meio de pagamento mandou.", query: `
		SELECT id AS linha, source_id AS fonte, ingest_id AS extrato, to_char(occurred_at, 'YYYY-MM-DD') AS data,
			replace(round(amount_minor::numeric ` + value + ` AS valor, currency AS moeda, reference AS referencia,
			description AS descricao, external_id AS identificador, payment_id AS pagamento, movement AS movimento,
			method AS meio, raw AS original
		FROM tract.reconciliation_records WHERE owner_id = $1 ORDER BY occurred_at, id`},
	{file: "conferencia/vendas.csv", what: "As vendas e os lançamentos que você enviou para comparar.", query: `
		SELECT id AS venda, to_char(occurred_at, 'YYYY-MM-DD') AS data,
			replace(round(amount_minor::numeric ` + value + ` AS valor, currency AS moeda, reference AS referencia,
			description AS descricao, external_id AS identificador, import_label AS arquivo,
			to_char(imported_at` + stamp + ` AS enviada_em
		FROM tract.reconciliation_candidates WHERE owner_id = $1 ORDER BY occurred_at, id`},
	{file: "conferencia/conferencias.csv", what: "Cada vez que o Tract comparou os dois lados, e o resultado.", query: `
		SELECT id AS conferencia, source_id AS fonte, ingest_id AS extrato, status AS situacao, record_count AS linhas,
			candidate_count AS vendas, matched AS com_par, review AS para_revisar, ambiguous AS ambiguas,
			unmatched AS sem_par, error AS erro, to_char(created_at` + stamp + ` AS feita_em
		FROM tract.reconciliation_runs WHERE owner_id = $1 ORDER BY created_at, id`},
	{file: "conferencia/pares.csv", what: "Qual linha do extrato bateu com qual venda, com a nota e o motivo.", query: `
		SELECT id AS par, run_id AS conferencia, record_id AS linha, array_to_string(internal_ids, ' ') AS vendas,
			score AS nota, status AS situacao, signals AS motivos, reviewed_by AS revisado_por,
			to_char(reviewed_at` + stamp + ` AS revisado_em
		FROM tract.reconciliation_pairs WHERE owner_id = $1 ORDER BY created_at, id`},
	{file: "conferencia/achados.csv", what: "O que não bateu, linha por linha, e o que foi decidido.", query: `
		SELECT id AS achado, run_id AS conferencia, kind AS tipo, severity AS gravidade, to_char(occurred_at, 'YYYY-MM-DD') AS data,
			replace(round(amount_minor::numeric ` + value + ` AS valor, currency AS moeda, record_id AS linha,
			array_to_string(internal_ids, ' ') AS vendas, explanation AS explicacao, status AS situacao, resolution AS decisao,
			resolved_by AS decidido_por, to_char(resolved_at` + stamp + ` AS decidido_em
		FROM tract.reconciliation_exceptions WHERE owner_id = $1 ORDER BY created_at, id`},
	{file: "conferencia/casos.csv", what: "Os mesmos achados, juntos por problema, com o dinheiro de cada um.", query: `
		SELECT run_id AS conferencia, position AS ordem, body->>'title' AS caso, body->>'explanation' AS explicacao,
			replace(round(unrecorded_minor ` + value + ` AS sem_registro,
			replace(round(unconfirmed_minor ` + value + ` AS nao_confirmado, currency AS moeda,
			array_to_string(finding_ids, ' ') AS achados
		FROM tract.reconciliation_cases WHERE owner_id = $1 ORDER BY created_at, run_id, position`},
	{file: "conferencia/ajustes.csv", what: "Os lançamentos de correção preparados, aprovados ou recusados.", query: `
		SELECT id AS ajuste, exception_id AS achado, run_id AS conferencia, kind AS tipo,
			replace(round(amount_minor::numeric ` + value + ` AS valor, currency AS moeda, memo AS descricao, lines AS lancamentos,
			to_char(posting_date, 'YYYY-MM-DD') AS data, status AS situacao, approved_by AS aprovado_por,
			to_char(approved_at` + stamp + ` AS aprovado_em, rejected_by AS recusado_por, rejection AS motivo_da_recusa
		FROM tract.reconciliation_adjustment_drafts WHERE owner_id = $1 ORDER BY prepared_at, id`},
	{file: "conferencia/regras-de-ajuste.csv", what: "As regras que preparam esses lançamentos.", query: `
		SELECT id AS regra, name AS nome, source_id AS fonte, kind AS tipo, ledger_account AS conta, offset_account AS contrapartida,
			memo AS descricao, max_amount AS valor_maximo, array_to_string(approvers, ' ') AS quem_aprova, active AS ativa
		FROM tract.reconciliation_adjustment_rules WHERE owner_id = $1 ORDER BY created_at, id`},
	{file: "conferencia/fechamentos.csv", what: "Os períodos fechados, com quem assinou e os totais.", query: `
		SELECT id AS fechamento, run_id AS conferencia, source_id AS fonte, to_char(period_start, 'YYYY-MM-DD') AS de,
			to_char(period_end, 'YYYY-MM-DD') AS ate, currency AS moeda,
			replace(round(statement_total ` + value + ` AS total_do_extrato,
			replace(round(ledger_total ` + value + ` AS total_das_vendas,
			replace(round(residual ` + value + ` AS diferenca, exceptions_open AS achados_abertos, note AS observacao,
			closed_by AS fechado_por, to_char(closed_at` + stamp + ` AS fechado_em
		FROM tract.reconciliation_closes WHERE owner_id = $1 ORDER BY closed_at, id`},
	{file: "conferencia/pagamentos-em-aberto.csv", what: "As cobranças que ainda não viraram dinheiro.", query: `
		SELECT payment_id AS pagamento, source_id AS fonte, status AS situacao,
			replace(round(amount_minor::numeric ` + value + ` AS valor, currency AS moeda, reference AS referencia,
			description AS descricao, method AS meio, to_char(created_at` + stamp + ` AS criado_em,
			to_char(due_at, 'YYYY-MM-DD') AS vence_em
		FROM tract.reconciliation_open_payments WHERE owner_id = $1 ORDER BY created_at, source_id, payment_id`},

	{file: "livro/livros.csv", what: "Os livros da sua empresa.", query: `
		SELECT ledger_id AS livro, name AS nome, meta_data AS dados, to_char(created_at` + stamp + ` AS criado_em
		FROM tract.ledgers WHERE owner_id = $1 ORDER BY created_at, ledger_id`},
	{file: "livro/saldos.csv", what: "Os saldos, na menor unidade da moeda: em reais, centavos.", query: `
		SELECT balance_id AS saldo,
			CASE WHEN starts_with(indicator, '@' || owner_id || ':') THEN '@' || substr(indicator, length(owner_id) + 3) ELSE indicator END AS nome, ledger_id AS livro, identity_id AS pessoa, currency AS moeda,
			balance::text AS valor_em_centavos, credit_balance::text AS entradas_em_centavos, debit_balance::text AS saidas_em_centavos,
			inflight_balance::text AS reservado_em_centavos, meta_data AS dados, to_char(created_at` + stamp + ` AS criado_em
		FROM tract.balances WHERE owner_id = $1 ORDER BY created_at, balance_id`},
	{file: "livro/pessoas.csv", what: "As pessoas e empresas cadastradas no livro.", query: `
		SELECT identity_id AS pessoa, identity_type AS tipo, first_name AS nome, last_name AS sobrenome, other_names AS outros_nomes,
			organization_name AS empresa, category AS categoria, to_char(dob, 'YYYY-MM-DD') AS nascimento, gender AS genero,
			nationality AS nacionalidade, email_address AS email, phone_number AS telefone, street AS endereco, city AS cidade,
			state AS estado, post_code AS cep, country AS pais, meta_data AS dados, to_char(created_at` + stamp + ` AS criada_em
		FROM tract.identity WHERE owner_id = $1 ORDER BY created_at, identity_id`},
	{file: "livro/transacoes.csv", what: "Todas as transações do livro.", query: `
		SELECT transaction_id AS transacao, parent_transaction AS parte_de, source AS origem, destination AS destino,
			replace(round(precise_amount::numeric ` + value + ` AS valor, currency AS moeda, status AS situacao,
			CASE WHEN starts_with(reference, owner_id || ':') THEN substr(reference, length(owner_id) + 2) ELSE reference END AS referencia,
			description AS descricao, to_char(effective_date` + stamp + ` AS vale_em,
			meta_data AS dados, hash AS resumo, to_char(created_at` + stamp + ` AS criada_em
		FROM tract.transactions WHERE owner_id = $1 ORDER BY created_at, transaction_id`},

	{file: "conta/pessoas-com-acesso.csv", what: "Quem entra na conta e com qual papel.", query: `
		SELECT user_id AS pessoa, name AS nome, email, role AS papel, to_char(second_factor_at` + stamp + ` AS segundo_fator_desde,
			to_char(disabled_at` + stamp + ` AS desativada_em, to_char(created_at` + stamp + ` AS criada_em
		FROM tract.console_users WHERE owner_id = $1 ORDER BY created_at, user_id`},
	{file: "conta/atividade.csv", what: "Quem fez o quê, até onde o seu plano guarda.", sinceActivity: true, query: `
		SELECT to_char(at` + stamp + ` AS quando, action AS acao, actor_kind AS quem_e, actor_name AS quem, target_id AS sobre,
			target_name AS sobre_nome, details AS detalhes, client_ip AS endereco_de_rede
		FROM tract.audit_events WHERE owner_id = $1 AND at >= $2 ORDER BY event_id`},
	{file: "conta/uso.csv", what: "As linhas de extrato usadas em cada mês.", query: `
		SELECT period AS mes, lines AS linhas FROM tract.billing_usage WHERE owner_id = $1 ORDER BY period`},
	{file: "conta/empresa.csv", what: "Os dados de cobrança da empresa.", query: `
		SELECT company AS empresa, country AS pais, tax_id AS documento, phone AS telefone, segment AS ramo, customers AS clientes
		FROM tract.billing_profiles WHERE owner_id = $1`},
}

// leftOut are the tables of an account that the file does not bring, and why.
var leftOut = map[string]string{
	"api_keys":                      "secrets; the names and dates are in the activity",
	"console_sso":                   "a secret of the company's provider",
	"console_sso_identities":        "how somebody signs in, and not data of the account",
	"console_sso_logins":            "a sign-in that is under way",
	"console_devices":               "the address of a phone, which belongs to the person",
	"reconciliation_webhook_events": "which deliveries of a provider were already handled",
	"billing_recurrences":           "the charges of the plan, kept by who charges them",
	"billing_subscriptions":         "the state of the plan, shown in the console",
	"account_webhooks":              "secrets; the addresses are in the console",
	"accounts":                      "not offered to the accounts of the hosted service",
}
