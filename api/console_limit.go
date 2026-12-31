package api

import (
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
)

// Wrong passwords, counted per process.
//
// The limit that stops a guesser is per email and address together: somebody who knows
// an email and fails on purpose uses up their own attempts, not its owner's. The other
// two only slow down whoever spreads the guesses, over many emails or many addresses.
const (
	loginBurst   = 10
	loginPerHour = 30
	// How many failures at once, and how many come back per hour.
	loginLimitAddress = 100
	loginLimitEmail   = 1000
	codeLimitEmail    = 20

	loginKnownFor   = 30 * 24 * time.Hour
	loginSweepEvery = 10 * time.Minute
)

// allowance is how many failures each key may still have. It keeps only the keys that
// have failed lately.
type allowance struct {
	burst, perHour float64
	spent          map[string]spending
}

type spending struct {
	failures float64
	at       time.Time
}

func newAllowance(burst, perHour float64) *allowance {
	return &allowance{burst: burst, perHour: perHour, spent: map[string]spending{}}
}

func (a *allowance) failures(key string, now time.Time) float64 {
	s, ok := a.spent[key]
	if !ok {
		return 0
	}
	return max(0, s.failures-now.Sub(s.at).Hours()*a.perHour)
}

func (a *allowance) left(key string, now time.Time) bool {
	return a.failures(key, now)+1 <= a.burst
}

func (a *allowance) add(key string, now time.Time, n float64) {
	if total := a.failures(key, now) + n; total > 0 {
		a.spent[key] = spending{failures: total, at: now}
	} else {
		delete(a.spent, key)
	}
}

type loginLimits struct {
	mu                   sync.Mutex
	now                  func() time.Time
	pair, address, email *allowance
	// code counts wrong second factors per email, whatever the address: only somebody who
	// already has the password gets to spend it, and six digits need a low limit.
	code *allowance
	// known is when an email last signed in from an address. The limit per email does
	// not apply there: enough addresses can always reach it, and would otherwise keep
	// people out of the place they work from.
	known map[string]time.Time
	swept time.Time
}

func newLoginLimits() *loginLimits {
	return &loginLimits{
		now:     time.Now,
		pair:    newAllowance(loginBurst, loginPerHour),
		address: newAllowance(loginLimitAddress, loginLimitAddress),
		email:   newAllowance(loginLimitEmail, loginLimitEmail),
		code:    newAllowance(codeLimitEmail, codeLimitEmail),
		known:   map[string]time.Time{},
	}
}

// loginAttempt is an attempt in progress. It counts as a failure from the start and
// until it is excused, so that many at once do not all see the same allowance.
type loginAttempt struct {
	limits               *loginLimits
	address, email, pair string
}

// begin starts an attempt, or answers 429 when there are none left. It does not depend
// on the user existing, so the answer says nothing about that.
func (l *loginLimits) begin(c *gin.Context, address, email string) (*loginAttempt, bool) {
	attempt, ok := l.reserve(address, email)
	if !ok {
		respondCode(c, apierror.ErrGenRateLimited, "too many attempts; wait a few minutes and try again", nil)
	}
	return attempt, ok
}

func (l *loginLimits) reserve(address, email string) (*loginAttempt, bool) {
	at := &loginAttempt{limits: l, address: clientNetwork(address)}
	if email = billing.NormalizeEmail(email); billing.ValidEmail(email) {
		at.email, at.pair = email, email+" "+at.address
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)
	if !l.address.left(at.address, now) {
		return nil, false
	}
	if at.email != "" {
		_, known := l.known[at.pair]
		if !l.pair.left(at.pair, now) || (!known && !l.email.left(at.email, now)) {
			return nil, false
		}
	}
	l.count(at, now, 1)
	return at, true
}

func (l *loginLimits) count(at *loginAttempt, now time.Time, n float64) {
	l.address.add(at.address, now, n)
	if at.email != "" {
		l.pair.add(at.pair, now, n)
		l.email.add(at.email, now, n)
	}
}

func (l *loginLimits) codeLeft(email string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.code.left(billing.NormalizeEmail(email), l.now())
}

func (l *loginLimits) wrongCode(email string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.code.add(billing.NormalizeEmail(email), l.now(), 1)
}

// sweep forgets what no longer limits anybody.
func (l *loginLimits) sweep(now time.Time) {
	if now.Sub(l.swept) < loginSweepEvery {
		return
	}
	l.swept = now
	for _, a := range []*allowance{l.address, l.pair, l.email, l.code} {
		for key := range a.spent {
			a.add(key, now, 0)
		}
	}
	for key, at := range l.known {
		if now.Sub(at) > loginKnownFor {
			delete(l.known, key)
		}
	}
}

// excuse gives the attempt back: nobody guessed wrong.
func (at *loginAttempt) excuse() { at.close(false) }

// succeed gives the attempt back and remembers where the person signs in from.
func (at *loginAttempt) succeed() { at.close(true) }

func (at *loginAttempt) close(signedIn bool) {
	l := at.limits
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.count(at, now, -1)
	if signedIn && at.email != "" {
		l.known[at.pair] = now
	}
}
