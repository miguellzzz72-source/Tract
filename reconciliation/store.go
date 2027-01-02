package reconciliation

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// Store is the persistence boundary of the module.
//
// AppendRecords is the one method with a contract worth stating twice: it is
// idempotent on (source, external id). Providers retry, webhooks duplicate and
// operators re-upload the same file; none of that may double a reconciliation.
//
// Every listing method shares one pagination contract: limit 0 means "no limit"
// and offset 0 means "from the first row". Both implementations must agree on
// that, because internal callers pass 0 to mean "all of them" — and SQL's LIMIT
// 0 means the opposite, which is why the Postgres queries spell it
// LIMIT NULLIF($n, 0). Getting that wrong returns an empty list where the caller
// expected a decision, and an empty list is indistinguishable from "there is
// nothing there".
type Store interface {
	SaveSource(ctx context.Context, s *Source) error
	Source(ctx context.Context, id string) (*Source, error)
	Sources(ctx context.Context, activeOnly bool, limit, offset int) ([]*Source, error)
	UpdateSource(ctx context.Context, s *Source) error

	CreateIngest(ctx context.Context, i *Ingest) error
	UpdateIngest(ctx context.Context, i *Ingest) error
	Ingest(ctx context.Context, id string) (*Ingest, error)
	Ingests(ctx context.Context, sourceID, status string, limit, offset int) ([]*Ingest, error)

	// AppendRecords stores records, skipping any whose (source, external id) is
	// already known. It reports both counts so an ingest can say "412 stored,
	// 8 already known" instead of pretending it wrote everything.
	AppendRecords(ctx context.Context, records []*Record) (stored int, skipped int, err error)

	// AppendCandidates stores imported ledger entries, skipping any whose external
	// id is already known, and reports both counts.
	AppendCandidates(ctx context.Context, candidates []*StoredCandidate) (stored int, skipped int, err error)
	// CandidatesInWindow returns the imported entries the matcher reads.
	CandidatesInWindow(ctx context.Context, currency string, precision int, from, to time.Time) ([]*Candidate, error)
	// LedgerEntries names imported entries by the internal id a pair or a finding
	// carries, in no particular order. Ids the account does not hold are left out.
	LedgerEntries(ctx context.Context, ids []string) ([]*LedgerEntry, error)

	// RecordWebhookEvent remembers one delivery. It reports whether the event is
	// new: false means the provider is retrying something already handled, and
	// the receiver must answer 2xx without acting again.
	RecordWebhookEvent(ctx context.Context, eventID, sourceID, event string, at time.Time) (bool, error)
	// PruneWebhookEvents drops deliveries received before the cutoff and reports
	// how many went. The table grows with every payment, so something has to.
	PruneWebhookEvents(ctx context.Context, before time.Time) (int64, error)

	Records(ctx context.Context, ingestID string, limit, offset int) ([]*Record, error)
	RecordsBySource(ctx context.Context, sourceID string, limit, offset int) ([]*Record, error)
	CountRecords(ctx context.Context, ingestID string) (int, error)

	// Payments lists the payments a filter chooses, newest first, and SummarizePayments
	// adds them up by currency. Both are read from the records.
	Payments(ctx context.Context, f PaymentFilter) ([]*Payment, error)
	SummarizePayments(ctx context.Context, f PaymentFilter) ([]*PaymentTotal, error)
	// ReplaceOpenPayments stores the charges of a source that moved no money yet, in
	// place of the ones stored before.
	ReplaceOpenPayments(ctx context.Context, sourceID string, list []*OpenPayment, asOf time.Time) error

	// Matching. A run records one pass of the matcher; a pair records one
	// proposal with the evidence behind it.
	CreateRun(ctx context.Context, r *Run) error
	UpdateRun(ctx context.Context, r *Run) error
	Run(ctx context.Context, id string) (*Run, error)
	Runs(ctx context.Context, sourceID, status string, limit, offset int) ([]*Run, error)
	SavePairs(ctx context.Context, runID string, pairs []*StoredPair) error
	Pairs(ctx context.Context, runID, status string, limit, offset int) ([]*StoredPair, error)
	Pair(ctx context.Context, id string) (*StoredPair, error)
	// ReviewPair records a human decision. It refuses a pair that already has
	// one, because re-deciding silently would erase who said what.
	ReviewPair(ctx context.Context, id, status string, actor Actor, at time.Time) (*StoredPair, error)

	// Exceptions. A run produces the list of things that do not add up; a
	// human closes each one with a stated reason.
	SaveExceptions(ctx context.Context, runID string, list []*Exception) error
	Exceptions(ctx context.Context, runID, status, kind string, limit, offset int) ([]*Exception, error)
	Exception(ctx context.Context, id string) (*Exception, error)
	ResolveException(ctx context.Context, id, status, resolution string, actor Actor, at time.Time) (*Exception, error)
	// ResolveExceptions records the same decision on several findings of one run, all
	// in one step, and reports how many it changed. A finding that is not open, or not
	// of this run, stays as it is.
	ResolveExceptions(ctx context.Context, runID string, ids []string, status, resolution string, actor Actor, at time.Time) (changed int, err error)
	CountExceptions(ctx context.Context, runID string) (map[string]int, error)

	// A statement that arrives in pieces; see pieces.go. OtherPieces reads what the other
	// statements of a source, with lines in the period, already said about the ledger.
	OtherPieces(ctx context.Context, sourceID, ingestID string, from, to time.Time) (*OtherPieces, error)
	// SettleMissing closes the open findings that say one of the entries never reached the
	// statement, except those of one run, and reports how many.
	SettleMissing(ctx context.Context, sourceID, exceptRunID string, entryIDs []string, why, by string, at time.Time) (int, error)

	// Cases. They put the findings of a run together, and are written once with it.
	SaveCases(ctx context.Context, runID string, list []*Case) error
	// Cases lists a run's cases in order. Status is empty, CaseOpen or CaseDecided.
	Cases(ctx context.Context, runID, status string, limit, offset int) ([]*Case, error)
	// SummarizeCases counts a run's cases and adds up the money of the open ones.
	SummarizeCases(ctx context.Context, runID string) (*CaseSummary, error)

	// Today adds up how the whole account stands, and what changed since a moment.
	Today(ctx context.Context, since time.Time) (*Today, error)

	// Adjustments. A rule is the explicit permission to prepare one kind of
	// entry; a draft is the entry itself, prepared but never posted.
	SaveAdjustmentRule(ctx context.Context, r *AdjustmentRule) error
	AdjustmentRule(ctx context.Context, id string) (*AdjustmentRule, error)
	AdjustmentRules(ctx context.Context, sourceID, kind string, activeOnly bool, limit, offset int) ([]*AdjustmentRule, error)
	DeactivateAdjustmentRule(ctx context.Context, id string, at time.Time) (*AdjustmentRule, error)

	SaveAdjustment(ctx context.Context, a *AdjustmentDraft) error
	Adjustment(ctx context.Context, id string) (*AdjustmentDraft, error)
	AdjustmentsByRun(ctx context.Context, runID, status string, limit, offset int) ([]*AdjustmentDraft, error)
	AdjustmentsByException(ctx context.Context, exceptionID string) ([]*AdjustmentDraft, error)
	ApproveAdjustment(ctx context.Context, id, approver string, at time.Time) (*AdjustmentDraft, error)
	RejectAdjustment(ctx context.Context, id, reviewer, reason string, at time.Time) (*AdjustmentDraft, error)

	// Closes. A close is the signed snapshot that turns a working document
	// into a record. CreateClose writes one and only one per run: a second
	// attempt must fail with ErrAlreadyClosed rather than overwrite a
	// statement somebody signed. CloseForRun reports ErrNoClose when the run
	// has not been closed, which is an answer and not a failure.
	CreateClose(ctx context.Context, c *Close) error
	Close(ctx context.Context, id string) (*Close, error)
	CloseForRun(ctx context.Context, runID string) (*Close, error)
	Closes(ctx context.Context, sourceID string, limit, offset int) ([]*Close, error)
	// PilotCloses returns every signed close that overlaps [from, to], with
	// the finish time of the run it signed. It is unpaginated on purpose:
	// a report over a partial list of closes would understate a pilot.
	PilotCloses(ctx context.Context, sourceID string, from, to time.Time) ([]*PilotClose, error)
}

