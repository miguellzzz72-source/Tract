package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"go.opentelemetry.io/otel"

	"github.com/miguellzzz72-source/tract"
	"github.com/miguellzzz72-source/tract/api"
	"github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/database"
	"github.com/miguellzzz72-source/tract/internal/hotpairs"
	"github.com/miguellzzz72-source/tract/internal/metrics"
	"github.com/miguellzzz72-source/tract/internal/paymentevents"
	"github.com/miguellzzz72-source/tract/internal/reconnotify"
	redis_db "github.com/miguellzzz72-source/tract/internal/redis-db"
	"github.com/miguellzzz72-source/tract/internal/search"
	trace "github.com/miguellzzz72-source/tract/internal/traces"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"go.opentelemetry.io/otel/attribute"
	otelmetric "go.opentelemetry.io/otel/metric"
	oteltrace "go.opentelemetry.io/otel/trace"

	"github.com/hibiken/asynq"
	"github.com/hibiken/asynqmon"
)

// processTransaction processes a transaction received from the Redis queue.
// If a transaction fails due to "insufficient funds", it is rejected, and a webhook is sent.
// Otherwise, it retries the transaction in case of other failures.
func (b *tractInstance) processTransaction(ctx context.Context, t *asynq.Task) error {
	ctx, span := otel.Tracer("tract.transactions.worker").Start(ctx, "Process Transaction From Redis Queue")
	defer span.End()

	startTime := time.Now()

	var txn model.Transaction
	if err := json.Unmarshal(t.Payload(), &txn); err != nil {
		logrus.Error(err)
		return err
	}

	// The items of a queued atomic bulk request run one at a time under the
	// batch lock; once the batch has failed, the rest are rejected unapplied.
	return b.tract.WithQueuedAtomicBatch(ctx, &txn, func(batchFailed bool) error {
		if batchFailed {
			return handleTransactionRejection(ctx, b, &txn, tract.ErrAtomicBatchFailed)
		}
		return b.recordQueuedTransaction(ctx, span, t, &txn, startTime)
	})
}

// recordQueuedTransaction applies a transaction taken from the queue, and
// retries or rejects it when that fails.
func (b *tractInstance) recordQueuedTransaction(ctx context.Context, span oteltrace.Span, t *asynq.Task, txn *model.Transaction, startTime time.Time) error {
	// ProcessQueuedTransaction tries the coalesced batch first and falls back to the
	// single-transaction path itself, so the batch is attempted only once per task.
	_, err := b.tract.ProcessQueuedTransaction(ctx, txn, b.cnf.Queue.EnableHotLane && t.Type() == b.cnf.Queue.HotQueueName)
	if err != nil {
		// Handle reference already used error
		if tract.IsDuplicateReferenceError(err) {
			span.RecordError(err)
			return nil
		}

		if strings.Contains(strings.ToLower(err.Error()), "insufficient funds") {
			if !b.cnf.Queue.InsufficientFundRetries {
				return handleTransactionRejection(ctx, b, txn, err)
			}

			retryCount, _ := asynq.GetRetryCount(ctx)
			if hasReachedMaxRetryAttempt(b.cnf, retryCount) {
				logrus.WithFields(logrus.Fields{
					"transaction_id": txn.TransactionID,
					"retry_count":    retryCount,
					"max_retries":    b.cnf.Queue.MaxRetryAttempts,
				}).Warn("Transaction reached max retry attempts; rejecting with final processing error")
				return handleTransactionRejection(ctx, b, txn, err)
			}

			logrus.Infof("Insufficient funds for transaction %s, retry attempt %d/%d",
				txn.TransactionID, retryCount, b.cnf.Queue.MaxRetryAttempts)
			metrics.WorkerRetriesTotal.Add(ctx, 1,
				otelmetric.WithAttributes(attribute.String("reason", "insufficient_funds")),
			)
			return err // This will trigger a retry
		}

		if errors.Is(err, model.ErrOverdraftLimitExceeded) {
			return handleTransactionRejection(ctx, b, txn, err)
		}

		if shouldRejectLockContentionImmediately(b.cnf, err) {
			logrus.WithFields(logrus.Fields{
				"transaction_id": txn.TransactionID,
				"error":          err.Error(),
			}).Warn("Rejecting transaction immediately due to lock contention policy")
			return handleTransactionRejection(ctx, b, txn, err)
		}

		retryCount, _ := asynq.GetRetryCount(ctx)
		if hasReachedMaxRetryAttempt(b.cnf, retryCount) {
			logrus.WithFields(logrus.Fields{
				"transaction_id": txn.TransactionID,
				"retry_count":    retryCount,
				"max_retries":    b.cnf.Queue.MaxRetryAttempts,
				"error":          err.Error(),
			}).Warn("Transaction reached max retry attempts; rejecting with final processing error")
			return handleTransactionRejection(ctx, b, txn, err)
		}

		logrus.Infof("Transaction %s pushed back for retry due to error: %v", txn.TransactionID, err)
		metrics.WorkerRetriesTotal.Add(ctx, 1,
			otelmetric.WithAttributes(attribute.String("reason", "other")),
		)
		return err
	}

	logrus.Infof("Transaction %s processed successfully", txn.TransactionID)
	metrics.QueueProcessingDuration.Record(ctx, time.Since(startTime).Seconds(),
		otelmetric.WithAttributes(attribute.String("result", "success")),
	)
	return nil
}

