package api

import (
	"time"

	"github.com/didip/tollbooth/v7"
	"github.com/didip/tollbooth/v7/limiter"
	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
)

// Password attempts, counted per process. An address gets fewer per hour than an email
// does, so that one attacker alone cannot use up somebody's attempts and keep them out.
const (
	loginBurst          = 10
	loginPerHourAddress = 30
	loginPerHourEmail   = 60
)

type loginLimits struct {
	address, email *limiter.Limiter
}

func newLoginLimits() *loginLimits {
	build := func(perHour float64) *limiter.Limiter {
		return tollbooth.NewLimiter(perHour/time.Hour.Seconds(), &limiter.ExpirableOptions{
			// Longer than a spent allowance takes to fill up again, so that forgetting
			// somebody gives them nothing.
			DefaultExpirationTTL: 2 * time.Hour,
		}).SetBurst(loginBurst)
	}
	return &loginLimits{address: build(loginPerHourAddress), email: build(loginPerHourEmail)}
}

// allow counts one attempt and answers 429 when there are none left. It does not depend
// on the user existing, so the answer says nothing about that.
func (l *loginLimits) allow(c *gin.Context, address, email string) bool {
	limited := l.address.LimitReached(clientNetwork(address))
	if email = billing.NormalizeEmail(email); !limited && billing.ValidEmail(email) {
		limited = l.email.LimitReached(email)
	}
	if limited {
		respondCode(c, apierror.ErrGenRateLimited, "too many attempts; wait a few minutes and try again", nil)
	}
	return !limited
}
