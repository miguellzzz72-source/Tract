package assistant

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/internal/mcpkit"
)

// What the API answers, as far as the tools use it.
type (
	source struct {
		ID       string `json:"source_id"`
		Name     string `json:"name"`
		Kind     string `json:"kind"`
		Currency string `json:"currency"`
	}
	run struct {
		ID         string     `json:"run_id"`
		SourceID   string     `json:"source_id"`
		IngestID   string     `json:"ingest_id"`
		Status     string     `json:"status"`
		Lines      int        `json:"record_count"`
		Matched    int        `json:"matched"`
		Review     int        `json:"review"`
		Ambiguous  int        `json:"ambiguous"`
		Unmatched  int        `json:"unmatched"`
		CreatedAt  time.Time  `json:"created_at"`
		FinishedAt *time.Time `json:"finished_at"`
	}
	total struct {
		Label    string `json:"label"`
		Amount   string `json:"amount"`
		Currency string `json:"currency"`
		Cases    int    `json:"cases"`
	}
	caseSummary struct {
		Open       int     `json:"open"`
		Decided    int     `json:"decided"`
		Explained  int     `json:"explained"`
		Totals     []total `json:"totals"`
		Offsetting bool    `json:"offsetting"`
	}
	row struct {
		ExternalID  string    `json:"external_id"`
		Reference   string    `json:"reference"`
		Description string    `json:"description"`
		OccurredAt  time.Time `json:"occurred_at"`
		Amount      string    `json:"amount"`
		Currency    string    `json:"currency"`
	}
	finding struct {
		ID             string `json:"case_id"`
		Status         string `json:"status"`
		Severity       string `json:"severity"`
		Title          string `json:"title"`
		Explanation    string `json:"explanation"`
		Suggestion     string `json:"suggestion"`
		Statement      []row  `json:"statement"`
		StatementCount int    `json:"statement_count"`
		Ledger         []row  `json:"ledger"`
		LedgerCount    int    `json:"ledger_count"`
		Unrecorded     string `json:"unrecorded"`
		Unconfirmed    string `json:"unconfirmed"`
		Currency       string `json:"currency"`
		Causes         []struct {
			Certainty   string `json:"certainty"`
			Title       string `json:"title"`
			Explanation string `json:"explanation"`
			Suggestion  string `json:"suggestion"`
			Statement   []row  `json:"statement"`
			Ledger      []row  `json:"ledger"`
		} `json:"causes"`
		Decision *struct {
			Resolution string    `json:"resolution"`
			ResolvedBy string    `json:"resolved_by"`
			ResolvedAt time.Time `json:"resolved_at"`
		} `json:"decision"`
	}
)

const (
	// runsRead is how many reconciliations one question may open, and runsListed among how
	// many it looks for them.
	runsRead, runsListed = 24, 500
	casesRead            = 200
	day                  = "2006-01-02"
)

func (r run) at() time.Time {
	if r.FinishedAt != nil {
		return *r.FinishedAt
	}
	return r.CreatedAt
}

func (r reader) sources(ctx context.Context) ([]source, error) {
	var list []source
	return list, r.read(ctx, "/reconciliation/sources", values("limit", "200"), &list)
}

// chosen narrows the sources to the one somebody named, by its name or its identifier.
func chosen(all []source, asked string) ([]source, error) {
	asked = strings.TrimSpace(asked)
	if asked == "" {
		return all, nil
	}
	var close, names []source
	for _, s := range all {
		switch {
		case s.ID == asked, strings.EqualFold(s.Name, asked):
			names = append(names, s)
		case strings.Contains(strings.ToLower(s.Name), strings.ToLower(asked)):
			close = append(close, s)
		}
	}
	if len(names) > 0 {
		return names, nil
	}
	if len(close) > 0 {
		return close, nil
	}
	var have []string
	for _, s := range all {
		have = append(have, s.Name)
	}
	if len(have) == 0 {
		return nil, errors.New("esta conta ainda não tem nenhuma fonte cadastrada")
	}
	return nil, fmt.Errorf("nenhuma fonte se chama %q; as desta conta são: %s", asked, strings.Join(have, ", "))
}

