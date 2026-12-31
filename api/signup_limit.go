package api

import (
	"net"
	"strings"
	"time"

	"github.com/didip/tollbooth/v7"
	"github.com/didip/tollbooth/v7/limiter"
	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/sirupsen/logrus"
)

// Each signup is an account, a key and a trial that nobody paid for, so one address
// gets a few at once and then a few per hour. The count is per process.
const (
	signupBurst   = 5
	signupPerHour = 5
)

// limitSignups refuses the requests of an address that signs up too often.
func (a Api) limitSignups() gin.HandlerFunc {
	lmt := tollbooth.NewLimiter(signupPerHour/time.Hour.Seconds(), &limiter.ExpirableOptions{
		// Longer than a spent allowance takes to fill up again, so that forgetting an
		// address gives it nothing.
		DefaultExpirationTTL: 2 * time.Hour,
	}).SetBurst(signupBurst)

	return func(c *gin.Context) {
		if lmt.LimitReached(clientNetwork(a.clientIP(c))) {
			respondCode(c, apierror.ErrGenRateLimited, "too many signups from this address; try again later", nil)
			c.Abort()
			return
		}
		c.Next()
	}
}

// trustProxies tells the router which proxies may name the client, and reports whether
// there are any. A list that cannot be read is no list.
func trustProxies(router *gin.Engine, list string) bool {
	var proxies []string
	for _, entry := range strings.Split(list, ",") {
		if entry = strings.TrimSpace(entry); entry != "" {
			proxies = append(proxies, entry)
		}
	}
	if len(proxies) == 0 {
		return false
	}
	if err := router.SetTrustedProxies(proxies); err != nil {
		logrus.WithError(err).Error("server.trusted_proxies is invalid and was ignored")
		return false
	}
	return true
}

// clientIP is the address a request came from. X-Forwarded-For counts only when the
// deployment said which proxies write it: the router trusts everybody by default, and
// a caller could then be a new address on every request.
func (a Api) clientIP(c *gin.Context) string {
	if a.clientIPHeader != "" {
		if ip := net.ParseIP(strings.TrimSpace(c.GetHeader(a.clientIPHeader))); ip != nil {
			return ip.String()
		}
	}
	if a.trustsProxies {
		return c.ClientIP()
	}
	if c.GetHeader("X-Forwarded-For") != "" {
		// Once: the header is the caller's to repeat.
		a.proxyWarning.Do(func() {
			logrus.WithField("connection_from", c.RemoteIP()).Warn("X-Forwarded-For was ignored because " +
				"server.trusted_proxies is empty. If a reverse proxy is in front of Tract, set it " +
				"(TRACT_SERVER_TRUSTED_PROXIES) to the proxy's address: until then all visitors share one " +
				"address in the sign-in and signup limits, and one of them can use them up for everybody")
		})
	}
	return c.RemoteIP()
}

// clientNetwork is what counts as one client: an IPv4 address, or the /64 that an IPv6
// customer gets as a whole.
func clientNetwork(address string) string {
	ip := net.ParseIP(address)
	if ip == nil || ip.To4() != nil {
		return address
	}
	return ip.Mask(net.CIDRMask(64, 128)).String() + "/64"
}