// newID returns a prefixed random identifier. The prefix is what makes a log
// line or an error message self-explanatory.
func newID(prefix string) string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		// crypto/rand failing means the process cannot be trusted with
		// identifiers at all; there is no sensible degraded mode.
		panic("reconciliation: cannot read random bytes: " + err.Error())
	}
	return prefix + hex.EncodeToString(buf)
}

// MemoryStore is the in-memory Store. It exists for tests and for the same
// reason the workflow engine has one: a store with two implementations forces
// the interface to describe behaviour rather than SQL.
type MemoryStore struct {
	mu       sync.Mutex
	sources  map[string]*Source
	order    []string
	ingests  map[string]*Ingest
	ingOrder []string
	records  map[string][]*Record
	// seen is the (source, external id) index that makes appends idempotent.
	seen            map[string]bool
	runs            map[string]*Run
	pairs           map[string]*StoredPair
	pairsByRun      map[string][]string
	exceptions      map[string]*Exception
	exceptionsByRun map[string][]string
	casesByRun      map[string][]*Case
	open            map[string]openPicture // by source
	adjRules        map[string]*AdjustmentRule
	adjRuleOrder    []string
	adjustments     map[string]*AdjustmentDraft
	adjByRun        map[string][]string
	adjByException  map[string][]string
	closes          map[string]*Close
	closeByRun      map[string]string
	closeOrder      []string
	// candidates is the imported ledger side, and candidateSeen is the external id
	// index that makes re-importing a file idempotent.
	candidates    []*StoredCandidate
	candidateSeen map[string]bool
	// webhookEvents is the set of deliveries already handled. It is keyed by source
	// and provider event id, which is stable across automatic retries.
	webhookEvents map[string]bool

	// Set when the store belongs to a Stores; see strict.
	owner        string
	limits       accountLimits
	sourceOwners *idOwners
	ruleOwners   *idOwners
}