// standing are the reconciliations that say how things are now, the newest first: the last one
// of each statement. A line comes in one statement only, so what was left open in January is
// still there after February's is sent. A reconciliation of the whole source covers the ones
// before it.
func standing(runs []run, sources []source) []run {
	type key struct{ source, ingest string }
	seen, whole := map[key]bool{}, map[string]bool{}
	var out []run
	for _, r := range runs {
		at := key{r.SourceID, r.IngestID}
		if whole[r.SourceID] || seen[at] || !slices.ContainsFunc(sources, func(s source) bool { return s.ID == r.SourceID }) {
			continue
		}
		seen[at] = true
		whole[r.SourceID] = r.IngestID == ""
		out = append(out, r)
	}
	return out
}

func (r reader) runs(ctx context.Context) ([]run, error) {
	var list []run
	return list, r.read(ctx, "/reconciliation/runs", values("status", "completed", "limit", strconv.Itoa(runsListed)), &list)
}

type none struct{}

type checked struct {
	RunID      string  `json:"conciliacao_id"`
	At         string  `json:"conferida_em"`
	Lines      int     `json:"linhas_do_extrato"`
	Matched    int     `json:"linhas_com_par"`
	Review     int     `json:"pares_para_revisar"`
	Open       int     `json:"divergencias_abertas"`
	Decided    int     `json:"divergencias_decididas"`
	Explained  int     `json:"abertas_com_a_causa_encontrada"`
	Money      []total `json:"dinheiro_em_aberto,omitempty"`
	Offsetting bool    `json:"saldo_bate_mas_o_dinheiro_nao,omitempty"`
}

type standingLine struct {
	Source   string    `json:"fonte"`
	SourceID string    `json:"fonte_id"`
	Open     int       `json:"divergencias_abertas"`
	Checks   []checked `json:"conferencias"`
	Note     string    `json:"observacao,omitempty"`
}

func (t tools) addReconciliation() {
	add(t, "resumo_da_conciliacao", "Resumo da conciliação",
		"Como está cada fonte (conta do banco ou meio de pagamento): as conferências de cada extrato enviado, da mais nova para a mais antiga, com quantas linhas acharam par, quantas divergências estão abertas e quanto dinheiro está nelas. Traz também o último fechamento. Comece por aqui.",
		func(ctx context.Context, api reader, _ none) (any, error) { return api.summary(ctx) })

	add(t, "listar_divergencias", "O que não bateu",
		"As divergências, uma por uma: o que aconteceu, as linhas do extrato e do controle da empresa, o valor e o que fazer. Sem período, traz as de todos os extratos enviados. Com período, só as que têm linha naqueles dias. Traz as abertas, a não ser que peçam outra situação.",
		func(ctx context.Context, api reader, in findingsIn) (any, error) { return api.findings(ctx, in) })

	add(t, "listar_conciliacoes", "Conferências feitas",
		"As conferências já feitas, da mais nova para a mais antiga, com quantas linhas acharam par em cada uma.",
		func(ctx context.Context, api reader, in listIn) (any, error) {
			return api.list(ctx, "/reconciliation/runs", in, 20)
		})

	add(t, "pares_para_revisar", "Pares para revisar",
		"Os pares de uma conferência que o Tract achou parecidos e deixou para uma pessoa confirmar, com os sinais que pesaram em cada um.",
		func(ctx context.Context, api reader, in pairsIn) (any, error) {
			id, err := mcpkit.Segment("conciliacao_id", in.RunID)
			if err != nil {
				return nil, err
			}
			query, err := pageOf(in.Limit, in.Page, 20)
			if err != nil {
				return nil, err
			}
			query.Set("status", "review")
			return api.raw(ctx, "/reconciliation/runs/"+id+"/pairs", query)
		})

	add(t, "listar_fechamentos", "Fechamentos assinados",
		"Os períodos que alguém fechou: os totais dos dois lados, a diferença, o que ficou aberto e quem assinou.",
		func(ctx context.Context, api reader, in listIn) (any, error) {
			return api.list(ctx, "/reconciliation/closes", in, 12)
		})
}