func handleTransactionRejection(ctx context.Context, b *tractInstance, txn *model.Transaction, err error) error {
	rejected, rejectErr := b.tract.RejectTransaction(ctx, txn, err.Error())
	if rejectErr != nil {
		return rejectErr
	}
	// An item of a failed atomic batch that was applied before the batch
	// failed is rolled back, not rejected.
	if rejected.Status != tract.StatusRejected {
		return nil
	}

	webhookErr := b.tract.SendWebhook(tract.NewWebhook{
		Event:   "transaction.rejected",
		Payload: *rejected,
	})
	return webhookErr
}

func hasReachedMaxRetryAttempt(cfg *config.Configuration, retryCount int) bool {
	if cfg == nil || cfg.Queue.MaxRetryAttempts <= 0 {
		return false
	}
	return retryCount >= cfg.Queue.MaxRetryAttempts
}

func shouldRejectLockContentionImmediately(cfg *config.Configuration, err error) bool {
	if cfg == nil || !cfg.Queue.RejectLockContentionImmediately {
		return false
	}
	return hotpairs.IsLockContentionError(err)
}

func searchBackpressureRetryDelay(retryInterval time.Duration) asynq.RetryDelayFunc {
	if retryInterval <= 0 {
		retryInterval = 5 * time.Second
	}
	return func(retryCount int, err error, task *asynq.Task) time.Duration {
		if errors.Is(err, search.ErrMemoryBackpressure) {
			return retryInterval
		}
		return asynq.DefaultRetryDelayFunc(retryCount, err, task)
	}
}

func isWorkerFailure(err error) bool {
	return err != nil && !errors.Is(err, search.ErrMemoryBackpressure)
}

func markWorkerSearchBackpressure(ctx context.Context, err error) error {
	if !search.IsMemoryBackpressure(err) {
		return err
	}
	metrics.SearchBackpressureRetryTotal.Add(ctx, 1,
		otelmetric.WithAttributes(attribute.String("source", "worker")),
	)
	return search.MarkMemoryBackpressure(err)
}

