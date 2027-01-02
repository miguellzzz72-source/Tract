package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/database"
	"github.com/miguellzzz72-source/tract/internal/push"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
)

// dailyNoticeTask tells the people who asked how the day stands. See internal/push.
const dailyNoticeTask = "new:daily-notice"

// newDailyNoticeTask is tried a few times and not for days: an old notice is worth nothing.
func newDailyNoticeTask() *asynq.Task {
	return asynq.NewTask(dailyNoticeTask, nil, asynq.Queue(backgroundQueue), asynq.MaxRetry(4), asynq.Timeout(10*time.Minute))
}

// notices builds what sends to the phones. The address of the console is who to write to.
func notices(conf *config.Configuration) (*push.Service, error) {
	ds, err := database.GetDBConnection(conf)
	if err != nil || ds == nil {
		return nil, fmt.Errorf("notices: no database: %w", err)
	}
	sso, err := consoleSSOFromConfig(conf)
	if err != nil {
		return nil, err
	}
	return push.NewService(push.NewPostgresStore(ds.Conn), push.Config{Contact: sso.ConsoleURL}), nil
}

func (b *tractInstance) sendDailyNotices(ctx context.Context, _ *asynq.Task) error {
	service, err := notices(b.cnf)
	if err != nil {
		return err
	}
	ds, err := database.GetDBConnection(b.cnf)
	if err != nil || ds == nil {
		return fmt.Errorf("daily notice: no database: %w", err)
	}
	return dailyNotices(ctx, service, reconciliation.NewPostgresStores(ds.Conn), time.Now())
}

// dailyNotices goes through the accounts. One that fails does not keep the others waiting, and
// who already had the notice does not get it again when the task is repeated.
func dailyNotices(ctx context.Context, service *push.Service, stores reconciliation.Stores, now time.Time) error {
	day, since := push.Day(now)
	owners, err := service.Owners(ctx, day)
	if err != nil {
		return err
	}
	var errs []error
	sent := 0
	for _, owner := range owners {
		today, err := stores.For(owner).Today(ctx, since)
		if err != nil {
			errs = append(errs, fmt.Errorf("account %s: %w", owner, err))
			continue
		}
		if !today.Anything() {
			continue
		}
		n, err := service.Daily(ctx, owner, day, func(showMoney bool) push.Message {
			m, _ := push.DailyMessage(today, showMoney)
			return m
		})
		sent += n
		if err != nil {
			errs = append(errs, fmt.Errorf("account %s: %w", owner, err))
		}
	}
	if sent > 0 {
		logrus.WithField("sent", sent).Info("daily notice: sent")
	}
	return errors.Join(errs...)
}
