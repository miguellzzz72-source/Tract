// Package webhooks tells the systems of an account what happened in it.
//
// An account says where and about what. Each event becomes one delivery for each address that
// wants it, kept in the database before anything is sent, so what could not be sent is there
// to be tried again and to be looked at. The format is the one of standardwebhooks.com, which
// has libraries that check the signature in every language.
//
// The operator's own notices are somewhere else, in internal/hooks and in the configuration:
// those are signed with the key of the server and see everybody's movements.
package webhooks

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/miguellzzz72-source/tract/internal/netguard"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
)

// What may be told. The names are a promise to who listens: one may come, and none may change.
const (
	ReconciliationCompleted = reconciliation.EventCompleted
	ReconciliationClosed    = reconciliation.EventClosed
	SourceFailed            = reconciliation.EventSourceFailed
	TransactionApplied      = "transaction.applied"
	TransactionInflight     = "transaction.inflight"
	TransactionVoid         = "transaction.void"
	TransactionRejected     = "transaction.rejected"
	BatchCompleted          = "transaction_batch.completed"
	BatchFailed             = "transaction_batch.failed"

	// Test is sent when somebody asks for it, whatever the address wants.
	Test = "webhook.test"
)

// Events are the ones an address may ask for, in the order people read them.
var Events = []string{ReconciliationCompleted, ReconciliationClosed, SourceFailed, TransactionApplied, TransactionInflight,
	TransactionVoid, TransactionRejected, BatchCompleted, BatchFailed}

const (
	// MaxPerAccount is how many addresses an account may have.
	MaxPerAccount = 5
	// Kept is how long a delivery can be looked at.
	Kept = 30 * 24 * time.Hour

	maxURL, maxDescription = 2000, 120
	// maxPayload bounds what one event carries. Everything else is a question to the API.
	maxPayload = 64 << 10
	// wantsLast is how long the answer to "who wants this?" serves. Most accounts want nothing,
	// and a transaction must not cost a query to find out.
	wantsLast = 30 * time.Second

	secretPrefix = "whsec_"
)

var (
	ErrNotFound = errors.New("webhook not found")
	ErrInvalid  = errors.New("invalid webhook")
	ErrLimit    = fmt.Errorf("an account may have at most %d webhooks", MaxPerAccount)
)