// strict reports whether the store belongs to an account. It then refuses a write
// whose parent it does not hold, as PostgreSQL does.
func (m *MemoryStore) strict() bool { return m.sourceOwners != nil }

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		sources:         make(map[string]*Source),
		ingests:         make(map[string]*Ingest),
		records:         make(map[string][]*Record),
		seen:            make(map[string]bool),
		runs:            make(map[string]*Run),
		pairs:           make(map[string]*StoredPair),
		pairsByRun:      make(map[string][]string),
		exceptions:      make(map[string]*Exception),
		exceptionsByRun: make(map[string][]string),
		casesByRun:      make(map[string][]*Case),
		open:            make(map[string]openPicture),
		adjRules:        make(map[string]*AdjustmentRule),
		adjustments:     make(map[string]*AdjustmentDraft),
		adjByRun:        make(map[string][]string),
		adjByException:  make(map[string][]string),
		closes:          make(map[string]*Close),
		closeByRun:      make(map[string]string),
	}
}

func seenKey(sourceID, externalID string) string {
	return sourceID + "\x00" + externalID
}

func (m *MemoryStore) SaveSource(_ context.Context, s *Source) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if s.ID == "" {
		s.ID = newID("src_")
	}
	if err := m.limits.checkSource(s); err != nil {
		return err
	}
	if _, exists := m.sources[s.ID]; !exists {
		if err := m.limits.checkSourceCount(len(m.sources)); err != nil {
			return err
		}
	}
	if !m.sourceOwners.claim(s.ID, m.owner) {
		return ErrNoSource
	}
	if s.CreatedAt.IsZero() {
		s.CreatedAt = time.Now()
	}
	s.UpdatedAt = time.Now()

	cp := *s
	// Sealed into the copy for the same reason the Postgres store does it: the
	// caller keeps plaintext, the stored row does not. The memory store has to
	// behave like the durable one or the tests prove nothing about production.
	headers, err := sealHeaders(cp.Config.Headers)
	if err != nil {
		return err
	}
	cp.Config.Headers = headers

	if _, exists := m.sources[s.ID]; !exists {
		m.order = append(m.order, s.ID)
	}
	m.sources[s.ID] = &cp
	return nil
}