func (r reader) summary(ctx context.Context) (any, error) {
	sources, err := r.sources(ctx)
	if err != nil {
		return nil, err
	}
	runs, err := r.runs(ctx)
	if err != nil {
		return nil, err
	}
	now := standing(runs, sources)
	lines := make([]standingLine, 0, len(sources))
	for _, s := range sources {
		lines = append(lines, standingLine{Source: s.Name, SourceID: s.ID, Checks: []checked{}, Note: "Ainda não foi conferida."})
	}
	for i, one := range now {
		line := &lines[slices.IndexFunc(lines, func(l standingLine) bool { return l.SourceID == one.SourceID })]
		if i >= runsRead {
			line.Note = "Há conferências mais antigas que não estão aqui. Use listar_divergencias com o nome desta fonte."
			continue
		}
		var cases caseSummary
		if err := r.read(ctx, "/reconciliation/runs/"+one.ID+"/cases/summary", nil, &cases); err != nil {
			return nil, err
		}
		line.Note = ""
		line.Open += cases.Open
		line.Checks = append(line.Checks, checked{RunID: one.ID, At: one.at().Format(time.RFC3339), Lines: one.Lines, Matched: one.Matched,
			Review: one.Review + one.Ambiguous, Open: cases.Open, Decided: cases.Decided, Explained: cases.Explained, Money: cases.Totals, Offsetting: cases.Offsetting})
	}
	var closes []map[string]any
	if err := r.read(ctx, "/reconciliation/closes", values("limit", "1"), &closes); err != nil {
		return nil, err
	}
	out := map[string]any{"fontes": lines}
	if len(sources) == 0 {
		out["observacao"] = "Esta conta ainda não tem nenhuma fonte cadastrada, então não há o que conferir."
	}
	if len(closes) > 0 {
		last := closes[0]
		out["ultimo_fechamento"] = map[string]any{"de": last["period_start"], "ate": last["period_end"], "assinado_por": last["closed_by"],
			"diferenca": last["difference"], "sobra": last["residual"], "moeda": last["currency"], "bateu": last["balanced"]}
	}
	return out, nil
}

type findingsIn struct {
	Source string `json:"fonte,omitempty" jsonschema:"nome ou identificador de uma fonte; vazio olha todas"`
	RunID  string `json:"conciliacao_id,omitempty" jsonschema:"só as divergências desta conferência"`
	From   string `json:"de,omitempty" jsonschema:"primeiro dia, como 2027-01-01"`
	To     string `json:"ate,omitempty" jsonschema:"último dia, incluído, como 2027-01-31"`
	Status string `json:"situacao,omitempty" jsonschema:"abertas (o padrão), decididas ou todas"`
	Limit  int    `json:"limite,omitempty" jsonschema:"quantas trazer, de 1 a 100; 30 quando não disser"`
}

type side struct {
	When        string `json:"data"`
	Amount      string `json:"valor"`
	Currency    string `json:"moeda"`
	Description string `json:"descricao,omitempty"`
	Reference   string `json:"referencia,omitempty"`
	ExternalID  string `json:"identificador,omitempty"`
}

type divergence struct {
	ID          string `json:"divergencia_id"`
	RunID       string `json:"conciliacao_id"`
	Source      string `json:"fonte"`
	Status      string `json:"situacao"`
	Severity    string `json:"gravidade"`
	Title       string `json:"titulo"`
	Explanation string `json:"explicacao"`
	Suggestion  string `json:"o_que_fazer,omitempty"`
	// The money only one side has.
	Unrecorded  string `json:"so_no_extrato,omitempty"`
	Unconfirmed string `json:"so_no_controle,omitempty"`
	Currency    string `json:"moeda"`
	Statement   []side `json:"linhas_do_extrato,omitempty"`
	Ledger      []side `json:"linhas_do_controle,omitempty"`
	MoreRows    string `json:"mais_linhas,omitempty"`
	// Causes were worked out from the rows. Nothing here is a guess of the assistant.
	Causes   []cause `json:"causas,omitempty"`
	Decision string  `json:"decisao,omitempty"`
}