// indexData indexes data into TypeSense for searchability.
// It fetches the collection name and payload from the task, ensures the collections exist,
// and sends the payload to the appropriate TypeSense collection for indexing.
func (b *tractInstance) indexData(ctx context.Context, t *asynq.Task) error {
	if b.cnf.TypeSense.Dns == "" {
		return nil
	}

	var task tract.IndexTask

	if err := json.Unmarshal(t.Payload(), &task); err != nil {
		logrus.Error(err)
		return err
	}

	newSearch := search.NewTypesenseClient(b.cnf.TypeSenseKey, []string{b.cnf.TypeSense.Dns}, search.DefaultTimeout)
	err := newSearch.EnsureCollectionsExist(ctx)
	if err != nil {
		err = markWorkerSearchBackpressure(ctx, err)
		if !errors.Is(err, search.ErrMemoryBackpressure) {
			logrus.Errorf("Failed to ensure collections exist: %v", err)
		}
		return err
	}

	err = b.tract.ProcessIndexTask(ctx, task, func(ctx context.Context, collection string, document interface{}) error {
		payload, err := tract.DocumentToIndexMap(document)
		if err != nil {
			return err
		}
		if err := newSearch.HandleNotification(ctx, collection, payload); err != nil {
			err = markWorkerSearchBackpressure(ctx, err)
			if !errors.Is(err, search.ErrMemoryBackpressure) {
				logrus.Error("Error indexing data", err)
			}
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}

	logrus.Infof(" [*] Data indexed: %s", task.Collection)
	return nil
}

// indexBatchData indexes a batch of items into TypeSense in dependency order.
// Balances go in first so the transaction can reference them. The primary
// transaction is re-read from Postgres immediately before upsert so a
// create-time snapshot cannot overwrite a later metadata refresh.
func (b *tractInstance) indexBatchData(ctx context.Context, t *asynq.Task) error {
	if b.cnf.TypeSense.Dns == "" {
		return nil
	}

	var batch search.IndexBatch

	// Unmarshal the batch data from the task payload.
	if err := json.Unmarshal(t.Payload(), &batch); err != nil {
		logrus.Error(err)
		return err
	}

	// Initialize a new TypeSense client and ensure collections exist.
	newSearch := search.NewTypesenseClient(b.cnf.TypeSenseKey, []string{b.cnf.TypeSense.Dns}, search.DefaultTimeout)
	err := newSearch.EnsureCollectionsExist(ctx)
	if err != nil {
		err = markWorkerSearchBackpressure(ctx, err)
		if !errors.Is(err, search.ErrMemoryBackpressure) {
			logrus.Errorf("Failed to ensure collections exist: %v", err)
		}
		return err
	}

	// Re-read the primary from Postgres immediately before upsert so a
	// create-time snapshot cannot overwrite a later metadata refresh.
	err = b.tract.ProcessIndexBatch(ctx, &batch, func(ctx context.Context, collection string, document interface{}) error {
		payload, err := tract.DocumentToIndexMap(document)
		if err != nil {
			return err
		}
		return newSearch.HandleNotification(ctx, collection, payload)
	})
	if err != nil {
		err = markWorkerSearchBackpressure(ctx, err)
		if !errors.Is(err, search.ErrMemoryBackpressure) {
			logrus.Errorf("Error indexing batch %s: %v", batch.ID, err)
		}
		return err
	}

	logrus.Infof(" [*] Batch indexed: %s (deps: %d)", batch.ID, len(batch.Dependencies))
	return nil
}

func (b *tractInstance) processInflightCommit(ctx context.Context, t *asynq.Task) error {
	var p tract.InflightActionPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil || p.TransactionID == "" {
		// Legacy payload: a bare JSON string transaction ID from a scheduled
		// auto-commit enqueued before this change. Treat it as a full commit.
		var txnID string
		if serr := json.Unmarshal(t.Payload(), &txnID); serr != nil || txnID == "" {
			logrus.WithError(serr).Error("failed to unmarshal inflight action payload")
			return serr
		}
		p = tract.InflightActionPayload{TransactionID: txnID, Action: tract.InflightActionCommit}
	}

	action := p.Action
	if action == "" {
		action = tract.InflightActionCommit
	}

	amount := big.NewInt(0)
	if p.PreciseAmount != "" {
		if parsed, ok := new(big.Int).SetString(p.PreciseAmount, 10); ok {
			amount = parsed
		}
	}

	retryable, err := b.tract.RunInflightActionByParent(ctx, p.TransactionID, action, amount, p.ActionID)
	if err != nil && retryable {
		return err // transient failure; asynq will retry
	}
	if err != nil {
		// Non-retryable failure: ack so the task doesn't poison-loop. The
		// service layer already logged the per-leg detail.
		logrus.WithError(err).WithField("transaction_id", p.TransactionID).Error("inflight action failed permanently; acking task")
	}
	return nil
}

// processInflightExpiry handles the expiry of inflight transactions.
// The scheduled id is the one returned at enqueue time. For a queued hold that
// is the QUEUED placeholder, not the INFLIGHT "_q" row that reserved the money.
// Resolve it to those legs, the same way a commit does, and void the legs. A
// leg that is already committed or voided is terminal: ack it, and do not
// release inflight balance a second time.
func (b *tractInstance) processInflightExpiry(ctx context.Context, t *asynq.Task) error {
	var txnID string
	if err := json.Unmarshal(t.Payload(), &txnID); err != nil {
		logrus.Error(err)
		return err
	}

	// txnID is the action id so a retry of this task replays the void it
	// already wrote instead of releasing the amount again.
	retryable, err := b.tract.RunInflightActionByParent(ctx, txnID, tract.InflightActionVoid, big.NewInt(0), txnID)
	if err != nil && retryable {
		return err
	}
	if err != nil {
		logrus.WithError(err).WithField("transaction_id", txnID).Error("inflight expiry failed permanently; acking task")
	}
	return nil
}

func initializeQueues() map[string]int {
	cfg, err := config.Fetch()
	if err != nil {
		logrus.Errorf("Error fetching config, using defaults: %v", err)
		return nil
	}

	queues := make(map[string]int)
	queues[cfg.Queue.InflightExpiryQueue] = 1
	queues[cfg.Queue.InflightCommitQueue] = 1

	for i := 1; i <= cfg.Queue.NumberOfQueues; i++ {
		queueName := fmt.Sprintf("%s_%d", cfg.Queue.TransactionQueue, i)
		queues[queueName] = 1
	}
	return queues
}

func initializeHotQueues() map[string]int {
	cfg, err := config.Fetch()
	if err != nil {
		logrus.Errorf("Error fetching config, using defaults: %v", err)
		return nil
	}
	if !cfg.Queue.EnableHotLane {
		return nil
	}

	return map[string]int{
		cfg.Queue.HotQueueName: 1,
	}
}

func initializeWebhookQueues() map[string]int {
	cfg, err := config.Fetch()
	if err != nil {
		logrus.Errorf("Error fetching config, using defaults: %v", err)
		return nil
	}

	queues := make(map[string]int)
	queues[cfg.Queue.WebhookQueue] = 3
	queues[cfg.Queue.IndexQueue] = 1

	return queues
}

// workerRedisConnOpt builds an asynq connection option whose pooled
// connections are recycled before managed Redis/Valkey idle-closes them.
func workerRedisConnOpt(conf *config.Configuration) (redis_db.ConnOpt, error) {
	connOpt, err := redis_db.NewConnOpt(conf.Redis.Dns, conf.Redis.SkipTLSVerify, &redis_db.PoolConfig{
		PoolSize:        conf.Redis.PoolSize,
		MinIdleConns:    conf.Redis.MinIdleConns,
		ConnMaxIdleTime: conf.Redis.ConnMaxIdleTime,
	})
	if err != nil {
		return redis_db.ConnOpt{}, fmt.Errorf("error parsing Redis URL: %v", err)
	}
	return connOpt, nil
}

// startReconPullScheduler enqueues the reconciliation pull on a cron.
//
// A Scheduler and not a ticker: the schedule survives a restart, and two worker
// processes do not each run their own copy of it. The task lands on a queue like
// any other, so it inherits Asynq's retry and visibility instead of being a
// goroutine nobody can inspect.
func startReconPullScheduler(conf *config.Configuration) (*asynq.Scheduler, error) {
	pullSpec := strings.TrimSpace(conf.Queue.ReconPullSchedule)
	pruneSpec := strings.TrimSpace(conf.Queue.ReconPruneSchedule)
	projectionSpec := strings.TrimSpace(conf.Queue.PaymentsProjectionSchedule)

	// Each schedule gates only itself. Registering the projection under the pull's
	// early return would let an operator disable pulls and silently disable the
	// webhook projection too.
	if pullSpec == "" && pruneSpec == "" && projectionSpec == "" {
		logrus.Info("all background schedules are empty; scheduler disabled")
		return nil, nil
	}

	connOpt, err := workerRedisConnOpt(conf)
	if err != nil {
		return nil, err
	}

	scheduler := asynq.NewScheduler(connOpt, &asynq.SchedulerOpts{
		LogLevel: asynq.InfoLevel,
	})
	if pullSpec != "" {
		queue := strings.TrimSpace(conf.Queue.ReconPullQueue)
		if queue == "" {
			return nil, fmt.Errorf("reconciliation pull queue is not configured")
		}
		if _, err := scheduler.Register(pullSpec, asynq.NewTask(queue, nil)); err != nil {
			// A malformed cron is a configuration error and must fail at start-up.
			// Discovering it at 06:00 tomorrow, as silence, is the alternative.
			return nil, fmt.Errorf("invalid reconciliation pull schedule %q "+
				"(expected five fields: minute hour day month weekday): %w", pullSpec, err)
		}
	}

	// The housekeeping and projection jobs share the scheduler: same durability,
	// same visibility, and one place to look when a schedule did not fire.
	if pruneSpec != "" {
		if _, err := scheduler.Register(pruneSpec,
			asynq.NewTask(conf.Queue.ReconPruneQueue, nil)); err != nil {
			return nil, fmt.Errorf("invalid reconciliation prune schedule %q "+
				"(expected five fields: minute hour day month weekday): %w", pruneSpec, err)
		}
	}
	if projectionSpec != "" {
		queue := strings.TrimSpace(conf.Queue.PaymentsProjectionQueue)
		if queue == "" {
			return nil, fmt.Errorf("payment projection queue is not configured")
		}
		if _, err := scheduler.Register(projectionSpec, asynq.NewTask(queue, nil)); err != nil {
			return nil, fmt.Errorf("invalid payment projection schedule %q "+
				"(expected five fields: minute hour day month weekday): %w", projectionSpec, err)
		}
	}
	return scheduler, nil
}

// reconNotifier builds the delivery fan-out for reconciliation notices.
//
// It reuses the deployment's existing channels rather than introducing a new one:
// an operator who already configured a webhook or a Slack URL should not have to
// configure a second one to hear about reconciliation. A deployment with neither
// gets nil, which means the run happens silently and the API is the only way to
// see it — a valid configuration, not an error.
func reconNotifier(conf *config.Configuration) reconciliation.Notifier {
	if conf == nil {
		return nil
	}
	var notifiers []reconciliation.Notifier

	if strings.TrimSpace(conf.Notification.Webhook.Url) != "" {
		notifiers = append(notifiers, &reconnotify.Webhook{
			URL:     conf.Notification.Webhook.Url,
			Headers: conf.Notification.Webhook.Headers,
		})
	}
	if strings.TrimSpace(conf.Notification.Slack.WebhookUrl) != "" {
		notifiers = append(notifiers, &reconnotify.Slack{
			WebhookURL: conf.Notification.Slack.WebhookUrl,
		})
	}
	if len(notifiers) == 0 {
		logrus.Info("reconciliation notifications disabled: no webhook or slack configured")
		return nil
	}
	return &reconnotify.Fanout{Notifiers: notifiers}
}

func initializeWebhookWorkerServer(conf *config.Configuration, queues map[string]int) (*asynq.Server, error) {
	connOpt, err := workerRedisConnOpt(conf)
	if err != nil {
		return nil, err
	}

	return asynq.NewServer(
		connOpt,
		asynq.Config{
			Concurrency:     conf.Queue.WebhookConcurrency,
			Queues:          queues,
			ShutdownTimeout: 30 * time.Second,
			RetryDelayFunc:  searchBackpressureRetryDelay(conf.TypeSense.BackpressureRetryInterval),
			IsFailure:       isWorkerFailure,
		},
	), nil
}

func initializeWorkerServer(conf *config.Configuration, queues map[string]int) (*asynq.Server, error) {
	connOpt, err := workerRedisConnOpt(conf)
	if err != nil {
		return nil, err
	}

	return asynq.NewServer(
		connOpt,
		asynq.Config{
			Concurrency:     conf.Queue.TransactionWorkerConcurrency,
			Queues:          queues,
			ShutdownTimeout: 30 * time.Second,
		},
	), nil
}

func initializeHotWorkerServer(conf *config.Configuration, queues map[string]int) (*asynq.Server, error) {
	connOpt, err := workerRedisConnOpt(conf)
	if err != nil {
		return nil, err
	}

	return asynq.NewServer(
		connOpt,
		asynq.Config{
			Concurrency:     conf.Queue.HotQueueConcurrency,
			Queues:          queues,
			ShutdownTimeout: 30 * time.Second,
		},
	), nil
}

func initializeTaskHandlers(b *tractInstance, mux *asynq.ServeMux) {
	cfg, err := config.Fetch()
	if err != nil {
		logrus.Errorf("Error fetching config, using defaults: %v", err)
		return
	}

	for i := 1; i <= cfg.Queue.NumberOfQueues; i++ {
		queueName := fmt.Sprintf("%s_%d", cfg.Queue.TransactionQueue, i)
		mux.HandleFunc(queueName, b.processTransaction)
	}
	if cfg.Queue.EnableHotLane {
		mux.HandleFunc(cfg.Queue.HotQueueName, b.processTransaction)
	}
	mux.HandleFunc(cfg.Queue.InflightExpiryQueue, b.processInflightExpiry)
	mux.HandleFunc(cfg.Queue.InflightCommitQueue, b.processInflightCommit)
}

func initializeWebhookTaskHandlers(b *tractInstance, mux *asynq.ServeMux) {
	cfg, err := config.Fetch()
	if err != nil {
		logrus.Errorf("Error fetching config, using defaults: %v", err)
		return
	}

	mux.HandleFunc(cfg.Queue.WebhookQueue, b.tract.ProcessWebhook)
	mux.HandleFunc("new:hook_execution", b.tract.Hooks.ProcessHookTask)
	mux.HandleFunc(cfg.Queue.IndexQueue, b.indexData)
	mux.HandleFunc("new:index:batch", b.indexBatchData)
	mux.HandleFunc(cfg.Queue.ReconPullQueue, b.pullReconciliation)
	mux.HandleFunc(reconPullSourceQueue, b.pullReconciliationSource)
	mux.HandleFunc(cfg.Queue.ReconPruneQueue, b.pruneReconciliationWebhooks)
	mux.HandleFunc(cfg.Queue.PaymentsProjectionQueue, b.projectPaymentEvents)
}

// pruneReconciliationWebhooks forgets old webhook deliveries.
//
// Without it the table grows with every payment forever. A prune that fails is
// worth retrying: the alternative is a table that only ever grows, and the delete
// is cheap while the row count is small — which is exactly the state a retry can
// still restore.
func (b *tractInstance) pruneReconciliationWebhooks(ctx context.Context, _ *asynq.Task) error {
	ds, err := database.GetDBConnection(b.cnf)
	if err != nil || ds == nil {
		return fmt.Errorf("reconciliation prune: no database: %w", err)
	}

	svc := &reconciliation.Service{Store: reconciliation.NewPostgresStore(ds.Conn)}
	deleted, err := svc.PruneWebhookEvents(ctx, reconciliation.DefaultWebhookRetention)
	if err != nil {
		return fmt.Errorf("reconciliation prune: %w", err)
	}
	if deleted > 0 {
		metrics.ReconPruneDeletedTotal.Add(ctx, deleted)
		logrus.WithField("deleted", deleted).
			Info("reconciliation: pruned old webhook deliveries")
	} else {
		logrus.Debug("reconciliation: no webhook deliveries to prune")
	}
	return nil
}

// projectPaymentEvents applies pending payment webhook deliveries to the
// per-resource state read model.
//
// A failed delivery is counted and left pending (quarantined after the store's
// attempt limit); the run itself succeeds so the next tick retries it. Only a
// failure to read the queue returns an error, because that is the queue's
// problem, not one event's.
func (b *tractInstance) projectPaymentEvents(ctx context.Context, _ *asynq.Task) error {
	ds, err := database.GetDBConnection(b.cnf)
	if err != nil || ds == nil {
		return fmt.Errorf("payment projection: no database: %w", err)
	}
	store := paymentevents.NewPostgresStore(ds.Conn)
	report, err := paymentevents.Project(ctx, store,
		paymentevents.DefaultBatch, paymentevents.DefaultMaxAttempts, time.Now().UTC())
	if errors.Is(err, paymentevents.ErrProjectionBusy) {
		// Another worker is projecting. Not a failure, and not worth a warning on
		// every tick: the batch will be picked up by whichever run wins next.
		logrus.Debug("payment projection: another worker is projecting, skipping this run")
		return nil
	}
	if err != nil {
		return fmt.Errorf("payment projection: %w", err)
	}

	// Give up explicitly on deliveries that will never project, and say how many.
	// Prune alone keeps them forever, which grows the table without bound; deleting
	// them silently would hide a real loss.
	if abandoned, purgeErr := store.PruneQuarantined(ctx,
		time.Now().UTC().Add(-paymentevents.DefaultRetention), paymentevents.DefaultMaxAttempts); purgeErr != nil {
		logrus.WithError(purgeErr).Warn("payment projection: could not prune quarantined events")
	} else if abandoned > 0 {
		logrus.WithField("abandoned", abandoned).
			Warn("payment projection: gave up on quarantined deliveries that never projected")
	}

	// Forget processed deliveries past retention, raw payload included. Without
	// this call Prune exists only in tests and the table grows with every
	// webhook ever received.
	if pruned, pruneErr := store.Prune(ctx,
		time.Now().UTC().Add(-paymentevents.DefaultRetention)); pruneErr != nil {
		logrus.WithError(pruneErr).Warn("payment projection: could not prune processed events")
	} else if pruned > 0 {
		logrus.WithField("pruned", pruned).Debug("payment projection: pruned old processed events")
	}

	for result, count := range map[string]int{
		"processed": report.Projected,
		"skipped":   report.Skipped,
		"failed":    report.Failed,
	} {
		if count > 0 {
			metrics.PaymentsProjectionTotal.Add(ctx, int64(count),
				otelmetric.WithAttributes(attribute.String("result", result)))
		}
	}
	if report.Failed > 0 {
		logrus.WithField("failed", report.Failed).WithField("errors", report.Errors).
			Warn("payment projection: some events failed and stay pending")
	} else if report.Pending > 0 {
		logrus.WithFields(logrus.Fields{
			"pending": report.Pending, "processed": report.Projected, "skipped": report.Skipped,
		}).Debug("payment projection: run finished")
	}
	return nil
}

// reconPullSourceQueue carries a pull for one source, enqueued when a provider
// webhook announces a payment.
//
// A fixed name rather than a config field: it is not a knob an operator needs, and
// the API and the worker have to agree on it — a configurable name that one side
// set and the other did not would be a silent no-op.
const reconPullSourceQueue = "new:recon-pull-source"

// reconPullTask is the payload of a per-source pull.
type reconPullTask struct {
	SourceID string `json:"source_id"`
}

// pullReconciliationSource pulls one source and matches what arrived.
//
// The queue is what keeps a burst of payments from becoming a burst of pulls: the
// enqueue side deduplicates per source and this side runs with the worker's
// concurrency, instead of one goroutine per event inside the API process.
func (b *tractInstance) pullReconciliationSource(ctx context.Context, t *asynq.Task) error {
	var payload reconPullTask
	if err := json.Unmarshal(t.Payload(), &payload); err != nil {
		// A payload this task cannot read will never be readable on a retry.
		// Returning nil would hide it; returning the error makes Asynq retry a
		// task that can only fail. The honest middle: log it and drop it.
		logrus.WithError(err).Error("reconciliation: unreadable pull task payload")
		return nil
	}
	if strings.TrimSpace(payload.SourceID) == "" {
		logrus.Error("reconciliation: pull task without a source id")
		return nil
	}

	ds, err := database.GetDBConnection(b.cnf)
	if err != nil || ds == nil {
		return fmt.Errorf("reconciliation pull: no database: %w", err)
	}

	store := reconciliation.NewPostgresStore(ds.Conn)
	src, err := store.Source(ctx, payload.SourceID)
	if err != nil {
		// The source was deleted between the event and the task. Nothing to do,
		// and retrying will not bring it back.
		if errors.Is(err, reconciliation.ErrNoSource) {
			logrus.WithField("source_id", payload.SourceID).
				Info("reconciliation: pull task for a source that no longer exists")
			return nil
		}
		return fmt.Errorf("reconciliation pull: %w", err)
	}

	svc := &reconciliation.Service{
		Store: store,
		HTTP: &reconciliation.HTTPProvider{
			AbacatePayBaseURL:  b.cnf.Reconciliation.AbacatePayBaseURL,
			StripeBaseURL:      b.cnf.Reconciliation.StripeBaseURL,
			MercadoPagoBaseURL: b.cnf.Reconciliation.MercadoPagoBaseURL,
			PagarMeBaseURL:     b.cnf.Reconciliation.PagarMeBaseURL,
			AsaasBaseURL:       b.cnf.Reconciliation.AsaasBaseURL,
		},
	}
	svc.Notifier = reconNotifier(b.cnf)
	billingSvc := billingServiceFromConfig(b.cnf, ds.Conn)
	if billingBlocksWorker(ctx, billingSvc) {
		return nil
	}

	report, err := svc.PullOne(ctx, src, reconCandidateSource(b.cnf, b.tract, store))
	if err != nil {
		// A provider failure is worth retrying: tokens expire, providers have bad
		// minutes. The ingest row already recorded the reason.
		return fmt.Errorf("reconciliation pull of %s: %w", payload.SourceID, err)
	}

	recordReconciliationMetrics(ctx, report)
	billingMeterWorker(ctx, billingSvc, report.Records)

	if len(report.Failed) > 0 {
		logrus.Warn("reconciliation pull: " + report.Summary())
	} else {
		logrus.Info("reconciliation pull: " + report.Summary())
	}
	return nil
}

// pullReconciliation pulls every provider connector and matches what arrived.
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
func (b *tractInstance) pullReconciliation(ctx context.Context, _ *asynq.Task) error {
	ds, err := database.GetDBConnection(b.cnf)
	if err != nil || ds == nil {
		// Without a database there is nothing to pull into. Returning the error
		// lets Asynq retry, which is right: the connection may come back.
		return fmt.Errorf("reconciliation pull: no database: %w", err)
	}

	svc := &reconciliation.Service{
		Store: reconciliation.NewPostgresStore(ds.Conn),
		HTTP: &reconciliation.HTTPProvider{
			AbacatePayBaseURL:  b.cnf.Reconciliation.AbacatePayBaseURL,
			StripeBaseURL:      b.cnf.Reconciliation.StripeBaseURL,
			MercadoPagoBaseURL: b.cnf.Reconciliation.MercadoPagoBaseURL,
			PagarMeBaseURL:     b.cnf.Reconciliation.PagarMeBaseURL,
			AsaasBaseURL:       b.cnf.Reconciliation.AsaasBaseURL,
		},
	}
	svc.Notifier = reconNotifier(b.cnf)
	billingSvc := billingServiceFromConfig(b.cnf, ds.Conn)
	if billingBlocksWorker(ctx, billingSvc) {
		return nil
	}
	report, err := svc.PullAll(ctx, reconCandidateSource(b.cnf, b.tract, reconciliation.NewPostgresStore(ds.Conn)))
	if err != nil {
		return fmt.Errorf("reconciliation pull: %w", err)
	}

	recordReconciliationMetrics(ctx, report)
	billingMeterWorker(ctx, billingSvc, report.Records)

	if report.Empty() {
		logrus.Debug("reconciliation pull: " + report.Summary())
		return nil
	}
	if len(report.Failed) > 0 {
		// A warning, not an error: the sources that worked did work, and the
		// ones that did not are named.
		logrus.Warn("reconciliation pull: " + report.Summary())
		return nil
	}
	logrus.Info("reconciliation pull: " + report.Summary())
	return nil
}

// workerCommands defines the "workers" command to start worker processes.
// The workers listen to various queues such as transaction processing, indexing, and inflight expiry.
func workerCommands(b *tractInstance) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "workers",
		Short: "start tract workers",
		Run: func(cmd *cobra.Command, args []string) {
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()

			conf, err := config.Fetch()
			if err != nil {
				logrus.Fatal("Error fetching config:", err)
			}

			if err := runWorkers(ctx, b, conf); err != nil {
				logrus.Fatal(err)
			}
		},
	}

	return cmd
}