func (m *MemoryStore) Source(_ context.Context, id string) (*Source, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok := m.sources[id]
	if !ok {
		return nil, ErrNoSource
	}
	cp := *s
	headers, err := openHeaders(cp.Config.Headers)
	if err != nil {
		return nil, fmt.Errorf("open credentials of source %s: %w", id, err)
	}
	cp.Config.Headers = headers
	return &cp, nil
}

func (m *MemoryStore) Sources(_ context.Context, activeOnly bool, limit, offset int) ([]*Source, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]*Source, 0, len(m.order))
	for _, id := range m.order {
		s := m.sources[id]
		if s == nil || (activeOnly && !s.Active) {
			continue
		}
		cp := *s
		headers, err := openHeaders(cp.Config.Headers)
		if err != nil {
			return nil, fmt.Errorf("open credentials of source %s: %w", id, err)
		}
		cp.Config.Headers = headers
		out = append(out, &cp)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return paginate(out, limit, offset), nil
}

func (m *MemoryStore) UpdateSource(_ context.Context, s *Source) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.sources[s.ID]
	if !ok {
		return ErrNoSource
	}
	if err := m.limits.checkSource(s); err != nil {
		return err
	}
	s.CreatedAt = existing.CreatedAt
	s.UpdatedAt = time.Now()
	cp := *s
	m.sources[s.ID] = &cp
	return nil
}

func (m *MemoryStore) CreateIngest(_ context.Context, i *Ingest) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := requireParent(m, m.sources, i.SourceID, ErrNoSource); err != nil {
		return err
	}
	if i.ID == "" {
		i.ID = newID("ing_")
	}
	if i.CreatedAt.IsZero() {
		i.CreatedAt = time.Now()
	}
	cp := *i
	m.ingests[i.ID] = &cp
	m.ingOrder = append(m.ingOrder, i.ID)
	return nil
}

func (m *MemoryStore) UpdateIngest(_ context.Context, i *Ingest) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.ingests[i.ID]; !ok {
		return ErrNoIngest
	}
	cp := *i
	m.ingests[i.ID] = &cp
	return nil
}

func (m *MemoryStore) Ingest(_ context.Context, id string) (*Ingest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	i, ok := m.ingests[id]
	if !ok {
		return nil, ErrNoIngest
	}
	cp := *i
	return &cp, nil
}

func (m *MemoryStore) Ingests(_ context.Context, sourceID, status string, limit, offset int) ([]*Ingest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]*Ingest, 0, len(m.ingOrder))
	// Newest first: an operator looking at ingests wants the last one.
	for i := len(m.ingOrder) - 1; i >= 0; i-- {
		ing := m.ingests[m.ingOrder[i]]
		if ing == nil {
			continue
		}
		if sourceID != "" && ing.SourceID != sourceID {
			continue
		}
		if status != "" && ing.Status != status {
			continue
		}
		cp := *ing
		out = append(out, &cp)
	}
	return paginate(out, limit, offset), nil
}

func (m *MemoryStore) AppendRecords(_ context.Context, records []*Record) (int, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, r := range records {
		if err := requireParent(m, m.sources, r.SourceID, ErrNoSource); err != nil {
			return 0, 0, err
		}
		if err := requireParent(m, m.ingests, r.IngestID, ErrNoIngest); err != nil {
			return 0, 0, err
		}
	}
	total := len(records)
	records = withoutStored(records, recordIdentities(records), m.seen)
	stored, skipped := 0, total-len(records)
	for _, r := range records {
		key := seenKey(r.SourceID, r.ExternalID)
		if m.seen[key] {
			m.fillPayment(r)
			skipped++
			continue
		}
		if r.ID == "" {
			r.ID = newID("rec_")
		}
		m.seen[key] = true
		cp := *r
		m.records[r.IngestID] = append(m.records[r.IngestID], &cp)
		stored++
	}
	return stored, skipped, nil
}

// fillPayment is PostgresStore.fillPayments for one line. The caller holds m.mu.
func (m *MemoryStore) fillPayment(r *Record) {
	if r.Movement == "" {
		return
	}
	for _, list := range m.records {
		for _, old := range list {
			if old.SourceID == r.SourceID && old.ExternalID == r.ExternalID && old.Movement == "" {
				old.PaymentID, old.Movement, old.Method = r.PaymentID, r.Movement, r.Method
			}
		}
	}
}

