package main

import (
	"context"
	"errors"
	"io"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// statementDay is when every payment in these tests happened.
var statementDay = time.Date(2026, 9, 29, 14, 32, 10, 0, time.UTC)

// statementProvider answers each token with one 100,00 payment, and refuses "broken".
func statementProvider() *reconciliation.HTTPProvider {
	return &reconciliation.HTTPProvider{Client: &http.Client{Transport: roundTrip(func(r *http.Request) *http.Response {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		status, body := http.StatusOK, `{"data":[{"id":"tran_`+token+`","currency":"BRL",
			"createdAt":"2026-09-29T14:32:10Z","checkoutId":"DOC-1","movements":[
			{"amount":10000,"balanceEffect":"credit"}]}],"success":true,"pagination":{"hasMore":false,"next":null}}`
		if token == "broken" {
			status, body = http.StatusUnauthorized, `{}`
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}
	})}}
}

type roundTrip func(*http.Request) *http.Response

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

type spyNotifier struct{ sources []string }

func (s *spyNotifier) Notify(_ context.Context, n *reconciliation.Notice) error {
	s.sources = append(s.sources, n.SourceID)
	return nil
}

// spyOperatorLedger stands for Tract's own ledger. Only the default account may read it.
type spyOperatorLedger struct{ calls int }

func (s *spyOperatorLedger) Candidates(context.Context, string, int, time.Time, time.Time) ([]*reconciliation.Candidate, error) {
	s.calls++
	return []*reconciliation.Candidate{{ID: "txn_operator", Amount: big.NewInt(10000), Currency: "BRL",
		OccurredAt: statementDay, Reference: "DOC-1"}}, nil
}

func savePullSource(t *testing.T, stores reconciliation.Stores, owner, token string) string {
	t.Helper()
	src := &reconciliation.Source{
		ID: "src_" + owner, Name: "extrato " + owner, Kind: reconciliation.KindAbacatePay,
		Currency: "BRL", Precision: 100, Active: true,
		Config: reconciliation.SourceConfig{Headers: map[string]string{"Authorization": "Bearer " + token}},
	}
	require.NoError(t, stores.For(owner).SaveSource(t.Context(), src))
	return src.ID
}

// importEntry puts the entry that explains the payment in an account's own book.
func importEntry(t *testing.T, stores reconciliation.Stores, owner string) string {
	t.Helper()
	id := "cand_" + owner
	stored, _, err := stores.For(owner).AppendCandidates(t.Context(), []*reconciliation.StoredCandidate{{
		ID: id, ExternalID: "PED-1", Amount: big.NewInt(10000), Currency: "BRL", Precision: 100,
		OccurredAt: statementDay, Reference: "DOC-1",
	}})
	require.NoError(t, err)
	require.Equal(t, 1, stored)
	return id
}

// matchedWith lists the ledger entries the runs of an account paired.
func matchedWith(t *testing.T, stores reconciliation.Stores, owner string) []string {
	t.Helper()
	runs, err := stores.For(owner).Runs(t.Context(), "", "", 0, 0)
	require.NoError(t, err)
	out := []string{}
	for _, run := range runs {
		pairs, err := stores.For(owner).Pairs(t.Context(), run.ID, "", 0, 0)
		require.NoError(t, err)
		for _, p := range pairs {
			out = append(out, p.InternalIDs...)
		}
	}
	return out
}

func TestPullAllAccounts(t *testing.T) {
	stores := reconciliation.NewMemoryStores()
	ledger := &spyOperatorLedger{}
	savePullSource(t, stores, "acct_a", "broken")
	savePullSource(t, stores, "acct_b", "tok_b")
	savePullSource(t, stores, "acct_c", "tok_c")
	savePullSource(t, stores, reconciliation.DefaultOwner, "tok_operator")
	importEntry(t, stores, "acct_a")
	candB := importEntry(t, stores, "acct_b")
	candC := importEntry(t, stores, "acct_c")

	report, err := pullAllAccounts(t.Context(), stores, reconPullDeps{HTTP: statementProvider(), Ledger: ledger}, nil)
	require.NoError(t, err)

	assert.Equal(t, 4, report.Attempted)
	assert.Equal(t, 3, report.Pulled)
	assert.Equal(t, []string{"src_acct_a"}, report.FailedSources(), "one account's failure must not stop the others")
	assert.Empty(t, matchedWith(t, stores, "acct_a"))
	assert.Equal(t, []string{candB}, matchedWith(t, stores, "acct_b"))
	assert.Equal(t, []string{candC}, matchedWith(t, stores, "acct_c"))
	assert.Equal(t, []string{"txn_operator"}, matchedWith(t, stores, reconciliation.DefaultOwner))
	assert.Equal(t, 1, ledger.calls, "only the operator's source reads the ledger")
}

// brokenOwner is a Stores where one account cannot even list its sources.
type brokenOwner struct {
	reconciliation.Stores
	owner string
}

type brokenStore struct{ reconciliation.Store }

func (brokenStore) Sources(context.Context, bool, int, int) ([]*reconciliation.Source, error) {
	return nil, errors.New("credential cannot be opened")
}

func (b brokenOwner) For(owner string) reconciliation.Store {
	if owner == b.owner {
		return brokenStore{b.Stores.For(owner)}
	}
	return b.Stores.For(owner)
}

func TestPullAllAccountsSurvivesAnUnreadableAccount(t *testing.T) {
	stores := reconciliation.NewMemoryStores()
	savePullSource(t, stores, "acct_a", "tok_a")
	savePullSource(t, stores, "acct_b", "tok_b")
	deps := reconPullDeps{HTTP: statementProvider(), Ledger: &spyOperatorLedger{}}

	// An error makes the queue run the whole task again. An account must not be able
	// to cause that for everybody, so it is reported and skipped.
	report, err := pullAllAccounts(t.Context(), brokenOwner{stores, "acct_a"}, deps, nil)
	require.NoError(t, err)
	assert.Equal(t, 1, report.Pulled)
	require.Len(t, report.Failed, 1)
	assert.Equal(t, "acct_a", report.Failed[0].Name)

	// The operator's own store failing is what it was before: an error to retry.
	report, err = pullAllAccounts(t.Context(), brokenOwner{stores, reconciliation.DefaultOwner}, deps, nil)
	require.Error(t, err)
	assert.Equal(t, 2, report.Attempted, "the accounts are still pulled")
}

func TestAccountPullDoesNotNotifyOperator(t *testing.T) {
	stores := reconciliation.NewMemoryStores()
	accountSource := savePullSource(t, stores, "acct_a", "tok_a")
	operatorSource := savePullSource(t, stores, reconciliation.DefaultOwner, "tok_operator")
	// Nothing explains either payment, so both runs have something to report.
	notifier := &spyNotifier{}
	deps := reconPullDeps{HTTP: statementProvider(), Notifier: notifier, Ledger: reconciliation.ERPCandidates{Store: stores.For("")}}

	_, err := pullAllAccounts(t.Context(), stores, deps, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{operatorSource}, notifier.sources)

	// The per-source pull a queue task asks for follows the same rule.
	notifier.sources = nil
	savePullSource(t, stores, "acct_a", "tok_a2")
	savePullSource(t, stores, reconciliation.DefaultOwner, "tok_operator2")
	for _, id := range []string{accountSource, operatorSource} {
		report, err := pullAccountSource(t.Context(), stores, id, deps, nil)
		require.NoError(t, err)
		require.Equal(t, 1, report.Matched)
	}
	assert.Equal(t, []string{operatorSource}, notifier.sources)

	_, err = pullAccountSource(t.Context(), stores, "src_missing", deps, nil)
	assert.ErrorIs(t, err, reconciliation.ErrNoSource)
}

func TestPullAllAccountsBillsTheOperatorForItsOwnLinesOnly(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	svc := billing.NewService(billing.NewMemoryStore(), billing.Config{Now: func() time.Time { return now }})
	stores := reconciliation.NewMemoryStores()
	savePullSource(t, stores, "acct_a", "tok_a")
	savePullSource(t, stores, reconciliation.DefaultOwner, "tok_operator")
	deps := reconPullDeps{HTTP: statementProvider(), Ledger: &spyOperatorLedger{}}

	_, err := pullAllAccounts(t.Context(), stores, deps, svc)
	require.NoError(t, err)
	usage, _, err := svc.Usage(t.Context(), svc.DefaultOwner(), 1)
	require.NoError(t, err)
	assert.Equal(t, int64(1), usage.Lines, "an account's lines were charged to the operator")

	// The operator over its quota skips its own pull, not everybody's.
	_, err = svc.RecordUsage(t.Context(), svc.DefaultOwner(), 1000)
	require.NoError(t, err)
	savePullSource(t, stores, "acct_a", "tok_a2")
	report, err := pullAllAccounts(t.Context(), stores, deps, svc)
	require.NoError(t, err)
	require.Len(t, report.Outcomes, 1)
	assert.Equal(t, "src_acct_a", report.Outcomes[0].SourceID)
}

// pruneSpies records which accounts were asked to prune.
type pruneSpies struct {
	owners []string
	asked  *[]string
	fail   string
}

type pruneSpy struct {
	reconciliation.Store
	owner string
	spies pruneSpies
}

func (p pruneSpies) For(owner string) reconciliation.Store { return pruneSpy{owner: owner, spies: p} }
func (p pruneSpies) Owners(context.Context) ([]string, error) {
	return p.owners, nil
}
func (p pruneSpies) SourceOwner(context.Context, string) (string, error) {
	return "", reconciliation.ErrNoSource
}

func (p pruneSpy) PruneWebhookEvents(context.Context, time.Time) (int64, error) {
	*p.spies.asked = append(*p.spies.asked, p.owner)
	if p.owner == p.spies.fail {
		return 0, errors.New("lock timeout")
	}
	return 2, nil
}

func TestPruneAllAccounts(t *testing.T) {
	asked := []string{}
	deleted, err := pruneAllAccounts(t.Context(), pruneSpies{owners: []string{"acct_a", "acct_b"}, asked: &asked})
	require.NoError(t, err)
	assert.Equal(t, int64(6), deleted)
	// The default account has no source here. Its old deliveries still have to go.
	assert.Equal(t, []string{"default", "acct_a", "acct_b"}, asked)

	asked = nil
	deleted, err = pruneAllAccounts(t.Context(), pruneSpies{owners: []string{"acct_a", "acct_b", "default"}, asked: &asked, fail: "acct_a"})
	require.Error(t, err)
	assert.Equal(t, int64(4), deleted, "a failure for one account must not keep the others' rows")
	assert.Equal(t, []string{"default", "acct_a", "acct_b"}, asked)
}