// Webhook is an address of an account, and what it wants to hear.
type Webhook struct {
	ID          string   `json:"webhook_id"`
	OwnerID     string   `json:"-"`
	URL         string   `json:"url"`
	Description string   `json:"description"`
	Events      []string `json:"events"`
	Active      bool     `json:"active"`
	// GaveUpAt is when Tract turned it off by itself, after days without an answer.
	GaveUpAt *time.Time `json:"gave_up_at"`
	// FailingSince is the first failure since the last success.
	FailingSince *time.Time `json:"failing_since"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	// sealed is the signing secret, as it is stored.
	sealed string
}

func (w *Webhook) wants(event string) bool {
	return w.Active && slices.Contains(w.Events, event)
}

// What becomes of a delivery.
const (
	Pending   = "pending"
	Delivered = "delivered"
	Failed    = "failed"
)

// Delivery is one event for one address.
type Delivery struct {
	ID        string `json:"delivery_id"`
	WebhookID string `json:"webhook_id"`
	EventID   string `json:"event_id"`
	Event     string `json:"event"`
	Status    string `json:"status"`
	Attempts  int    `json:"attempts"`
	// Response is the HTTP status of the last answer, or zero when there was none, and Problem
	// one word for what went wrong.
	Response int        `json:"response"`
	Problem  string     `json:"problem"`
	NextAt   *time.Time `json:"next_at"`
	LastAt   *time.Time `json:"last_at"`
	// CreatedAt is when it happened.
	CreatedAt time.Time `json:"created_at"`
	// Payload is the body that is sent, to the byte: the signature is over it.
	Payload json.RawMessage `json:"payload,omitempty"`
}

// Store keeps the addresses and the deliveries.
type Store interface {
	// Create stores an address unless the account has limit already, when it answers ErrLimit.
	Create(ctx context.Context, w *Webhook, limit int) error
	List(ctx context.Context, ownerID string) ([]*Webhook, error)
	// Get finds an address of an account, or ErrNotFound.
	Get(ctx context.Context, ownerID, id string) (*Webhook, error)
	// Update changes what somebody decides about an address, or answers ErrNotFound. What was on
	// its way to one that is off stops there.
	Update(ctx context.Context, w *Webhook) error
	Delete(ctx context.Context, ownerID, id string) (*Webhook, error)

	AddDeliveries(ctx context.Context, list []*Delivery) error
	// Deliveries lists the ones of an address, the newest first and without their payload.
	// before is the last one already seen.
	Deliveries(ctx context.Context, webhookID, status, before string, limit int) ([]*Delivery, error)
	// Delivery finds one of an address of an account, or ErrNotFound.
	Delivery(ctx context.Context, ownerID, webhookID, id string) (*Delivery, error)
	// Claim takes attempt number attempt of a pending delivery, so that nobody else makes it, and
	// says where it goes. ErrNotFound means there is nothing to do: it was made, or the address
	// is off or gone.
	Claim(ctx context.Context, id string, attempt int, now time.Time) (*Delivery, *Webhook, error)
	// Settle writes what came of an attempt, in the delivery and in its address.
	Settle(ctx context.Context, d *Delivery, w *Webhook) error
	// Retry makes a delivery pending again, with its attempts counted from zero.
	Retry(ctx context.Context, id string, now time.Time) error
	// Overdue lists the pending ones that should have been tried before a moment.
	Overdue(ctx context.Context, before time.Time, limit int) ([]*Delivery, error)
	Prune(ctx context.Context, before time.Time) (int64, error)
}

// Enqueue asks for an attempt after a while. Asking twice for the same one is one attempt.
type Enqueue func(ctx context.Context, webhookID, deliveryID string, attempt int, in time.Duration) error

// Config adjusts the service. The zero value is what production uses.
type Config struct {
	Enqueue Enqueue
	Now     func() time.Time
	// AllowPrivate accepts http and addresses of a private network. Turn it on only when every
	// account of the deployment is trusted: they choose the address.
	AllowPrivate bool
	// Transport replaces the network, for tests.
	Transport http.RoundTripper
}

// Service is a nil-safe announcer and the manager of the addresses.
type Service struct {
	store  Store
	cfg    Config
	now    func() time.Time
	client *http.Client
	mu     sync.Mutex
	wanted map[string]wanted
	busy   map[string]int
	slow   map[string]bool
}

type wanted struct {
	list []*Webhook
	at   time.Time
}

// NewService builds the service on a store.
func NewService(store Store, cfg Config) *Service {
	s := &Service{store: store, cfg: cfg, now: cfg.Now, wanted: map[string]wanted{}, busy: map[string]int{}, slow: map[string]bool{}}
	if s.now == nil {
		s.now = time.Now
	}
	s.client = netguard.NewClient(netguard.Options{Timeout: attemptTimeout, AllowPrivate: cfg.AllowPrivate, Transport: cfg.Transport})
	// Following a redirect would send what is signed for one address to another.
	s.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return s
}

// Change is what somebody decides about an address. Nil leaves a field as it is.
type Change struct {
	URL         *string
	Description *string
	Events      *[]string
	Active      *bool
}

func (s *Service) apply(w *Webhook, change Change) error {
	if change.URL != nil {
		at, err := netguard.ValidateURL(strings.TrimSpace(*change.URL), nil, s.cfg.AllowPrivate)
		if err != nil || len(*change.URL) > maxURL {
			return fmt.Errorf("%w: url must be a public https address", ErrInvalid)
		}
		// A name of this machine or of a local network is refused when it is called. Here it is a
		// mistake somebody can still fix.
		local := !strings.Contains(at.Hostname(), ".") || strings.HasSuffix(at.Hostname(), ".localhost") || strings.HasSuffix(at.Hostname(), ".local")
		if at.User != nil || at.Fragment != "" || ((at.Scheme != "https" || local) && !s.cfg.AllowPrivate) {
			return fmt.Errorf("%w: url must be a public https address, without a user or a #", ErrInvalid)
		}
		w.URL = at.String()
	}
	if change.Description != nil {
		text := strings.TrimSpace(*change.Description)
		if utf8.RuneCountInString(text) > maxDescription || !utf8.ValidString(text) || strings.ContainsFunc(text, func(r rune) bool { return !unicode.IsPrint(r) }) {
			return fmt.Errorf("%w: description must be one line of at most %d characters", ErrInvalid, maxDescription)
		}
		w.Description = text
	}
	if change.Events != nil {
		events := []string{}
		for _, event := range Events {
			if slices.Contains(*change.Events, event) {
				events = append(events, event)
			}
		}
		for _, event := range *change.Events {
			if !slices.Contains(Events, event) {
				return fmt.Errorf("%w: there is no event %q", ErrInvalid, event)
			}
		}
		if len(events) == 0 {
			return fmt.Errorf("%w: events needs at least one", ErrInvalid)
		}
		w.Events = events
	}
	if change.Active != nil {
		if *change.Active && !w.Active {
			w.GaveUpAt, w.FailingSince = nil, nil
		}
		w.Active = *change.Active
	}
	w.UpdatedAt = s.now().UTC()
	return nil
}

func newSecret() (plain, sealed string, err error) {
	var b [32]byte
	_, _ = rand.Read(b[:])
	plain = secretPrefix + base64.StdEncoding.EncodeToString(b[:])
	sealed, err = reconciliation.SealForStorage(plain)
	return plain, sealed, err
}

// Create adds an address. The secret that signs what goes to it is shown this once.
func (s *Service) Create(ctx context.Context, ownerID string, change Change) (w *Webhook, secret string, err error) {
	if change.URL == nil || change.Events == nil {
		return nil, "", fmt.Errorf("%w: url and events are required", ErrInvalid)
	}
	secret, sealed, err := newSecret()
	if err != nil {
		return nil, "", fmt.Errorf("webhooks: %w", err)
	}
	w = &Webhook{ID: "whk_" + rand.Text(), OwnerID: ownerID, Active: true, CreatedAt: s.now().UTC(), sealed: sealed}
	if err := s.apply(w, change); err != nil {
		return nil, "", err
	}
	if err := s.store.Create(ctx, w, MaxPerAccount); err != nil {
		return nil, "", err
	}
	s.forget(ownerID)
	return w, secret, nil
}

// List answers with the addresses of an account.
func (s *Service) List(ctx context.Context, ownerID string) ([]*Webhook, error) {
	return s.store.List(ctx, ownerID)
}

// Get finds an address of an account.
func (s *Service) Get(ctx context.Context, ownerID, id string) (*Webhook, error) {
	return s.store.Get(ctx, ownerID, id)
}

// Update changes an address. Turning it on again forgets that it was failing.
func (s *Service) Update(ctx context.Context, ownerID, id string, change Change) (*Webhook, error) {
	w, err := s.store.Get(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if err := s.apply(w, change); err != nil {
		return nil, err
	}
	defer s.forget(ownerID)
	return w, s.store.Update(ctx, w)
}

// RenewSecret replaces the secret. What is sent from now on is signed with the new one.
func (s *Service) RenewSecret(ctx context.Context, ownerID, id string) (w *Webhook, secret string, err error) {
	if w, err = s.store.Get(ctx, ownerID, id); err != nil {
		return nil, "", err
	}
	if secret, w.sealed, err = newSecret(); err != nil {
		return nil, "", fmt.Errorf("webhooks: %w", err)
	}
	w.UpdatedAt = s.now().UTC()
	return w, secret, s.store.Update(ctx, w)
}

// Delete forgets an address and its deliveries.
func (s *Service) Delete(ctx context.Context, ownerID, id string) (*Webhook, error) {
	defer s.forget(ownerID)
	return s.store.Delete(ctx, ownerID, id)
}

func (s *Service) forget(ownerID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.wanted, ownerID)
}

// Wanted says whether any address of an account wants an event. It is how a caller avoids
// preparing what nobody will read.
func (s *Service) Wanted(ctx context.Context, ownerID, event string) bool {
	return s != nil && len(s.listening(ctx, ownerID, event)) > 0
}

func (s *Service) listening(ctx context.Context, ownerID, event string) []*Webhook {
	now := s.now()
	s.mu.Lock()
	known, ok := s.wanted[ownerID]
	s.mu.Unlock()
	if !ok || now.Sub(known.at) > wantsLast {
		list, err := s.store.List(ctx, ownerID)
		if err != nil {
			logrus.WithError(err).WithField("owner_id", ownerID).Error("webhooks: could not read who listens; an event was not sent")
			return nil
		}
		known = wanted{list, now}
		s.mu.Lock()
		if len(s.wanted) >= 10_000 {
			clear(s.wanted)
		}
		s.wanted[ownerID] = known
		s.mu.Unlock()
	}
	var out []*Webhook
	for _, w := range known.list {
		if w.wants(event) {
			out = append(out, w)
		}
	}
	return out
}

// body is what is sent, the same for every event.
type body struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Data      any       `json:"data"`
}

// Announce tells an account that something happened. It happened already, so a failure is an
// error in the log and not for the caller, and the caller giving up does not stop it.
func (s *Service) Announce(ctx context.Context, ownerID, event string, data any) {
	if s == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	listening := s.listening(ctx, ownerID, event)
	if len(listening) == 0 {
		return
	}
	if _, err := s.send(ctx, listening, ownerID, event, data); err != nil {
		logrus.WithError(err).WithFields(logrus.Fields{"owner_id": ownerID, "event": event}).Error("webhooks: an event was not sent")
	}
}

func (s *Service) send(ctx context.Context, to []*Webhook, ownerID, event string, data any) ([]*Delivery, error) {
	now := s.now().UTC()
	content := body{ID: "evt_" + rand.Text(), Type: event, Timestamp: now.Truncate(time.Millisecond), Data: data}
	payload, err := json.Marshal(content)
	if err != nil {
		return nil, err
	}
	// Names are stored under the account's own, and nobody in it knows them like that.
	if reconciliation.DefaultOwner != ownerID {
		payload = []byte(strings.ReplaceAll(string(payload), ownerID+":", ""))
	}
	if len(payload) > maxPayload {
		return nil, fmt.Errorf("the event has %d bytes, and may have %d", len(payload), maxPayload)
	}
	list := make([]*Delivery, 0, len(to))
	for _, w := range to {
		list = append(list, &Delivery{ID: "whd_" + rand.Text(), WebhookID: w.ID, EventID: content.ID, Event: event, Status: Pending,
			NextAt: &now, CreatedAt: now, Payload: payload})
	}
	if err := s.store.AddDeliveries(ctx, list); err != nil {
		return nil, err
	}
	for _, d := range list {
		// It is stored. If the queue does not take it, Rescue finds it later.
		if err := s.enqueue(ctx, d, 0); err != nil {
			logrus.WithError(err).WithField("delivery_id", d.ID).Warn("webhooks: the queue did not take a delivery; it will be tried later")
		}
	}
	return list, nil
}

func (s *Service) enqueue(ctx context.Context, d *Delivery, in time.Duration) error {
	if s.cfg.Enqueue == nil {
		return errors.New("there is no queue")
	}
	return s.cfg.Enqueue(ctx, d.WebhookID, d.ID, d.Attempts, in)
}

// SendTest sends an event to one address, for somebody to see that it arrives.
func (s *Service) SendTest(ctx context.Context, ownerID, id string) (*Delivery, error) {
	w, err := s.store.Get(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if !w.Active {
		return nil, fmt.Errorf("%w: turn it on first", ErrInvalid)
	}
	list, err := s.send(ctx, []*Webhook{w}, ownerID, Test, map[string]string{"message": "Se você está lendo isto, os avisos do Tract chegam aqui."})
	if err != nil {
		return nil, err
	}
	return list[0], nil
}

// Deliveries lists what was sent to an address.
func (s *Service) Deliveries(ctx context.Context, ownerID, id, status, before string, limit int) ([]*Delivery, error) {
	if _, err := s.store.Get(ctx, ownerID, id); err != nil {
		return nil, err
	}
	switch status {
	case "", Pending, Delivered, Failed:
	default:
		return nil, fmt.Errorf("%w: status must be pending, delivered or failed", ErrInvalid)
	}
	return s.store.Deliveries(ctx, id, status, before, limit)
}

// Delivery finds one, with what was sent.
func (s *Service) Delivery(ctx context.Context, ownerID, webhookID, id string) (*Delivery, error) {
	return s.store.Delivery(ctx, ownerID, webhookID, id)
}

// Resend tries a delivery again from the start. The event keeps its id, so that whoever got it
// already knows.
func (s *Service) Resend(ctx context.Context, ownerID, webhookID, id string) (*Delivery, error) {
	w, err := s.store.Get(ctx, ownerID, webhookID)
	if err != nil {
		return nil, err
	}
	if !w.Active {
		return nil, fmt.Errorf("%w: turn it on first", ErrInvalid)
	}
	d, err := s.store.Delivery(ctx, ownerID, webhookID, id)
	if err != nil {
		return nil, err
	}
	if d.Status == Pending && d.Attempts == 0 {
		return d, nil // It is about to go.
	}
	now := s.now().UTC()
	if err := s.store.Retry(ctx, id, now); err != nil {
		return nil, err
	}
	d.Status, d.Attempts, d.NextAt = Pending, 0, &now
	return d, s.enqueue(ctx, d, 0)
}
