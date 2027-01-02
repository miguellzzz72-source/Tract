package reconciliation

// Local reconciliation: run the same matcher and exception detector without a
// database, Redis or HTTP server.
//
// The premise is a two-minute first try: `tract reconcile extrato.csv ledger.csv`
// takes two files and writes an HTML report, and nothing else is installed. It is
// not a toy version of the module. It is the same pure-domain engine the server
// uses — Match, DetectExceptions, OrphansInPeriod, periodOf — fed from parsed
// files instead of a Store. That is deliberate: a second implementation would be
// a second place for the amount convention, the score and the finding rules to
// drift, and the two would eventually disagree about whether money reconciled.
//
// Everything here is deterministic. Ids are sequential, findings are sorted by
// the engine, and the same two files always produce the same report.

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"
)

// LocalInput is everything the local engine needs: the two parsed sides plus
// the rows each side rejected while parsing.
type LocalInput struct {
	StatementName   string
	LedgerName      string
	Statement       []*Record
	Ledger          []*Record
	StatementErrors []error
	LedgerErrors    []error
	StatementNote   string
	LedgerNote      string
	Options         LocalOptions
}

// LocalOptions bounds and configures a local match. Zero values take the same
// defaults the server uses.
type LocalOptions struct {
	Currency  string
	Precision int
	Tolerance *big.Int
	// ToleranceBps is a proportional tolerance in basis points of the record
	// amount, added to Tolerance; zero disables it. See MatchConfig.ToleranceBps.
	ToleranceBps int
	Window       time.Duration
	MinScore     int
	AutoScore    int
	AllowGroups  bool
	// RequireReference keeps for review what only the amount and the day tie together.
	RequireReference bool
	MaxGroupSize     int
	Now              time.Time
	// Language is the language of the report, and Dates the order of a date with slashes.
	Language Language
	Dates    DateOrder
	// Contract, when set, also checks fees and payout terms after matching.
	Contract *Contract
}

func (o LocalOptions) withDefaults() LocalOptions {
	o.Currency = strings.ToUpper(strings.TrimSpace(o.Currency))
	if o.Currency == "" {
		o.Currency = "BRL"
	}
	if o.Precision <= 0 {
		o.Precision = 100
	}
	if o.Tolerance == nil {
		o.Tolerance = new(big.Int)
	} else {
		o.Tolerance = new(big.Int).Abs(o.Tolerance)
	}
	if o.ToleranceBps < 0 {
		o.ToleranceBps = -o.ToleranceBps
	}
	if o.ToleranceBps > 10000 {
		o.ToleranceBps = 10000
	}
	if o.Window <= 0 {
		o.Window = DefaultWindow
	}
	if o.MinScore <= 0 {
		o.MinScore = DefaultMinScore
	}
	if o.AutoScore <= 0 {
		o.AutoScore = DefaultAutoScore
	}
	if o.AutoScore < o.MinScore {
		o.AutoScore = o.MinScore
	}
	if o.MaxGroupSize <= 0 {
		o.MaxGroupSize = DefaultMaxGroup
	}
	if o.Now.IsZero() {
		o.Now = time.Now().UTC()
	}
	return o
}

// LocalSide summarizes one input file in the report.
type LocalSide struct {
	File     string `json:"file,omitempty"`
	Records  int    `json:"records"`
	Rejected int    `json:"rejected"`
	Total    string `json:"total"`
	// Note says what was left out of the amounts, when the file itself tells.
	Note string `json:"note,omitempty"`
}