type cause struct {
	Certainty   string `json:"certeza"`
	Title       string `json:"causa"`
	Explanation string `json:"explicacao"`
	Suggestion  string `json:"o_que_fazer"`
	Statement   []side `json:"linhas_do_extrato_que_provam,omitempty"`
	Ledger      []side `json:"linhas_do_controle_que_provam,omitempty"`
}

var severities = map[string]string{"high": "alta", "medium": "média", "low": "baixa"}

func sides(rows []row) []side {
	out := make([]side, 0, len(rows))
	for _, r := range rows {
		out = append(out, side{When: r.OccurredAt.Format(day), Amount: r.Amount, Currency: r.Currency,
			Description: r.Description, Reference: r.Reference, ExternalID: r.ExternalID})
	}
	return out
}

// period reads the days somebody asked for. Statement rows carry the day of the bank.
func period(from, to string) (func(finding) bool, error) {
	for name, raw := range map[string]string{"de": from, "ate": to} {
		if _, err := time.Parse(day, raw); raw != "" && err != nil {
			return nil, fmt.Errorf("%s precisa ser uma data como 2027-01-31", name)
		}
	}
	if from != "" && to != "" && from > to {
		return nil, errors.New("a data de vem depois da data ate")
	}
	return func(f finding) bool {
		return slices.ContainsFunc(append(slices.Clone(f.Statement), f.Ledger...), func(r row) bool {
			at := r.OccurredAt.Format(day)
			return (from == "" || at >= from) && (to == "" || at <= to)
		})
	}, nil
}

func (r reader) findings(ctx context.Context, in findingsIn) (any, error) {
	status, known := map[string]string{"": "open", "abertas": "open", "decididas": "decided", "todas": ""}[strings.ToLower(strings.TrimSpace(in.Status))]
	if !known {
		return nil, errors.New("situacao precisa ser abertas, decididas ou todas")
	}
	from, to := strings.TrimSpace(in.From), strings.TrimSpace(in.To)
	inside, err := period(from, to)
	if err != nil {
		return nil, err
	}
	sources, err := r.sources(ctx)
	if err != nil {
		return nil, err
	}
	if sources, err = chosen(sources, in.Source); err != nil {
		return nil, err
	}
	dated := from != "" || to != ""
	var runs []run
	if in.RunID != "" {
		id, err := mcpkit.Segment("conciliacao_id", in.RunID)
		if err != nil {
			return nil, err
		}
		var one run
		if err := r.read(ctx, "/reconciliation/runs/"+id, nil, &one); err != nil {
			return nil, err
		}
		runs = []run{one}
	} else {
		if runs, err = r.runs(ctx); err != nil {
			return nil, err
		}
		runs = standing(runs, sources)
	}

	limit := mcpkit.ClampLimit(in.Limit, 30)
	found, cut, notes := []divergence{}, false, []string{}
	if len(runs) > runsRead {
		notes = append(notes, fmt.Sprintf("Só as %d conferências mais novas foram abertas. Peça uma fonte por vez para ver as outras.", runsRead))
		runs = runs[:runsRead]
	}
	for _, run := range runs {
		var list []finding
		if err := r.read(ctx, "/reconciliation/runs/"+url.PathEscape(run.ID)+"/cases", values("status", status, "limit", strconv.Itoa(casesRead)), &list); err != nil {
			return nil, err
		}
		cut = cut || len(list) == casesRead
		name := run.SourceID
		if at := slices.IndexFunc(sources, func(s source) bool { return s.ID == run.SourceID }); at >= 0 {
			name = sources[at].Name
		}
		for _, f := range list {
			if dated && !inside(f) {
				continue
			}
			if len(found) == limit {
				cut = true
				break
			}
			found = append(found, divergenceOf(f, run.ID, name))
		}
	}
	if cut {
		notes = append(notes, "A lista veio cortada. Há mais divergências do que as mostradas: peça um período menor, uma fonte só ou um limite maior.")
	}
	if len(runs) == 0 {
		notes = append(notes, "Nenhuma conferência foi feita ainda. Isso não quer dizer que está tudo certo.")
	} else if len(found) == 0 && dated {
		notes = append(notes, "Nenhuma divergência tem linha nesses dias. Confira em listar_conciliacoes se o extrato do período já foi enviado.")
	}
	return map[string]any{"conferencias_olhadas": len(runs), "divergencias": found, "observacoes": notes}, nil
}

