// Package pager tells the person who runs Tract, on their phone, that something waits for
// them: a new account, or a customer who says they paid.
//
// It speaks the format of ntfy, which needs no account: whoever knows the address reads the
// messages, and they pass through a server of somebody else. So a message says what happened
// and never to whom. The names are in the console, behind the sign-in.
package pager

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/miguellzzz72-source/tract/internal/netguard"
	"github.com/sirupsen/logrus"
)

const (
	timeout = 15 * time.Second
	tries   = 3
	// perHour is the most messages in an hour. Somebody creating accounts to annoy would
	// otherwise reach the operator's pocket.
	perHour = 20
	// shortest is the least a topic can have. It is the only thing that keeps others out.
	shortest = 16
)

var topicName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Pager sends the messages. A nil Pager sends nothing.
type Pager struct {
	server, topic, console string
	client                 *http.Client
	pause                  func(try int) time.Duration
	now                    func() time.Time

	mu   sync.Mutex
	sent []time.Time
	busy sync.WaitGroup
}

// New reads the address of a topic, like https://ntfy.sh/a-long-secret-name. console is where
// people open the console, for the message to lead there, and may be empty. An empty address
// answers nil. The address is a secret, so no error repeats it.
func New(address, console string, allowPrivate bool) (*Pager, error) {
	if address = strings.TrimSpace(address); address == "" {
		return nil, nil
	}
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("the address must be like https://ntfy.sh/a-long-secret-name")
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !allowPrivate) {
		return nil, errors.New("the address must start with https://")
	}
	cut := strings.LastIndex(u.Path, "/")
	topic := u.Path[cut+1:]
	if !topicName.MatchString(topic) || len(topic) < shortest {
		return nil, fmt.Errorf("the last part of the address is the secret: use at least %d letters and digits nobody would guess", shortest)
	}
	u.Path = u.Path[:cut+1]
	if _, err := netguard.ValidateURL(u.String(), nil, allowPrivate); err != nil {
		return nil, errors.New("the address is not a public one")
	}
	return &Pager{
		server: u.String(), topic: topic, console: console, now: time.Now,
		client: netguard.NewClient(netguard.Options{Timeout: timeout, AllowPrivate: allowPrivate}),
		pause:  func(try int) time.Duration { return time.Duration(try*try) * 5 * time.Second },
	}, nil
}

// Send delivers a message without making the caller wait. screen is the part of the console
// that a tap opens, like "plano". Do not put names, emails or documents in the text.
func (p *Pager) Send(title, text, screen string) {
	if p == nil {
		return
	}
	if !p.allowed() {
		logrus.WithField("title", title).Warn("pager: too many messages in an hour, this one was not sent")
		return
	}
	p.busy.Add(1)
	go func() {
		defer p.busy.Done()
		if err := p.deliver(title, text, screen); err != nil {
			logrus.WithError(err).WithField("title", title).Warn("pager: the operator was not told")
		}
	}()
}

// Wait returns when no message is on its way.
func (p *Pager) Wait() {
	if p != nil {
		p.busy.Wait()
	}
}

func (p *Pager) allowed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	for len(p.sent) > 0 && now.Sub(p.sent[0]) >= time.Hour {
		p.sent = p.sent[1:]
	}
	if len(p.sent) >= perHour {
		return false
	}
	p.sent = append(p.sent, now)
	return true
}

func (p *Pager) deliver(title, text, screen string) error {
	message := map[string]any{"topic": p.topic, "title": title, "message": text, "priority": 4}
	if p.console != "" {
		message["click"] = p.console + "#/" + screen
	}
	body, err := json.Marshal(message)
	if err != nil {
		return err
	}
	for try := 1; ; try++ {
		again, err := p.post(body)
		if err == nil || !again || try == tries {
			return err
		}
		time.Sleep(p.pause(try))
	}
}

// post says whether it is worth trying again. Its errors leave the address out.
func (p *Pager) post(body []byte) (again bool, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.server, bytes.NewReader(body))
	if err != nil {
		return false, errors.New("could not write the request")
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := p.client.Do(req)
	if err != nil {
		if cause := errors.Unwrap(err); cause != nil {
			err = cause
		}
		return true, fmt.Errorf("no answer: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	if res.StatusCode/100 != 2 {
		return res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500, fmt.Errorf("the server answered %d", res.StatusCode)
	}
	return false, nil
}