// runWorkers starts the transaction, hot-lane (optional), and webhook worker
// servers plus the monitoring HTTP server, then blocks until ctx is canceled
// and shuts everything down gracefully. Extracted from the cobra Run closure
// so the full worker lifecycle is testable; startup failures are returned to
// the caller, which keeps the process-exit decision at the command layer.
func runWorkers(ctx context.Context, b *tractInstance, conf *config.Configuration) error {
	phClient, shutdown, err := initializeTelemetryAndObservability(context.Background(), conf)
	if err != nil {
		return err
	}
	if shutdown != nil {
		defer func() {
			tctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := shutdown(tctx); err != nil {
				logrus.Errorf("Error during shutdown: %v", err)
			}
		}()
	}
	if phClient != nil {
		defer func() { _ = phClient.Close() }()
	}

	srv, hotSrv, webhookSrv, mux, webhookMux, err := setupWorkerServers(b, conf)
	if err != nil {
		return err
	}

	monitoringSrv := startMonitoringServer(conf)

	if err := srv.Start(mux); err != nil {
		return fmt.Errorf("could not start transaction worker server: %w", err)
	}
	if hotSrv != nil {
		if err := hotSrv.Start(mux); err != nil {
			return fmt.Errorf("could not start hot transaction worker server: %w", err)
		}
	}
	if err := webhookSrv.Start(webhookMux); err != nil {
		return fmt.Errorf("could not start webhook worker server: %w", err)
	}

	reconScheduler, err := startReconPullScheduler(conf)
	if err != nil {
		return fmt.Errorf("could not start reconciliation scheduler: %w", err)
	}
	if reconScheduler != nil {
		if err := reconScheduler.Start(); err != nil {
			return fmt.Errorf("could not start reconciliation scheduler: %w", err)
		}
		logrus.Infof("Reconciliation pull scheduled: %s", conf.Queue.ReconPullSchedule)
	}

	recoveryProcessor := tract.NewQueuedTransactionRecoveryProcessor(b.tract)
	recoveryProcessor.Start(ctx)

	logrus.Info("Workers started.")

	// Wait for SIGINT/SIGTERM (or test-driven context cancellation).
	<-ctx.Done()

	logrus.Info("Shutdown signal received. Shutting down...")

	recoveryProcessor.Stop()

	if reconScheduler != nil {
		reconScheduler.Shutdown()
	}

	if monitoringSrv != nil {
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := monitoringSrv.Shutdown(sctx); err != nil {
			logrus.Errorf("monitoring shutdown error: %v", err)
		}
	}

	webhookSrv.Shutdown()
	if hotSrv != nil {
		hotSrv.Shutdown()
	}
	srv.Shutdown()

	logrus.Info("Shutdown complete.")
	return nil
}

