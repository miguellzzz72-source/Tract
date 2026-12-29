package reconciliation

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"
)

func TestPDFTurns(t *testing.T) {
	ctx := context.Background()
	q := newPDFTurns(2, 50*time.Millisecond)
	take := func(owner string) func() {
		t.Helper()
		done, err := q.take(ctx, owner)
		if err != nil {
			t.Fatalf("%q: %v", owner, err)
		}
		return done
	}

	// One account never has two, and what waits for it leaves the place to others.
	first := take("a")
	if _, err := q.take(ctx, "a"); !errors.Is(err, ErrPDFBusy) {
		t.Errorf("a second file of the account: %v", err)
	}
	second := take("b")
	if _, err := q.take(ctx, "c"); !errors.Is(err, ErrPDFBusy) || errors.Is(err, ErrPDFTooLarge) {
		t.Errorf("no place left: %v", err)
	}
	gone, cancel := context.WithCancel(ctx)
	cancel()
	start := time.Now()
	if _, err := q.take(gone, "c"); !errors.Is(err, context.Canceled) || time.Since(start) > 40*time.Millisecond {
		t.Errorf("whoever left still waits: %v after %v", err, time.Since(start))
	}

	// A turn given back goes to who waits.
	q.wait = 5 * time.Second
	got := make(chan error, 1)
	go func() {
		done, err := q.take(ctx, "a")
		if err == nil {
			done()
		}
		got <- err
	}()
	first()
	if err := <-got; err != nil {
		t.Errorf("after the first ended: %v", err)
	}
	second()
	take("")()
	if len(q.owners) != 0 || len(q.users) != 0 || len(q.free) != 0 {
		t.Errorf("left behind: %v %v %d", q.owners, q.users, len(q.free))
	}
}

// The turn is held to the end, and the time runs out in the table as in the text.
func TestPDFClockCoversTheTable(t *testing.T) {
	pages, err := readPDFText(testClock(), threeLayouts()["one amount"])
	if err != nil {
		t.Fatal(err)
	}
	over := pdfClock{context.Background(), time.Now().Add(-time.Second)}
	if _, err := readPDFTable(over, pages, nil); !errors.Is(err, ErrPDFTooLarge) {
		t.Errorf("out of time: %v", err)
	}
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := readPDFText(startPDFClock(gone), threeLayouts()["one amount"]); !errors.Is(err, context.Canceled) {
		t.Errorf("whoever sent it left: %v", err)
	}
}

// A file that did not get its turn was not looked at, so there is no failed ingest.
func TestIngestPDFWaitingLeavesNothing(t *testing.T) {
	store := NewMemoryStore()
	src := &Source{ID: "s", Name: "banco", Kind: KindFile, Currency: "BRL", Precision: 100, Active: true}
	if err := store.SaveSource(context.Background(), src); err != nil {
		t.Fatal(err)
	}
	done, err := pdfQueue.take(context.Background(), "acct_busy")
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	svc := &Service{Store: store, Owner: "acct_busy"}
	if ing, err := svc.IngestFile(ctx, src, bytes.NewReader(threeLayouts()["one amount"]), "pdf"); ing != nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("same account: %+v, %v", ing, err)
	}
	if ings, err := store.Ingests(context.Background(), src.ID, "", 10, 0); err != nil || len(ings) != 0 {
		t.Errorf("ingests = %v, %v", ings, err)
	}
	// Another account goes on.
	svc.Owner = "acct_other"
	if ing, err := svc.IngestFile(context.Background(), src, bytes.NewReader(threeLayouts()["one amount"]), "pdf"); err != nil || ing.RecordCount != 3 {
		t.Errorf("another account: %+v, %v", ing, err)
	}
}
