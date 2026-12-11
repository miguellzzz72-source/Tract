package paymentevents

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrProjectionBusy means another worker holds the projection lock, so this run
// did nothing. It is not a failure: the next tick will pick the batch up.
var ErrProjectionBusy = errors.New("payment projection is already running")

// ProjectionReport summarizes one projection run.
type ProjectionReport struct {
	Pending   int
	Projected int
	Skipped   int
	Failed    int
	Errors    []error
}

// Project applies pending webhook deliveries to the per-resource state.
//
// It does not move money. A delivery with no normalized state is only marked as
// processed; a recognized delivery without resource ids is a failure, not a
// silent skip, because marking it processed would lose the state forever. A
// failure increments the event's attempt counter and leaves it pending, so a
// genuinely broken delivery is quarantined after maxAttempts instead of starving
// newer events.
func Project(ctx context.Context, store Store, batch, maxAttempts int, now time.Time) (ProjectionReport, error) {
	if batch <= 0 {
		batch = DefaultBatch
	}
	if maxAttempts <= 0 {
		maxAttempts = DefaultMaxAttempts
	}
	// Two workers projecting the same batch is not harmful to the data — the
	// upsert is idempotent — but it doubles the attempt counter on failure and
	// quarantines a poison event in half the time. The lock makes the run
	// exclusive instead of merely harmless.
	acquired, lockErr := store.TryLock(ctx)
	if lockErr != nil {
		return ProjectionReport{}, fmt.Errorf("payment projection lock: %w", lockErr)
	}
	if !acquired {
		return ProjectionReport{}, ErrProjectionBusy
	}
	defer func() {
		// The context may be cancelled by the time we get here; releasing the
		// lock must not depend on it, or the lock outlives the run.
		_ = store.Unlock(context.WithoutCancel(ctx))
	}()

	records, err := store.Pending(ctx, batch, maxAttempts)
	if err != nil {
		return ProjectionReport{}, fmt.Errorf("pending payment events: %w", err)
	}

	report := ProjectionReport{Pending: len(records)}
	fail := func(rec Record, cause error) {
		report.Failed++
		if len(report.Errors) < 10 {
			report.Errors = append(report.Errors, fmt.Errorf("%s/%s: %w", rec.Provider, rec.EventID, cause))
		}
		if err := store.RecordFailure(ctx, rec.Provider, rec.EventID, cause.Error()); err != nil {
			report.Errors = append(report.Errors,
				fmt.Errorf("record failure for %s/%s: %w", rec.Provider, rec.EventID, err))
		}
	}

	for _, rec := range records {
		if !rec.Recognized || rec.State == "" {
			if err := store.MarkProcessed(ctx, rec.Provider, rec.EventID, now); err != nil {
				fail(rec, err)
				continue
			}
			report.Skipped++
			continue
		}
		if len(rec.ResourceIDs) == 0 {
			fail(rec, fmt.Errorf("recognized event has no resource ids"))
			continue
		}

		applied := true
		for _, id := range rec.ResourceIDs {
			err := store.ApplyState(ctx, StateRecord{
				Provider:   rec.Provider,
				ResourceID: id,
				State:      rec.State,
				EventType:  rec.Type,
				EventID:    rec.EventID,
				UpdatedAt:  now,
			})
			if err != nil {
				fail(rec, err)
				applied = false
				break
			}
		}
		if !applied {
			continue
		}
		if err := store.MarkProcessed(ctx, rec.Provider, rec.EventID, now); err != nil {
			fail(rec, err)
			continue
		}
		report.Projected++
	}
	return report, nil
}