func setupWorkerServers(b *tractInstance, conf *config.Configuration) (*asynq.Server, *asynq.Server, *asynq.Server, *asynq.ServeMux, *asynq.ServeMux, error) {
	queues := initializeQueues()
	hotQueues := initializeHotQueues()
	webhookQueues := initializeWebhookQueues()

	srv, err := initializeWorkerServer(conf, queues)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}

	var hotSrv *asynq.Server
	if conf.Queue.EnableHotLane && len(hotQueues) > 0 {
		hotSrv, err = initializeHotWorkerServer(conf, hotQueues)
		if err != nil {
			return nil, nil, nil, nil, nil, err
		}
	}

	webhookSrv, err := initializeWebhookWorkerServer(conf, webhookQueues)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}

	mux := asynq.NewServeMux()
	initializeTaskHandlers(b, mux)

	webhookMux := asynq.NewServeMux()
	initializeWebhookTaskHandlers(b, webhookMux)

	return srv, hotSrv, webhookSrv, mux, webhookMux, nil
}

func startMonitoringServer(conf *config.Configuration) *http.Server {
	connOpt, err := workerRedisConnOpt(conf)
	dashboardOK := err == nil
	if !dashboardOK {
		// Without a valid connection option the Asynq dashboard is a page that
		// answers 500 for every request. Serving health and metrics and leaving the
		// queue panel out is honest; serving a broken panel is not.
		logrus.WithError(err).
			Warn("monitoring: queue dashboard disabled, redis options unavailable")
	}

	monitoringMux := http.NewServeMux()

	monitoringMux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintf(w, `{"status": "UP", "service": "worker"}`)
	})

	if dashboardOK {
		asynqmonHandler := asynqmon.New(asynqmon.Options{
			RootPath:     "/monitoring",
			RedisConnOpt: connOpt,
		})
		monitoringMux.Handle("/monitoring/", middleware.MetricsAuthHandler(conf.Server.Secure, conf.Server.MetricsBearerToken, asynqmonHandler))
	}
	if h := trace.MetricsHandler(); h != nil {
		monitoringMux.Handle("/metrics", middleware.MetricsAuthHandler(conf.Server.Secure, conf.Server.MetricsBearerToken, h))
	}

	monitoringAddr := fmt.Sprintf(":%s", conf.Queue.MonitoringPort)
	srv := &http.Server{
		Addr:    monitoringAddr,
		Handler: monitoringMux,
	}

	go func() {
		logrus.Infof("Worker monitoring server listening on %s (health: /health, dashboard: /monitoring)", monitoringAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logrus.Fatalf("could not start monitoring server: %v", err)
		}
	}()

	return srv
}

