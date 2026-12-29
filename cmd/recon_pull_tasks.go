package main

// The scheduled pull, as one queue task per account.
//
// The schedule fires a dispatch that only queues the others. An account that is slow
// or fails then costs its own task and nothing else: it has a time limit, few retries
// and a queue with its own workers, so neither the operator nor the other queues wait
// behind it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/hibiken/asynq"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/database"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
)

// Fixed names rather than config fields, like reconPullSourceQueue: whoever queues and
// whoever serves have to agree on them.
const (
	// accountPullTask pulls every source of one account.
	accountPullTask = "new:recon-pull-account"
	// backgroundQueue carries everything the schedule fires, the operator's own pull and
	// the pulls its provider webhooks ask for. The webhook workers serve it.
	//
	// Every task needs a queue by name: without one asynq uses "default", which no
	// worker serves. Earlier versions left these tasks there. Do not start serving it to
	// make them run: it may hold one task for every minute a worker was up.
	backgroundQueue = "background"
	// accountPullQueue carries the pulls of the other accounts.
	accountPullQueue = "recon-accounts"
)

const (
	// accountPullTimeout bounds the scheduled pull of one account, all its sources
	// together.
	accountPullTimeout = 5 * time.Minute
	// accountPullGrace is what the queue allows on top. The pull has to end by itself:
	// a task the queue cuts short counts as failed and runs again.
	accountPullGrace = time.Minute
	// accountPullRetries is low because a source that fails is reported and not retried;
	// what is left to retry is our own database.
	accountPullRetries = 2
	// accountPullConcurrency is how many accounts are pulled at the same time.
	accountPullConcurrency = 4
	// accountPullRetention keeps a finished task known, so a dispatch that is retried
	// does not pull the same accounts again.
	accountPullRetention = 24 * time.Hour
)

// accountPullPayload names the account.
type accountPullPayload struct {
	Owner string `json:"owner"`
}

// newAccountPullTask builds the task of one account for one dispatch.
func newAccountPullTask(dispatchID, owner string) (*asynq.Task, error) {
	payload, err := json.Marshal(accountPullPayload{Owner: owner})
	if err != nil {
		return nil, err
	}
	opts := []asynq.Option{
		asynq.TaskID("recon-pull:" + dispatchID + ":" + owner),
		asynq.Retention(accountPullRetention),
	}
	if owner == reconciliation.DefaultOwner {
		return asynq.NewTask(accountPullTask, payload, append(opts, asynq.Queue(backgroundQueue))...), nil
	}
	return asynq.NewTask(accountPullTask, payload, append(opts,
		asynq.Queue(accountPullQueue),
		asynq.MaxRetry(accountPullRetries),
		asynq.Timeout(accountPullTimeout+accountPullGrace))...), nil
}

// enqueuer is asynq's Client.EnqueueContext.
type enqueuer func(ctx context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error)

// dispatchPulls queues the pull of every account. An error asks for the dispatch again;
// the accounts already queued under the same id are left alone.
func dispatchPulls(ctx context.Context, stores reconciliation.Stores, dispatchID string, enqueue enqueuer) error {
	owners, err := accountOwners(ctx, stores)
	if err != nil {
		return err
	}
	var errs []error
	for _, owner := range owners {
		task, err := newAccountPullTask(dispatchID, owner)
		if err == nil {
			_, err = enqueue(ctx, task)
		}
		if err != nil && !errors.Is(err, asynq.ErrTaskIDConflict) {
			errs = append(errs, fmt.Errorf("account %s: %w", owner, err))
		}
	}
	return errors.Join(errs...)
}

// pullReconciliation is the scheduled task: it queues one pull per account.
func (b *tractInstance) pullReconciliation(ctx context.Context, _ *asynq.Task) error {
	ds, err := database.GetDBConnection(b.cnf)
	if err != nil || ds == nil {
		// Without a database there is nothing to pull into. Returning the error
		// lets Asynq retry, which is right: the connection may come back.
		return fmt.Errorf("reconciliation pull: no database: %w", err)
	}
	connOpt, err := workerRedisConnOpt(b.cnf)
	if err != nil {
		return fmt.Errorf("reconciliation pull: %w", err)
	}
	client := asynq.NewClient(connOpt)
	defer func() { _ = client.Close() }()

	// The task's own id is the same on every retry.
	dispatchID, ok := asynq.GetTaskID(ctx)
	if !ok {
		dispatchID = strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	if err := dispatchPulls(ctx, reconciliation.NewPostgresStores(ds.Conn), dispatchID, client.EnqueueContext); err != nil {
		return fmt.Errorf("reconciliation pull: %w", err)
	}
	return nil
}

// pullReconciliationAccount pulls every provider connector of one account and matches
// what arrived.
//
// The work itself lives in the reconciliation package, which is where it can be
// tested without Redis. This handler exists to give it a durable, retryable home:
// a scheduled pull that only lived in a ticker would be lost on every deploy, and
// a deploy at 06:00 would mean a day with no reconciliation.
//
// It returns nil even when individual sources fail. The report names them, and
// retrying the whole task because one client's token expired would re-pull the
// healthy sources over and over — the failure is a fact to surface, not a reason
// to repeat the work.
func (b *tractInstance) pullReconciliationAccount(ctx context.Context, t *asynq.Task) error {
	var payload accountPullPayload
	if err := json.Unmarshal(t.Payload(), &payload); err != nil || payload.Owner == "" {
		// It will not be readable on a retry either, so it is logged and dropped.
		logrus.WithError(err).Error("reconciliation: unreadable account pull payload")
		return nil
	}
	ds, err := database.GetDBConnection(b.cnf)
	if err != nil || ds == nil {
		return fmt.Errorf("reconciliation pull: no database: %w", err)
	}

	stores := reconciliation.NewPostgresStores(ds.Conn)
	report, err := pullAccount(ctx, stores, payload.Owner, b.reconPullDeps(stores), billingServiceFromConfig(b.cnf, ds.Conn))
	if err != nil {
		return fmt.Errorf("reconciliation pull of %s: %w", payload.Owner, err)
	}
	recordReconciliationMetrics(ctx, report)

	log := logrus.WithField("owner", payload.Owner)
	switch {
	case report.Empty():
		log.Debug("reconciliation pull: " + report.Summary())
	case len(report.Failed) > 0:
		// A warning, not an error: the sources that worked did work, and the
		// ones that did not are named.
		log.Warn("reconciliation pull: " + report.Summary())
	default:
		log.Info("reconciliation pull: " + report.Summary())
	}
	return nil
}

// initializeAccountPullServer builds the workers of accountPullQueue. They are separate
// so that slow accounts can only use up these.
func initializeAccountPullServer(conf *config.Configuration) (*asynq.Server, error) {
	connOpt, err := workerRedisConnOpt(conf)
	if err != nil {
		return nil, err
	}
	return asynq.NewServer(connOpt, asynq.Config{
		Concurrency:     accountPullConcurrency,
		Queues:          map[string]int{accountPullQueue: 1},
		ShutdownTimeout: 30 * time.Second,
	}), nil
}
