package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"

	"github.com/miguellzzz72-source/tract"

	"github.com/miguellzzz72-source/tract/config"

	"github.com/miguellzzz72-source/tract/model"

	"github.com/hibiken/asynq"
)

func (b *tractInstance) processTransaction(cxt context.Context, t *asynq.Task) error {
	var txn model.Transaction
	if err := json.Unmarshal(t.Payload(), &txn); err != nil {
		logrus.Error(err)
		return err
	}
	_, err := b.tract.RecordTransaction(cxt, &txn)
	if err != nil {
		return err
	}
	//todo only reject insufficient balance transaction and push the rest back for retry

	if err != nil {
		_, err := b.tract.RejectTransaction(cxt, &txn, err.Error())
		if err != nil {
			return err
		}
		err = tract.SendWebhook(tract.NewWebhook{
			Event:   "transaction.rejected",
			Payload: txn,
		})
		return err
	}

	log.Println(" [*] Transaction Processed", txn.ID)
	return nil
}

func (b *tractInstance) procesInflightExpiry(cxt context.Context, t *asynq.Task) error {
	var txnID string
	if err := json.Unmarshal(t.Payload(), &txnID); err != nil {
		logrus.Error(err)
		return err
	}

	_, err := b.tract.VoidInflightTransaction(cxt, txnID)
	if err != nil {
		return err
	}

	logrus.Printf(" [*] Inflight Transaction Expired %s", txnID)
	return nil
}

func workerCommands(b *tractInstance) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "workers",
		Short: "start tract workers",
		Run: func(cmd *cobra.Command, args []string) {
			conf, err := config.Fetch()
			if err != nil {
				log.Println("Error fetching config:", err)
				return
			}

			queues := make(map[string]int)
			queues[tract.WEBHOOK_QUEUE] = 3
			queues[tract.EXPIREDINFLIGHT_QUEUE] = 3

			for i := 1; i <= tract.NumberOfQueues; i++ {
				queueName := fmt.Sprintf("%s_%d", tract.TRANSACTION_QUEUE, i)
				queues[queueName] = 1
			}

			srv := asynq.NewServer(
				asynq.RedisClientOpt{Addr: conf.Redis.Dns},
				asynq.Config{
					Concurrency: 1,
					Queues:      queues,
				},
			)

			mux := asynq.NewServeMux()
			// Register handler for each queue
			for i := 1; i <= tract.NumberOfQueues; i++ {
				queueName := fmt.Sprintf("%s_%d", tract.TRANSACTION_QUEUE, i)
				mux.HandleFunc(queueName, b.processTransaction)
			}

			mux.HandleFunc(tract.WEBHOOK_QUEUE, tract.ProcessWebhook)
			mux.HandleFunc(tract.EXPIREDINFLIGHT_QUEUE, b.procesInflightExpiry)
			if err := srv.Run(mux); err != nil {
				log.Fatal("Error running server:", err)
			}
		},
	}

	return cmd
}