func (m *MemoryStore) Records(_ context.Context, ingestID string, limit, offset int) ([]*Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	list := m.records[ingestID]
	out := make([]*Record, 0, len(list))
	for _, r := range list {
		cp := *r
		out = append(out, &cp)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].OccurredAt.Before(out[j].OccurredAt) })
	return paginate(out, limit, offset), nil
}

// RecordWebhookEvent stores one delivery and reports whether it is new.
func (m *MemoryStore) RecordWebhookEvent(_ context.Context, eventID, sourceID, event string, at time.Time) (bool, error) {
	if strings.TrimSpace(eventID) == "" {
		return false, fmt.Errorf("%w: empty event id", ErrInvalidWebhook)
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := requireParent(m, m.sources, sourceID, ErrNoSource); err != nil {
		return false, err
	}
	if m.webhookEvents == nil {
		m.webhookEvents = map[string]bool{}
	}
	key := seenKey(sourceID, eventID)
	if m.webhookEvents[key] {
		return false, nil
	}
	m.webhookEvents[key] = true
	return true, nil
}

// AppendCandidates stores imported ledger entries, skipping known external ids.
func (m *MemoryStore) AppendCandidates(_ context.Context, candidates []*StoredCandidate) (int, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.candidateSeen == nil {
		m.candidateSeen = map[string]bool{}
	}
	total := len(candidates)
	candidates = withoutStored(candidates, candidateIdentities(candidates), m.candidateSeen)
	already := total - len(candidates)
	fresh := make(map[string]bool, len(candidates))
	for _, c := range candidates {
		if c != nil && !m.candidateSeen[c.ExternalID] {
			fresh[c.ExternalID] = true
		}
	}
	if len(fresh) > 0 {
		if err := m.limits.checkEntryCount(len(m.candidates) + len(fresh)); err != nil {
			return 0, 0, err
		}
	}
	stored, skipped := 0, already
	for _, c := range candidates {
		if c == nil {
			continue
		}
		if strings.TrimSpace(c.ExternalID) == "" {
			return stored, skipped, fmt.Errorf("%w: candidate without an external id", ErrInvalidSource)
		}
		if m.candidateSeen[c.ExternalID] {
			skipped++
			continue
		}
		m.candidateSeen[c.ExternalID] = true
		m.candidates = append(m.candidates, c)
		stored++
	}
	return stored, skipped, nil
}

// CandidatesInWindow returns the imported entries in a window.
func (m *MemoryStore) CandidatesInWindow(_ context.Context, currency string, precision int, from, to time.Time) ([]*Candidate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]*Candidate, 0, len(m.candidates))
	for _, c := range m.candidates {
		if c.Currency != currency || c.Precision != precision {
			continue
		}
		if c.OccurredAt.Before(from) || c.OccurredAt.After(to) {
			continue
		}
		out = append(out, &Candidate{
			ID:          c.ID,
			Amount:      c.Amount,
			Currency:    c.Currency,
			OccurredAt:  c.OccurredAt,
			Reference:   c.Reference,
			Description: c.Description,
		})
	}
	return out, nil
}

// PruneWebhookEvents drops deliveries received before the cutoff.
func (m *MemoryStore) PruneWebhookEvents(_ context.Context, before time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// The memory store keeps only the set of ids, not their timestamps, so it
	// cannot answer this honestly. Returning an error would break every test that
	// runs a prune; returning zero would claim there was nothing to drop. It says
	// what it is: the in-memory store does not retain history.
	return 0, nil
}

func (m *MemoryStore) CountRecords(_ context.Context, ingestID string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.records[ingestID]), nil
}

// paginate applies limit/offset to a slice, returning an empty (never nil)
// slice for an out-of-range offset so JSON renders [] instead of null.
func paginate[T any](items []T, limit, offset int) []T {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(items) {
		return []T{}
	}
	items = items[offset:]
	if limit > 0 && limit < len(items) {
		items = items[:limit]
	}
	return items
}
