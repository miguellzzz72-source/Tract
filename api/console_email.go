package api

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	authz "github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/sirupsen/logrus"
)

// Mailer sends one plain-text message to one person.
type Mailer interface {
	Send(ctx context.Context, to, subject, text string) error
}

const (
	// mailAtOnce bounds the messages being sent at the same time, and mailTimeout how
	// long one may take from the request to the mail server.
	mailAtOnce  = 8
	mailTimeout = 45 * time.Second

	// One address may ask for some links per hour, and one mailbox gets very few: the
	// person asking is not always its owner.
	linkLimitAddress = 20
	linkLimitEmail   = 4
)

// consoleMail sends the console's links. It is shared by every copy of Api.
type consoleMail struct {
	mailer Mailer
	// url is the console's public address, from the configuration. It is never taken
	// from the request: whoever makes the request would choose where the link goes.
	url    string
	slots  chan struct{}
	limits *linkLimits
	// pending lets tests wait for what was sent in the background.
	pending sync.WaitGroup
}

// WithConsoleMail lets the console confirm addresses and recover passwords by email. url
// is where people open the console, ending in "/app/".
func (a *Api) WithConsoleMail(mailer Mailer, url string) *Api {
	a.consoleMail = &consoleMail{mailer: mailer, url: url, slots: make(chan struct{}, mailAtOnce), limits: newLinkLimits()}
	return a
}

// linkLimits counts the links asked for, per process.
type linkLimits struct {
	mu             sync.Mutex
	address, email *allowance
	swept          time.Time
}

func newLinkLimits() *linkLimits {
	return &linkLimits{address: newAllowance(linkLimitAddress, linkLimitAddress), email: newAllowance(linkLimitEmail, linkLimitEmail)}
}

func (l *linkLimits) take(a *allowance, key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if now.Sub(l.swept) >= loginSweepEvery {
		l.swept = now
		for _, all := range []*allowance{l.address, l.email} {
			for k := range all.spent {
				all.add(k, now, 0)
			}
		}
	}
	if !a.left(key, now) {
		return false
	}
	a.add(key, now, 1)
	return true
}

// inBackground runs a job that ends in a message. The request does not wait: how long the
// answer takes would tell whether there was anybody to write to.
func (m *consoleMail) inBackground(job func(ctx context.Context) error) {
	select {
	case m.slots <- struct{}{}:
	default:
		logrus.Error("console: too many messages waiting for the mail server; one was dropped")
		return
	}
	m.pending.Add(1)
	go func() {
		defer func() { <-m.slots; m.pending.Done() }()
		ctx, cancel := context.WithTimeout(context.Background(), mailTimeout)
		defer cancel()
		if err := job(ctx); err != nil {
			logrus.WithError(err).Error("console: could not send a message")
		}
	}()
}

func (m *consoleMail) sendVerify(ctx context.Context, console *consoleauth.Service, user *consoleauth.User) error {
	link, err := console.NewVerifyLink(ctx, user)
	if err != nil {
		return err
	}
	return m.mailer.Send(ctx, user.Email, "Confirme seu e-mail no Tract", "Olá!\n\n"+
		"Para confirmar que este e-mail é seu, abra:\n\n"+m.url+"#/confirmar/"+link.Token+"\n\n"+
		"O link vale por 48 horas. Se você não criou uma conta no Tract, ignore esta mensagem.\n")
}

func (m *consoleMail) sendReset(ctx context.Context, console *consoleauth.Service, email string) error {
	link, err := console.NewResetLink(ctx, email)
	if errors.Is(err, consoleauth.ErrNoUser) {
		return nil
	}
	if err != nil {
		return err
	}
	return m.mailer.Send(ctx, link.User.Email, "Escolha uma nova senha no Tract", "Olá!\n\n"+
		"Alguém pediu para trocar a senha desta conta. Para escolher uma nova, abra:\n\n"+
		m.url+"#/nova-senha/"+link.Token+"\n\n"+
		"O link vale por 1 hora e funciona uma vez. Se não foi você, ignore esta mensagem: a senha continua a mesma.\n")
}