// newReconPullEnqueuer builds the function that enqueues a per-source pull.
//
// The task id is bucketed by minute, which is the deduplication: a burst of
// payments in the same minute collapses into one pull, and the next minute is a
// fresh pull. Without it, fifty checkouts in a minute would be fifty pulls of the
// same window.
//
// A conflict is success, not failure: it means the pull is already queued, which is
// exactly what the caller wanted.
func newReconPullEnqueuer(conf *config.Configuration) (func(ctx context.Context, sourceID string) error, error) {
	if conf == nil {
		return nil, fmt.Errorf("no configuration")
	}
	connOpt, err := workerRedisConnOpt(conf)
	if err != nil {
		return nil, err
	}
	client := asynq.NewClient(connOpt)

	return func(ctx context.Context, sourceID string) error {
		payload, err := json.Marshal(reconPullTask{SourceID: sourceID})
		if err != nil {
			return err
		}
		bucket := time.Now().Unix() / 60
		task := asynq.NewTask(reconPullSourceQueue, payload,
			asynq.TaskID(fmt.Sprintf("recon-pull:%s:%d", sourceID, bucket)),
			asynq.MaxRetry(5),
		)
		if _, err := client.EnqueueContext(ctx, task); err != nil {
			if errors.Is(err, asynq.ErrTaskIDConflict) {
				// Already queued for this minute: the pull will happen.
				return nil
			}
			return err
		}
		return nil
	}, nil
}

