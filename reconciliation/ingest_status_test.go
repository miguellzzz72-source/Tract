package reconciliation

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

// contextStore refuses to write with a finished context, as a database does. The
// in-memory store does not look at it.
type contextStore struct {
	Store
	boundless bool
}

func (s *contextStore) AppendRecords(ctx context.Context, records []*Record) (int, int, error) {
	if err := ctx.Err(); err != nil {
		return 0, 0, err
	}
	return s.Store.AppendRecords(ctx, records)
}

func (s *contextStore) UpdateIngest(ctx context.Context, i *Ingest) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, ok := ctx.Deadline(); !ok {
		s.boundless = true
	}
	return s.Store.UpdateIngest(ctx, i)
}

type roundTripStub func(*http.Request) (*http.Response, error)

func (f roundTripStub) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestIngestStatusSurvivesTheContext: a pull that runs out of time has to say so. With
// the status written under the same context the row stayed "running" for ever.
func TestIngestStatusSurvivesTheContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	store := &contextStore{Store: NewMemoryStore()}
	src := httpStatementSource()
	if err := store.SaveSource(ctx, src); err != nil {
		t.Fatal(err)
	}
	svc := &Service{Store: store, HTTP: &HTTPProvider{Client: &http.Client{Transport: roundTripStub(
		func(r *http.Request) (*http.Response, error) {
			cancel()
			return nil, context.Canceled
		})}}}

	ing, err := svc.IngestHTTP(ctx, src)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want the cause", err)
	}
	stored, err := store.Ingest(t.Context(), ing.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != IngestFailed || stored.FinishedAt == nil || stored.Error == "" {
		t.Fatalf("stored ingest = %s, finished %v, error %q", stored.Status, stored.FinishedAt, stored.Error)
	}

	// The same when the time runs out right after the records were stored.
	ctx, cancel = context.WithTimeout(t.Context(), time.Hour)
	ing = &Ingest{SourceID: src.ID, Status: IngestRunning}
	if err := store.CreateIngest(ctx, ing); err != nil {
		t.Fatal(err)
	}
	store.Store = cancelAfterAppend{store.Store, cancel}
	if _, err := svc.finish(ctx, ing, []*Record{isolationRecord(src.ID, ing.ID)}, nil); err != nil {
		t.Fatalf("finish: %v", err)
	}
	if stored, err = store.Ingest(t.Context(), ing.ID); err != nil || stored.Status != IngestCompleted || stored.RecordCount != 1 {
		t.Fatalf("stored ingest = %+v, %v", stored, err)
	}
	if store.boundless {
		t.Error("the status write must have a limit of its own")
	}
}

type cancelAfterAppend struct {
	Store
	cancel context.CancelFunc
}

func (s cancelAfterAppend) AppendRecords(ctx context.Context, records []*Record) (int, int, error) {
	defer s.cancel()
	return s.Store.AppendRecords(ctx, records)
}