func (r consoleRoutes) requireMail(c *gin.Context) bool {
	if r.consoleMail == nil {
		respondCode(c, apierror.ErrConEmailUnavailable, "this deployment does not send email", nil)
		return false
	}
	return true
}

func respondTooManyLinks(c *gin.Context) {
	respondCode(c, apierror.ErrGenRateLimited, "too many requests; wait a while and try again", nil)
}

// ForgotConsolePassword sends a link to choose a new password. The answer is the same
// whether or not anybody has that email.
func (r consoleRoutes) ForgotConsolePassword(c *gin.Context) {
	if !r.requireMail(c) {
		return
	}
	var req consoleCredentials
	if !bindConsoleJSON(c, &req) {
		return
	}
	mail := r.consoleMail
	if !mail.limits.take(mail.limits.address, clientNetwork(r.clientIP(c))) {
		respondTooManyLinks(c)
		return
	}
	// A mailbox that got enough links gets no more, in silence: an answer would say the
	// email was asked for by somebody else too.
	if email := billing.NormalizeEmail(req.Email); billing.ValidEmail(email) && mail.limits.take(mail.limits.email, email) {
		mail.inBackground(func(ctx context.Context) error { return mail.sendReset(ctx, r.console, email) })
	}
	c.Status(http.StatusAccepted)
}

// ResetConsolePassword takes a link and the new password. It signs nobody in: the person
// does that next, with the password they just chose.
func (r consoleRoutes) ResetConsolePassword(c *gin.Context) {
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	r.useLink(c, &req, func(ctx context.Context) error {
		updated, err := r.console.ResetPassword(ctx, req.Token, req.Password)
		if err == nil {
			logrus.WithField("user_id", updated.ID).WithField("revoked_keys", len(updated.RevokedKeys)).
				Info("console: password reset by email")
			auditedAs(c, updated.User)
			r.forgetKeys(ctx, updated)
		}
		return err
	})
}

// VerifyConsoleEmail takes a link and confirms the address it was sent to.
func (r consoleRoutes) VerifyConsoleEmail(c *gin.Context) {
	var req struct {
		Token string `json:"token"`
	}
	r.useLink(c, &req, func(ctx context.Context) error { return r.console.VerifyEmail(ctx, req.Token) })
}

// useLink counts a link that does not work against the address, like a wrong password.
func (r consoleRoutes) useLink(c *gin.Context, req any, use func(ctx context.Context) error) {
	if !bindConsoleJSON(c, req) {
		return
	}
	attempt, ok := r.limits.begin(c, r.clientIP(c), "")
	if !ok {
		return
	}
	err := use(c.Request.Context())
	if !errors.Is(err, consoleauth.ErrLinkInvalid) {
		attempt.excuse()
	}
	if err != nil {
		respondConsoleError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ResendConsoleVerification sends the signed-in person another link to confirm their email.
func (r consoleRoutes) ResendConsoleVerification(c *gin.Context) {
	active, ok := requireSession(c)
	if !ok || !r.requireMail(c) {
		return
	}
	if active.User.VerifiedAt == nil {
		mail, user := r.consoleMail, active.User
		if !mail.limits.take(mail.limits.email, user.Email) {
			respondTooManyLinks(c)
			return
		}
		mail.inBackground(func(ctx context.Context) error { return mail.sendVerify(ctx, r.console, user) })
	}
	c.Status(http.StatusAccepted)
}

// refuseUnverified stops a customer who has not confirmed their email from letting others
// in, by a user or by an API key. Somebody could open an account with an address that is
// not theirs, and those would still be there when its owner takes the account over.
//
// The operator's own people are left alone: the master key vouched for the first of them.
func (a Api) refuseUnverified(c *gin.Context) bool {
	active, signedIn := authz.ConsoleSession(c)
	if a.consoleMail == nil || !signedIn || active.User.OwnerID == consoleauth.DefaultOwner || active.User.VerifiedAt != nil {
		return false
	}
	respondCode(c, apierror.ErrConEmailUnverified, "confirm your email first", nil)
	return true
}