func divergenceOf(f finding, runID, name string) divergence {
	d := divergence{ID: f.ID, RunID: runID, Source: name, Status: map[string]string{"open": "aberta", "decided": "decidida"}[f.Status],
		Severity: severities[f.Severity], Title: f.Title, Explanation: f.Explanation, Suggestion: f.Suggestion,
		Unrecorded: f.Unrecorded, Unconfirmed: f.Unconfirmed, Currency: f.Currency, Statement: sides(f.Statement), Ledger: sides(f.Ledger)}
	if f.StatementCount > len(f.Statement) || f.LedgerCount > len(f.Ledger) {
		d.MoreRows = fmt.Sprintf("São %d linhas no extrato e %d no controle. Aqui estão as primeiras.", f.StatementCount, f.LedgerCount)
	}
	for _, c := range f.Causes {
		d.Causes = append(d.Causes, cause{Certainty: map[string]string{"proved": "provada", "likely": "provável"}[c.Certainty],
			Title: c.Title, Explanation: c.Explanation, Suggestion: c.Suggestion, Statement: sides(c.Statement), Ledger: sides(c.Ledger)})
	}
	if f.Decision != nil {
		d.Decision = fmt.Sprintf("%s, por %s em %s", f.Decision.Resolution, f.Decision.ResolvedBy, f.Decision.ResolvedAt.Format(day))
	}
	return d
}

type pairsIn struct {
	RunID string `json:"conciliacao_id" jsonschema:"a conferência, como veio no resumo"`
	Limit int    `json:"limite,omitempty" jsonschema:"quantos trazer, de 1 a 100"`
	Page  int    `json:"pagina,omitempty" jsonschema:"a página, começando em 1"`
}

type listIn struct {
	Source string `json:"fonte,omitempty" jsonschema:"nome ou identificador de uma fonte; vazio traz todas"`
	Limit  int    `json:"limite,omitempty" jsonschema:"quantas trazer, de 1 a 100"`
	Page   int    `json:"pagina,omitempty" jsonschema:"a página, começando em 1"`
}

func pageOf(limit, page, fallback int) (url.Values, error) {
	if limit < 0 || page < 0 {
		return nil, errors.New("limite e pagina começam em 1")
	}
	limit = mcpkit.ClampLimit(limit, fallback)
	return mcpkit.Page(limit, max(page-1, 0)*limit, fallback)
}

func (r reader) raw(ctx context.Context, path string, query url.Values) (any, error) {
	var out any
	return out, r.read(ctx, path, query, &out)
}

// sourceID finds the one source a name stands for.
func (r reader) sourceID(ctx context.Context, asked string) (string, error) {
	if strings.TrimSpace(asked) == "" {
		return "", nil
	}
	all, err := r.sources(ctx)
	if err != nil {
		return "", err
	}
	named, err := chosen(all, asked)
	if err != nil {
		return "", err
	}
	if len(named) > 1 {
		return "", fmt.Errorf("mais de uma fonte combina com %q; use o identificador de uma delas", asked)
	}
	return named[0].ID, nil
}

func (r reader) list(ctx context.Context, path string, in listIn, fallback int) (any, error) {
	query, err := pageOf(in.Limit, in.Page, fallback)
	if err != nil {
		return nil, err
	}
	id, err := r.sourceID(ctx, in.Source)
	if err != nil {
		return nil, err
	}
	if id != "" {
		query.Set("source_id", id)
	}
	return r.raw(ctx, path, query)
}
