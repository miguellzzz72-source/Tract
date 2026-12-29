package main

// Background reconciliation, one account at a time.
//
// The operator's account keeps what a deployment configures: the ledger, the
// notification channels, the quota. No other account touches any of them. It
// matches against the book it imported and nobody is told, because the only
// destination a deployment has is the operator's.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
)

// accountPullTimeout bounds the scheduled pull of one account. A source sets its own
// request timeout, so without this one account could hold the queue for the rest.
const accountPullTimeout = 5 * time.Minute

// reconPullDeps is what a pull needs besides the data. Notifier and Ledger are the
// operator's.
type reconPullDeps struct {
	HTTP     *reconciliation.HTTPProvider
	Notifier reconciliation.Notifier
	Ledger   reconciliation.CandidateSource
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
	}
}

// forOwner builds the service of one account and the ledger side it matches against.
func (d reconPullDeps) forOwner(stores reconciliation.Stores, owner string) (*reconciliation.Service, reconciliation.CandidateSource) {
	store := stores.For(owner)
	svc := &reconciliation.Service{Store: store, HTTP: d.HTTP}
	if owner != reconciliation.DefaultOwner {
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

// pullAllAccounts pulls and matches every account's sources.
//
// An error asks the queue to run everything again, so only a failure of the
// operator's own store returns one, as before accounts existed. An account that
// cannot be read is named in the report and skipped: otherwise a single account
// could keep the whole deployment retrying.
//
// billingSvc is the operator's quota and applies to the operator's lines alone.
func pullAllAccounts(ctx context.Context, stores reconciliation.Stores, deps reconPullDeps, billingSvc *billing.Service) (*reconciliation.PullReport, error) {
	report := &reconciliation.PullReport{Failed: []reconciliation.PullFailure{}}
	owners, err := accountOwners(ctx, stores)
	if err != nil {
		return report, err
	}
	var operatorErr error
	for _, owner := range owners {
		svc, ledger := deps.forOwner(stores, owner)
		if owner == reconciliation.DefaultOwner {
			if billingBlocksWorker(ctx, billingSvc) {
				continue
			}
			one, err := svc.PullAll(ctx, ledger)
			if err != nil {
				operatorErr = err
				continue
			}
			billingMeterWorker(ctx, billingSvc, one.Records)
			report.Merge(one)
			continue
		}

		accountCtx, cancel := context.WithTimeout(ctx, accountPullTimeout)
		one, err := svc.PullAll(accountCtx, ledger)
		cancel()
		if err != nil {
			logrus.WithError(err).WithField("owner", owner).
				Warn("reconciliation pull: account skipped")
			report.Failed = append(report.Failed, reconciliation.PullFailure{Name: owner, Error: err.Error()})
			continue
		}
		report.Merge(one)
	}
	return report, operatorErr
}

// pullAccountSource pulls one source as the account it belongs to. The report is
// empty when the operator is over quota.
func pullAccountSource(ctx context.Context, stores reconciliation.Stores, sourceID string, deps reconPullDeps, billingSvc *billing.Service) (*reconciliation.PullReport, error) {
	owner, err := stores.SourceOwner(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	src, err := stores.For(owner).Source(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	if owner != reconciliation.DefaultOwner {
		billingSvc = nil
	}
	if billingBlocksWorker(ctx, billingSvc) {
		return &reconciliation.PullReport{}, nil
	}
	svc, ledger := deps.forOwner(stores, owner)
	report, err := svc.PullOne(ctx, src, ledger)
	if err != nil {
		return nil, fmt.Errorf("pull source %s: %w", sourceID, err)
	}
	billingMeterWorker(ctx, billingSvc, report.Records)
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
