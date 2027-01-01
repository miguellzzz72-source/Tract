package main

// Background reconciliation, one account at a time.
//
// The operator's account keeps what a deployment configures: the ledger and the
// notification channels. No other account touches either of them. It matches against the
// book it imported, or a balance of its own ledger, and nobody is told, because the only
// destination a deployment has is the operator's.

import (
	"context"
	"errors"
	"fmt"

	"github.com/miguellzzz72-source/tract"
	"github.com/miguellzzz72-source/tract/api"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/webhooks"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

// reconPullDeps is what a pull needs besides the data. Notifier and Ledger are the
// operator's.
type reconPullDeps struct {
	HTTP     *reconciliation.HTTPProvider
	Notifier reconciliation.Notifier
	Ledger   reconciliation.CandidateSource
	// Core is where the balances of every account are. Each is given its own.
	Core *tract.Tract
	// Webhooks tells each account what happened in it. Nil tells nobody.
	Webhooks *webhooks.Service
}

// reconPullDeps builds them from the configuration.
func (b *tractInstance) reconPullDeps(stores reconciliation.Stores) reconPullDeps {
	return reconPullDeps{
		HTTP: &reconciliation.HTTPProvider{
			AbacatePayBaseURL:  b.cnf.Reconciliation.AbacatePayBaseURL,
			StripeBaseURL:      b.cnf.Reconciliation.StripeBaseURL,
			MercadoPagoBaseURL: b.cnf.Reconciliation.MercadoPagoBaseURL,
			PagarMeBaseURL:     b.cnf.Reconciliation.PagarMeBaseURL,
			AsaasBaseURL:       b.cnf.Reconciliation.AsaasBaseURL,
		},
		Notifier: reconNotifier(b.cnf),
		Ledger:   reconCandidateSource(b.cnf, b.tract, stores.For(reconciliation.DefaultOwner)),
		Core:     b.tract,
		Webhooks: b.webhooks,
	}
}

// forOwner builds the service of one account and the ledger side it matches against.
func (d reconPullDeps) forOwner(stores reconciliation.Stores, owner string) (*reconciliation.Service, reconciliation.CandidateSource) {
	store := stores.For(owner)
	svc := &reconciliation.Service{Store: store, HTTP: d.HTTP}
	if d.Webhooks != nil {
		svc.Announce = func(ctx context.Context, event string, data any) { d.Webhooks.Announce(ctx, owner, event, data) }
	}
	if d.Core != nil {
		svc.Balances = api.BalanceCandidates{Ledger: d.Core, Owner: owner}
	}
	if owner != reconciliation.DefaultOwner {
		svc.HideErrorDetail = true
		return svc, reconciliation.ERPCandidates{Store: store}
	}
	svc.Notifier = d.Notifier
	return svc, d.Ledger
}

// accountOwners lists every account with background work, the operator's first: it
// has to run whatever the others do, and it may have rows to prune with no source.
func accountOwners(ctx context.Context, stores reconciliation.Stores) ([]string, error) {
	owners, err := stores.Owners(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(owners)+1)
	out = append(out, reconciliation.DefaultOwner)
	for _, owner := range owners {
		if owner != reconciliation.DefaultOwner {
			out = append(out, owner)
		}
	}
	return out, nil
}

// pullAccount pulls and matches every source of one account, and charges the lines to
// the plan of that same account. The report is empty when it is over its quota.
//
// An error asks the queue to run the account again, so a source that fails is not one:
// it is named in the report.
func pullAccount(ctx context.Context, stores reconciliation.Stores, owner string, deps reconPullDeps, billingSvc *billing.Service) (*reconciliation.PullReport, error) {
	if blocked, err := billingBlocksWorker(ctx, billingSvc, owner); err != nil || blocked {
		return &reconciliation.PullReport{}, err
	}
	svc, ledger := deps.forOwner(stores, owner)
	pullCtx := ctx
	if owner != reconciliation.DefaultOwner {
		var cancel context.CancelFunc
		pullCtx, cancel = context.WithTimeout(ctx, accountPullTimeout)
		defer cancel()
	}
	report, err := svc.PullAll(pullCtx, ledger)
	if err != nil {
		return &reconciliation.PullReport{}, err
	}
	billingMeterWorker(ctx, billingSvc, owner, report.Records)
	return report, nil
}

// pullAccountSource pulls one source as the account it belongs to. The report is
// empty when that account is over quota.
func pullAccountSource(ctx context.Context, stores reconciliation.Stores, sourceID string, deps reconPullDeps, billingSvc *billing.Service) (*reconciliation.PullReport, error) {
	owner, err := stores.SourceOwner(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	src, err := stores.For(owner).Source(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	if blocked, err := billingBlocksWorker(ctx, billingSvc, owner); err != nil || blocked {
		return &reconciliation.PullReport{}, err
	}
	svc, ledger := deps.forOwner(stores, owner)
	report, err := svc.PullOne(ctx, src, ledger)
	if err != nil {
		return nil, fmt.Errorf("pull source %s: %w", sourceID, err)
	}
	billingMeterWorker(ctx, billingSvc, owner, report.Records)
	return report, nil
}

// pruneAllAccounts forgets every account's old webhook deliveries. One account
// failing does not keep the others' rows; the error still asks for a retry, which
// is harmless because the rows already gone stay gone.
func pruneAllAccounts(ctx context.Context, stores reconciliation.Stores) (int64, error) {
	owners, err := accountOwners(ctx, stores)
	if err != nil {
		return 0, err
	}
	var (
		deleted int64
		errs    []error
	)
	for _, owner := range owners {
		svc := &reconciliation.Service{Store: stores.For(owner)}
		n, err := svc.PruneWebhookEvents(ctx, reconciliation.DefaultWebhookRetention)
		if err != nil {
			errs = append(errs, fmt.Errorf("account %s: %w", owner, err))
			continue
		}
		deleted += n
	}
	return deleted, errors.Join(errs...)
}