// reconCandidateSource picks the ledger side of the match.
//
// Explicit configuration rather than a fallback: a deployment that imported a
// partial ERP file and silently fell back to the internal ledger would match
// against the wrong side and report a successful run.
func reconCandidateSource(conf *config.Configuration, t *tract.Tract, store reconciliation.Store) reconciliation.CandidateSource {
	if conf != nil && strings.EqualFold(strings.TrimSpace(conf.Reconciliation.CandidateSource), "erp") {
		return reconciliation.ERPCandidates{Store: store}
	}
	return api.LedgerCandidates{Ledger: t}
}

// recordReconciliationMetrics turns a pull report into counters.
//
// Emitted here and not in the domain: the reconciliation package returns a report,
// and this is the edge that knows a metrics library exists. A domain that imported
// one would be a domain that cannot be tested without it.
//
// Per source, not aggregate. "Three pulls failed" tells an operator that something
// is wrong; "src_abacate failed three times" tells them where to look.
func recordReconciliationMetrics(ctx context.Context, report *reconciliation.PullReport) {
	if report == nil {
		return
	}
	for _, o := range report.Outcomes {
		src := metrics.ReconSource(o.SourceID)

		result := "pulled"
		if !o.Pulled {
			result = "failed"
		}
		metrics.ReconPullTotal.Add(ctx, 1, otelmetric.WithAttributes(src,
			attribute.String("result", result)))

		if o.Records > 0 {
			metrics.ReconRecordsTotal.Add(ctx, int64(o.Records), otelmetric.WithAttributes(src,
				attribute.String("kind", "stored")))
		}
		if o.Skipped > 0 {
			metrics.ReconRecordsTotal.Add(ctx, int64(o.Skipped), otelmetric.WithAttributes(src,
				attribute.String("kind", "already_known")))
		}

		if o.Matched > 0 {
			metrics.ReconMatchTotal.Add(ctx, 1, otelmetric.WithAttributes(src,
				attribute.String("result", "matched")))
		} else if o.Pulled && o.Records > 0 {
			// Records arrived and no run happened: either the ledger is missing or
			// the match failed. Both are worth a counter of their own.
			metrics.ReconMatchTotal.Add(ctx, 1, otelmetric.WithAttributes(src,
				attribute.String("result", "not_run")))
		}

		for severity, count := range map[string]int{
			"high": o.FindingsHigh, "medium": o.FindingsMedium, "low": o.FindingsLow,
		} {
			if count > 0 {
				metrics.ReconFindingsTotal.Add(ctx, int64(count), otelmetric.WithAttributes(src,
					attribute.String("severity", severity)))
			}
		}

		if o.Notified > 0 {
			metrics.ReconNotificationTotal.Add(ctx, 1, otelmetric.WithAttributes(
				attribute.String("result", "sent")))
		}
	}
}