// LocalPeriod is the span of whole days the statement covers.
type LocalPeriod struct {
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

// LocalConfigReport records the knobs used, so a report can be reproduced.
type LocalConfigReport struct {
	// Language is absent for Portuguese.
	Language  Language `json:"language,omitempty"`
	Currency  string   `json:"currency"`
	Precision int      `json:"precision"`
	Tolerance string   `json:"tolerance"`
	// TolerancePercent is the proportional part, in percentage points with two
	// decimals ("4.00" for 400 bps). "0.00" means proportional tolerance is off.
	TolerancePercent string `json:"tolerance_percent"`
	Window           string `json:"window"`
	MinScore         int    `json:"min_score"`
	AutoScore        int    `json:"auto_score"`
	AllowGroups      bool   `json:"allow_groups"`
	MaxGroupSize     int    `json:"max_group_size"`
}

// LocalStats is the headline arithmetic of one local run.
type LocalStats struct {
	StatementLines    int `json:"statement_lines"`
	LedgerEntries     int `json:"ledger_entries"`
	Matched           int `json:"matched"`
	Review            int `json:"review"`
	Ambiguous         int `json:"ambiguous"`
	Unmatched         int `json:"unmatched"`
	Orphans           int `json:"orphans"`
	Findings          int `json:"findings"`
	FindingsHigh      int `json:"findings_high"`
	FindingsMedium    int `json:"findings_medium"`
	FindingsLow       int `json:"findings_low"`
	RejectedStatement int `json:"rejected_statement"`
	RejectedLedger    int `json:"rejected_ledger"`
}

// LocalLine is one statement line as the report shows it.
type LocalLine struct {
	ID          string    `json:"id"`
	ExternalID  string    `json:"external_id,omitempty"`
	Reference   string    `json:"reference,omitempty"`
	Description string    `json:"description,omitempty"`
	OccurredAt  time.Time `json:"occurred_at"`
	Amount      string    `json:"amount"`
	Currency    string    `json:"currency"`
}

// LocalEntry is one ledger entry as the report shows it.
type LocalEntry struct {
	ID          string    `json:"id"`
	ExternalID  string    `json:"external_id,omitempty"`
	Reference   string    `json:"reference,omitempty"`
	Description string    `json:"description,omitempty"`
	OccurredAt  time.Time `json:"occurred_at"`
	Amount      string    `json:"amount"`
	Currency    string    `json:"currency"`
}

// LocalSignal is one piece of evidence behind a pair, with a pt-BR label.
type LocalSignal struct {
	Name   string `json:"name"`
	Label  string `json:"label"`
	Points int    `json:"points"`
	Detail string `json:"detail"`
}

// LocalAlternative is another free ledger entry that scored within one point
// of an ambiguous pair. The reviewer gets every tied option, not just the one
// the matcher happened to order first.
type LocalAlternative struct {
	Ledger     LocalEntry `json:"ledger"`
	Score      int        `json:"score"`
	AmountDiff string     `json:"amount_diff"`
	TimeDiff   string     `json:"time_diff"`
}

// LocalPair is a proposed statement-to-ledger relationship.
type LocalPair struct {
	Statement    LocalLine          `json:"statement"`
	Ledger       []LocalEntry       `json:"ledger"`
	Score        int                `json:"score"`
	Status       string             `json:"status"`
	StatusLabel  string             `json:"status_label"`
	Signals      []LocalSignal      `json:"signals"`
	Alternatives []LocalAlternative `json:"alternatives,omitempty"`
	AmountDiff   string             `json:"amount_diff"`
	TimeDiff     string             `json:"time_diff"`
	Grouped      bool               `json:"grouped,omitempty"`
}

// LocalFinding is one divergence that needs a human.
type LocalFinding struct {
	ID            string    `json:"id"`
	Kind          string    `json:"kind"`
	KindLabel     string    `json:"kind_label"`
	Severity      string    `json:"severity"`
	SeverityLabel string    `json:"severity_label"`
	RecordID      string    `json:"record_id,omitempty"`
	ExternalID    string    `json:"external_id,omitempty"`
	InternalIDs   []string  `json:"internal_ids,omitempty"`
	Amount        string    `json:"amount"`
	Currency      string    `json:"currency"`
	OccurredAt    time.Time `json:"occurred_at"`
	Explanation   string    `json:"explanation"`
	Suggestion    string    `json:"suggestion"`
}

// RejectedRow is one row a parser could not read, kept visible in the report.
type RejectedRow struct {
	Side    string `json:"side"`
	Message string `json:"message"`
}

// LocalReport is the whole local outcome, ready for HTML or JSON.
type LocalReport struct {
	GeneratedAt time.Time         `json:"generated_at"`
	Statement   LocalSide         `json:"statement"`
	Ledger      LocalSide         `json:"ledger"`
	Period      LocalPeriod       `json:"period"`
	Config      LocalConfigReport `json:"config"`
	Stats       LocalStats        `json:"stats"`
	// Cases groups the findings by what went wrong; CaseTotals is the money in them.
	Cases      []LocalCase      `json:"cases"`
	CaseTotals []LocalCaseTotal `json:"case_totals"`
	Findings   []LocalFinding   `json:"findings"`
	Pairs      []LocalPair      `json:"pairs"`
	Orphans    []LocalEntry     `json:"orphans"`
	Rejected   []RejectedRow    `json:"rejected"`
	Contract   *ContractReport  `json:"contract,omitempty"`
}

// ReconcileLocal runs the pure-domain matcher and exception detector over two
// parsed files. It never touches a Store.
func ReconcileLocal(in LocalInput) (*LocalReport, error) {
	opts := in.Options.withDefaults()
	precision := opts.Precision
	now := opts.Now.UTC()
	l := opts.Language

	statement, err := prepareLocalRecords(in.Statement, "stmt", precision, opts.Currency)
	if err != nil {
		return nil, fmt.Errorf("statement: %w", err)
	}
	if len(statement) == 0 {
		return nil, fmt.Errorf("%w: statement has no usable records", ErrInvalidSource)
	}

	ledger, err := prepareLocalRecords(in.Ledger, "led", precision, opts.Currency)
	if err != nil {
		return nil, fmt.Errorf("ledger: %w", err)
	}

	statementByID := make(map[string]*Record, len(statement))
	for _, rec := range statement {
		statementByID[rec.ID] = rec
	}
	ledgerByID := make(map[string]*Record, len(ledger))
	candidates := make([]*Candidate, 0, len(ledger))
	for _, rec := range ledger {
		ledgerByID[rec.ID] = rec
		candidates = append(candidates, &Candidate{
			ID:          rec.ID,
			Amount:      rec.Amount,
			Currency:    rec.Currency,
			LedgerID:    rec.LedgerID,
			OccurredAt:  rec.OccurredAt,
			Reference:   rec.Reference,
			Description: rec.Description,
		})
	}

	result := Match(statement, candidates, MatchConfig{
		LedgerID:     DefaultLedgerID,
		Tolerance:    opts.Tolerance,
		ToleranceBps: opts.ToleranceBps,
		Window:       opts.Window,
		MinScore:     opts.MinScore,
		AutoScore:    opts.AutoScore,
		AllowGroups:  opts.AllowGroups,
		MaxGroupSize: opts.MaxGroupSize,

		RequireReference: opts.RequireReference,
	})

	periodFrom, periodTo := periodOf(statement)
	orphanCandidates := OrphansInPeriod(candidates, result.Consumed, periodFrom, periodTo)

	source := &Source{
		ID:        "local_statement",
		Name:      "Extrato local",
		Kind:      KindFile,
		Currency:  opts.Currency,
		Precision: precision,
		Active:    true,
	}
	run := &Run{
		ID:           "run_local",
		SourceID:     source.ID,
		Status:       RunCompleted,
		RecordCount:  len(statement),
		CandidateCnt: len(candidates),
		CreatedAt:    now,
	}

	exceptions := DetectExceptions(ExceptionInput{
		Run:       run,
		Source:    source,
		Records:   statement,
		Pairs:     result.Pairs,
		Unmatched: result.Unmatched,
		Orphans:   orphanCandidates,
		Now:       now,
	})
	for i, exc := range exceptions {
		// DetectExceptions generates random identifiers; a local report has to be
		// reproducible, so the identifier is its position in the deterministic
		// finding list.
		exc.ID = fmt.Sprintf("exc_%04d", i+1)
		exc.RunID = run.ID
		exc.CreatedAt = now
	}

	report := &LocalReport{
		GeneratedAt: now,
		Statement: LocalSide{
			File:     strings.TrimSpace(in.StatementName),
			Records:  len(statement),
			Rejected: len(in.StatementErrors),
			Total:    FormatAmount(sumRecordAmounts(statement), precision),
			Note:     in.StatementNote,
		},
		Ledger: LocalSide{
			File:     strings.TrimSpace(in.LedgerName),
			Records:  len(ledger),
			Rejected: len(in.LedgerErrors),
			Total:    FormatAmount(sumRecordAmounts(ledger), precision),
			Note:     in.LedgerNote,
		},
		Config: LocalConfigReport{
			Language:         opts.Language,
			Currency:         opts.Currency,
			Precision:        precision,
			Tolerance:        FormatAmount(opts.Tolerance, precision),
			TolerancePercent: FormatAmount(big.NewInt(int64(opts.ToleranceBps)), 100),
			Window:           opts.Window.String(),
			MinScore:         opts.MinScore,
			AutoScore:        opts.AutoScore,
			AllowGroups:      opts.AllowGroups,
			MaxGroupSize:     opts.MaxGroupSize,
		},
		Findings: make([]LocalFinding, 0, len(exceptions)),
		Pairs:    make([]LocalPair, 0, len(result.Pairs)),
		Orphans:  make([]LocalEntry, 0, len(orphanCandidates)),
		Rejected: make([]RejectedRow, 0, len(in.StatementErrors)+len(in.LedgerErrors)),
	}
	if !periodFrom.IsZero() {
		report.Period.From = calendarDate(periodFrom)
		report.Period.To = calendarDate(periodTo)
	}

	for _, exc := range exceptions {
		currency := source.Currency
		if rec := statementByID[exc.RecordID]; rec != nil {
			currency = rec.Currency
		} else if len(exc.InternalIDs) > 0 {
			if entry := ledgerByID[exc.InternalIDs[0]]; entry != nil {
				currency = entry.Currency
			}
		}
		var entry *Record
		if len(exc.InternalIDs) > 0 {
			entry = ledgerByID[exc.InternalIDs[0]]
		}
		report.Findings = append(report.Findings, LocalFinding{
			ID:            exc.ID,
			Kind:          exc.Kind,
			KindLabel:     l.T(LocalKindLabel(exc.Kind)),
			Severity:      exc.Severity,
			SeverityLabel: l.T(LocalSeverityLabel(exc.Severity)),
			RecordID:      exc.RecordID,
			ExternalID:    exc.ExternalID,
			InternalIDs:   append([]string(nil), exc.InternalIDs...),
			Amount:        FormatAmount(exc.Amount, precision),
			Currency:      currency,
			OccurredAt:    exc.OccurredAt.UTC(),
			Explanation:   localExplanation(l, exc, statementByID[exc.RecordID], entry, precision),
			Suggestion:    l.T(localSuggestion(exc.Kind)),
		})
	}

	for _, pair := range result.Pairs {
		rec := statementByID[pair.ExternalID]
		if rec == nil {
			continue
		}
		entry := LocalPair{
			Statement:   localLine(rec, precision),
			Ledger:      make([]LocalEntry, 0, len(pair.InternalIDs)),
			Score:       pair.Score,
			Status:      pair.Status,
			StatusLabel: l.T(localPairStatusLabel(pair.Status)),
			Signals:     make([]LocalSignal, 0, len(pair.Signals)),
			AmountDiff:  FormatAmount(pair.AmountDiff, precision),
			TimeDiff:    pair.TimeDiff.String(),
			Grouped:     pair.Grouped,
		}
		for _, id := range pair.InternalIDs {
			if cand := ledgerByID[id]; cand != nil {
				entry.Ledger = append(entry.Ledger, localEntry(cand, precision))
			}
		}
		for _, sig := range pair.Signals {
			entry.Signals = append(entry.Signals, LocalSignal{
				Name:   sig.Name,
				Label:  l.T(LocalSignalLabel(sig.Name)),
				Points: sig.Points,
				Detail: localSignalDetail(l, sig),
			})
		}
		for _, alt := range pair.Alternatives {
			cand := ledgerByID[alt.InternalID]
			if cand == nil {
				continue
			}
			entry.Alternatives = append(entry.Alternatives, LocalAlternative{
				Ledger:     localEntry(cand, precision),
				Score:      alt.Score,
				AmountDiff: FormatAmount(alt.AmountDiff, precision),
				TimeDiff:   alt.TimeDiff.String(),
			})
		}
		report.Pairs = append(report.Pairs, entry)
	}

	for _, cand := range orphanCandidates {
		if rec := ledgerByID[cand.ID]; rec != nil {
			report.Orphans = append(report.Orphans, localEntry(rec, precision))
		}
	}

	for _, err := range in.StatementErrors {
		report.Rejected = append(report.Rejected, RejectedRow{Side: "statement", Message: err.Error()})
	}
	for _, err := range in.LedgerErrors {
		report.Rejected = append(report.Rejected, RejectedRow{Side: "ledger", Message: err.Error()})
	}

	counts := Tally(result.Pairs)
	stats := LocalStats{
		StatementLines:    len(statement),
		LedgerEntries:     len(ledger),
		Matched:           counts.Matched,
		Review:            counts.Review,
		Ambiguous:         counts.Ambiguous,
		Unmatched:         len(result.Unmatched),
		Orphans:           len(report.Orphans),
		Findings:          len(report.Findings),
		RejectedStatement: len(in.StatementErrors),
		RejectedLedger:    len(in.LedgerErrors),
	}
	for _, finding := range report.Findings {
		switch finding.Severity {
		case SeverityHigh:
			stats.FindingsHigh++
		case SeverityMedium:
			stats.FindingsMedium++
		case SeverityLow:
			stats.FindingsLow++
		}
	}
	report.Stats = stats
	report.Cases, report.CaseTotals = buildCases(statement, ledger, result.Pairs, exceptions, precision, l)
	if opts.Contract != nil {
		report.Contract = checkContract(opts.Contract, statement, ledgerByID, result.Pairs, precision, opts.Currency, sourceQuality{
			statementRejected: len(in.StatementErrors) > 0,
			ledgerRejected:    len(in.LedgerErrors) > 0,
			statementTimed:    carriesTimes(in.Statement),
			ledgerTimed:       carriesTimes(in.Ledger),
		})
	}
	return report, nil
}

// prepareLocalRecords clones records, assigns deterministic ids and brings every
// amount to the run's precision.
func prepareLocalRecords(records []*Record, prefix string, precision int, defaultCurrency string) ([]*Record, error) {
	out := make([]*Record, 0, len(records))
	for i, rec := range records {
		if rec == nil || rec.Amount == nil {
			return nil, fmt.Errorf("%w: record %d has no amount", ErrInvalidSource, i+1)
		}
		clone := rec.clone()
		clone.ID = fmt.Sprintf("%s_%06d", prefix, len(out)+1)
		if clone.Precision <= 0 {
			clone.Precision = precision
		}
		if clone.Precision != precision {
			normalized, ok := NormalizeMinor(clone.Amount, clone.Precision, precision)
			if !ok {
				return nil, fmt.Errorf("%w: record %d at precision %d cannot be expressed at precision %d",
					ErrPrecisionMismatch, i+1, clone.Precision, precision)
			}
			clone.Amount = normalized
			clone.Precision = precision
		}
		clone.Currency = strings.ToUpper(strings.TrimSpace(clone.Currency))
		if clone.Currency == "" {
			clone.Currency = defaultCurrency
		}
		if clone.LedgerID == "" {
			clone.LedgerID = DefaultLedgerID
		}
		if strings.TrimSpace(clone.ExternalID) == "" {
			clone.ExternalID = DeriveExternalID(clone.Reference, clone.Amount, clone.OccurredAt, clone.Description)
		}
		clone.OccurredAt = clone.OccurredAt.UTC()
		out = append(out, clone)
	}
	return out, nil
}

func sumRecordAmounts(records []*Record) *big.Int {
	total := new(big.Int)
	for _, rec := range records {
		if rec != nil && rec.Amount != nil {
			total.Add(total, rec.Amount)
		}
	}
	return total
}

func localLine(rec *Record, precision int) LocalLine {
	return LocalLine{
		ID:          rec.ID,
		ExternalID:  rec.ExternalID,
		Reference:   rec.Reference,
		Description: rec.Description,
		OccurredAt:  rec.OccurredAt.UTC(),
		Amount:      FormatAmount(rec.Amount, precision),
		Currency:    rec.Currency,
	}
}

func localEntry(rec *Record, precision int) LocalEntry {
	return LocalEntry{
		ID:          rec.ID,
		ExternalID:  rec.ExternalID,
		Reference:   rec.Reference,
		Description: rec.Description,
		OccurredAt:  rec.OccurredAt.UTC(),
		Amount:      FormatAmount(rec.Amount, precision),
		Currency:    rec.Currency,
	}
}

// brNumber turns "1250.00" into "1.250,00". The matcher builds its detail in the canonical
// form, and a sentence that says "de 150.00 em 2026-11-15" inside a Brazilian report looks
// assembled from two different products.
func brNumber(s string) string { return Portuguese.number(s) }

// signalDetailRules are compiled once. Rebuilding them inside
// localSignalDetail compiled nine regexes per signal, which dominated a real
// month's report far more than the matching itself.
var signalDetailRules = []struct {
	re     *regexp.Regexp
	render func(groups []string) string
}{
	{regexp.MustCompile(`^amount (.+) matches exactly$`), func(g []string) string {
		return "valor " + brNumber(g[1]) + " confere exatamente"
	}},
	{regexp.MustCompile(`^amount differs by (.+), within the (.+) tolerance$`), func(g []string) string {
		return "valor difere em " + brNumber(g[1]) + ", dentro da tolerância de " + brNumber(g[2])
	}},
	{regexp.MustCompile(`^reference "(.+)" matches$`), func(g []string) string {
		return `referência "` + g[1] + `" confere`
	}},
	{regexp.MustCompile(`^reference "(.+)" is contained in "(.+)"$`), func(g []string) string {
		return `referência "` + g[1] + `" está contida em "` + g[2] + `"`
	}},
	{regexp.MustCompile(`^reference "(.+)" matches all (\d+) transactions$`), func(g []string) string {
		return `referência "` + g[1] + `" confere em todos os ` + g[2] + ` lançamentos`
	}},
	{regexp.MustCompile(`^reference "(.+)" is contained in all (\d+) transactions$`), func(g []string) string {
		return `referência "` + g[1] + `" está contida em todos os ` + g[2] + ` lançamentos`
	}},
	{regexp.MustCompile(`^(.+) apart$`), func(g []string) string {
		return g[1] + " de diferença"
	}},
	{regexp.MustCompile(`^shares (.+)$`), func(g []string) string {
		return "termos em comum: " + g[1]
	}},
	{regexp.MustCompile(`^the only line and the only entry of this amount in these days$`), func([]string) string {
		return "não há outro desse valor nesses dias, de nenhum lado"
	}},
	{regexp.MustCompile(`^(\d+) lines and (\d+) entries of this amount in these days, one for each$`), func(g []string) string {
		return "são " + g[1] + " desse valor nesses dias de cada lado, um para cada"
	}},
	{regexp.MustCompile(`^another free candidate scored (\d+), within (\d+) point\(s\)$`), func(g []string) string {
		return "outro candidato livre pontuou " + g[1] + ", a " + g[2] + " ponto(s)"
	}},
	{regexp.MustCompile(`^(\d+) transactions sum to (.+), matching (.+) within (.+)$`), func(g []string) string {
		return g[1] + " lançamentos somam " + brNumber(g[2]) + ", conferindo com " + brNumber(g[3]) + " dentro de " + brNumber(g[4])
	}},
	{regexp.MustCompile(`^(\d+) transactions grouped; (\d+) point\(s\) deducted because a sum of (\d+) is easier to hit by chance$`), func(g []string) string {
		return g[1] + " lançamentos agrupados; " + g[2] + " ponto(s) descontado(s) porque uma soma de " + g[3] + " é mais fácil de acertar por acaso"
	}},
	{regexp.MustCompile(`^(\d+) transactions grouped; no penalty because every member carries the reference$`), func(g []string) string {
		return g[1] + " lançamentos agrupados; sem desconto porque todos carregam a referência"
	}},
}

// localSignalDetail rewrites the matcher's English signal detail in the
// report's language. It matches the few sentence shapes the matcher emits and
// falls back to the original when a new shape appears, so a wording change
// degrades to English instead of dropping the evidence.
func localSignalDetail(l Language, sig Signal) string {
	if l == English {
		return sig.Detail
	}
	for _, r := range signalDetailRules {
		if m := r.re.FindStringSubmatch(sig.Detail); m != nil {
			return r.render(m)
		}
	}
	return sig.Detail
}

// localExplanation writes the finding in the report's language. The API keeps
// its English explanation — that is the documented contract — and this is the
// presentation layer for the local HTML report, read by a Brazilian operator.
// It is rebuilt from the structured fields instead of translated from the
// English string, so a change to the API wording cannot leave a half-English
// sentence in the report.
func localExplanation(l Language, exc *Exception, stmt, entry *Record, precision int) string {
	ref := "—"
	if stmt != nil {
		ref = displayRef(stmt)
	} else if entry != nil {
		ref = displayRef(entry)
	}
	amount := l.number(FormatAmount(exc.Amount, precision))
	date := l.day(exc.OccurredAt)

	switch exc.Kind {
	case ExcMissingInLedger:
		return fmt.Sprintf(l.T("a linha %s de %s em %s não tem lançamento no livro dentro da janela de casamento"), ref, amount, date)
	case ExcAmbiguousMatch:
		return fmt.Sprintf(l.T("a linha %s de %s casa igualmente bem com mais de um lançamento; o matcher escolheu %s mas não consegue justificar"), ref, amount, firstID(exc.InternalIDs))
	case ExcAmountMismatch:
		stmtAmount, ledgerAmount := "—", "—"
		if stmt != nil {
			stmtAmount = l.number(FormatAmount(stmt.Amount, precision))
		}
		if entry != nil {
			ledgerAmount = l.number(FormatAmount(entry.Amount, precision))
		}
		return fmt.Sprintf(l.T("a linha %s difere do lançamento %s em %s (extrato %s, livro %s)"), ref, firstID(exc.InternalIDs), amount, stmtAmount, ledgerAmount)
	case ExcDateMismatch:
		gap := "—"
		if stmt != nil && entry != nil {
			gap = humanDuration(absDuration(stmt.OccurredAt.Sub(entry.OccurredAt)))
		}
		return fmt.Sprintf(l.T("a linha %s está a %s do lançamento %s"), ref, gap, firstID(exc.InternalIDs))
	case ExcOrphanInLedger:
		return fmt.Sprintf(l.T("o lançamento %s de %s em %s não tem linha no extrato"), ref, amount, date)
	}
	return exc.Explanation
}

// localSuggestion is the "what to do next" line in the report's language.
func localSuggestion(kind string) string {
	switch kind {
	case ExcMissingInLedger:
		return "lance o registro que falta, ou amplie a janela se a data do livro estiver fora dela"
	case ExcAmbiguousMatch:
		return "confirme qual lançamento é o correto, ou rejeite o par e case manualmente"
	case ExcAmountMismatch:
		return "se a diferença for taxa, lance-a; se for liquidação parcial, case o restante separadamente"
	case ExcDateMismatch:
		return "confirme que é a mesma transação e não duas linhas que compartilham um valor"
	case ExcOrphanInLedger:
		return "confirme se pertence a esta conta e período; se pertencer, o extrato está incompleto"
	}
	return ""
}

func firstID(ids []string) string {
	if len(ids) == 0 {
		return "—"
	}
	return ids[0]
}

// LocalKindLabel names a finding kind in the report's language.
func LocalKindLabel(kind string) string {
	switch kind {
	case ExcMissingInLedger:
		return "Sem lançamento no livro"
	case ExcOrphanInLedger:
		return "Lançamento sem extrato"
	case ExcAmbiguousMatch:
		return "Correspondência ambígua"
	case ExcAmountMismatch:
		return "Diferença de valor"
	case ExcDateMismatch:
		return "Diferença de data"
	default:
		return kind
	}
}

// LocalSeverityLabel names a severity in the report's language.
func LocalSeverityLabel(severity string) string {
	switch severity {
	case SeverityHigh:
		return "alta"
	case SeverityMedium:
		return "média"
	case SeverityLow:
		return "baixa"
	default:
		return severity
	}
}

func localPairStatusLabel(status string) string {
	switch status {
	case PairMatched:
		return "Conciliado"
	case PairReview:
		return "Revisar"
	case PairAmbiguous:
		return "Ambíguo"
	default:
		return status
	}
}

// LocalSignalLabel names a matcher signal in the report's language.
func LocalSignalLabel(name string) string {
	switch name {
	case SignalReference:
		return "Referência"
	case SignalAmount:
		return "Valor"
	case SignalDate:
		return "Data"
	case SignalDescription:
		return "Descrição"
	case SignalGroup:
		return "Agrupamento"
	case SignalOnly:
		return "Sem outro igual"
	case SignalAmbiguity:
		return "Ambiguidade"
	default:
		return name
	}
}
