package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/database"
	"github.com/miguellzzz72-source/tract/internal/webhooks"
	"github.com/sirupsen/logrus"
)

const (
	// accountWebhookQueue carries what goes to the systems of the accounts. It is its own, so a
	// customer whose server is slow waits behind nobody and holds nobody's search index.
	accountWebhookQueue = "new:account-webhooks"
	accountWebhookTask  = "new:account-webhook"
)

type accountWebhookJob struct {
	WebhookID  string `json:"webhook_id"`
	DeliveryID string `json:"delivery_id"`
	Attempt    int    `json:"attempt"`
}

// accountWebhooks builds the service on the database and a queue of its own.
func accountWebhooks(conf *config.Configuration) (*webhooks.Service, error) {
	ds, err := database.GetDBConnection(conf)
	if err != nil || ds == nil {
		return nil, fmt.Errorf("account webhooks: no database: %w", err)
	}
	connOpt, err := workerRedisConnOpt(conf)
	if err != nil {
		return nil, fmt.Errorf("account webhooks: %w", err)
	}
	client := asynq.NewClient(connOpt)
	return webhooks.NewService(webhooks.NewPostgresStore(ds.Conn), webhooks.Config{
		AllowPrivate: conf.Notification.AllowPrivateTargets,
		Enqueue: func(ctx context.Context, webhookID, deliveryID string, attempt int, in time.Duration) error {
			payload, err := json.Marshal(accountWebhookJob{webhookID, deliveryID, attempt})
			if err != nil {
				return err
			}
			_, err = client.EnqueueContext(ctx, asynq.NewTask(accountWebhookTask, payload, asynq.Queue(accountWebhookQueue),
				asynq.TaskID(fmt.Sprintf("account-webhook:%s:%d", deliveryID, attempt)), asynq.ProcessIn(in), asynq.MaxRetry(20)))
			if errors.Is(err, asynq.ErrTaskIDConflict) {
				return nil // It is waiting already.
			}
			return err
		},
	}), nil
}

// sendAccountWebhook makes one attempt. What comes back as an error is this server's problem.
func (b *tractInstance) sendAccountWebhook(ctx context.Context, task *asynq.Task) error {
	var job accountWebhookJob
	if err := json.Unmarshal(task.Payload(), &job); err != nil {
		return fmt.Errorf("account webhooks: %w: %w", err, asynq.SkipRetry)
	}
	if b.webhooks == nil {
		return errors.New("account webhooks: no database")
	}
	return b.webhooks.Attempt(ctx, job.WebhookID, job.DeliveryID, job.Attempt)
}

// rescueAccountWebhooks tries what was left behind, when the worker starts and once a day.
func (b *tractInstance) rescueAccountWebhooks(ctx context.Context) {
	if b.webhooks == nil {
		return
	}
	if err := b.webhooks.Rescue(ctx); err != nil {
		logrus.WithError(err).Warn("account webhooks: could not look for what was left behind")
	}
}

// startAccountWebhooks gives the worker what sends, and lets the ledger of this process announce.
func (b *tractInstance) startAccountWebhooks(conf *config.Configuration) {
	service, err := accountWebhooks(conf)
	if err != nil {
		logrus.WithError(err).Error("the systems of the accounts will not be told what happens")
		return
	}
	b.webhooks = service
	b.tract.AnnounceTo(service)
	go b.rescueAccountWebhooks(context.Background())
}
