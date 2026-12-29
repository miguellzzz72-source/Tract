package reconciliation

// Whose turn it is to read a PDF, and for how long. A small file can cost a few hundred
// megabytes for some seconds, so few are read at a time and never two of one account.

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrPDFBusy says that the file was not looked at. Sending it again is the way out.
var ErrPDFBusy = errors.New("reconciliation: other PDF files are being read now; send it again in a few seconds")

const (
	// MaxPDFBytes is the largest file read. A year of statements has a tenth of it.
	MaxPDFBytes = 15 << 20
	// pdfTimeLimit bounds the reading of one file, from the bytes to the proof.
	pdfTimeLimit = 10 * time.Second
)

// pdfTurns hands out the turns.
type pdfTurns struct {
	free chan struct{}
	wait time.Duration

	mu     sync.Mutex
	owners map[string]chan struct{}
	users  map[string]int
}

func newPDFTurns(files int, wait time.Duration) *pdfTurns {
	return &pdfTurns{free: make(chan struct{}, files), wait: wait, owners: map[string]chan struct{}{}, users: map[string]int{}}
}

var pdfQueue = newPDFTurns(2, 10*time.Second)

// take waits for a turn and returns what gives it back. An account waits for its own
// file first, without holding a place the others could use. No owner is a command line
// or a browser page, where there is only one.
func (q *pdfTurns) take(ctx context.Context, owner string) (release func(), err error) {
	timer := time.NewTimer(q.wait)
	defer timer.Stop()
	enter := func(place chan struct{}) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		select {
		case place <- struct{}{}:
			return nil
		default:
		}
		select {
		case place <- struct{}{}:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return ErrPDFBusy
		}
	}

	leave := func() {}
	if owner != "" {
		own := q.join(owner)
		if err := enter(own); err != nil {
			q.quit(owner)
			return nil, err
		}
		leave = func() {
			<-own
			q.quit(owner)
		}
	}
	if err := enter(q.free); err != nil {
		leave()
		return nil, err
	}
	return func() {
		<-q.free
		leave()
	}, nil
}

func (q *pdfTurns) join(owner string) chan struct{} {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.owners[owner] == nil {
		q.owners[owner] = make(chan struct{}, 1)
	}
	q.users[owner]++
	return q.owners[owner]
}

func (q *pdfTurns) quit(owner string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.users[owner]--; q.users[owner] == 0 {
		delete(q.owners, owner)
		delete(q.users, owner)
	}
}

// pdfClock is the time one file has.
type pdfClock struct {
	ctx      context.Context
	deadline time.Time
}

func startPDFClock(ctx context.Context) pdfClock {
	return pdfClock{ctx, time.Now().Add(pdfTimeLimit)}
}

// check reports whether to stop: whoever sent the file left, or its time is over.
func (c pdfClock) check() error {
	if err := c.ctx.Err(); err != nil {
		return err
	}
	if time.Now().After(c.deadline) {
		return ErrPDFTooLarge
	}
	return nil
}
