// Package push sends notices to the phones and browsers of the people of an account.
//
// It is Web Push: the browser gives an address at the company that made it, and the message
// goes there sealed for that browser. There is no service of ours or of somebody else in the
// middle, nothing to pay, and no app to install.
package push

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/miguellzzz72-source/tract/internal/netguard"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

var (
	ErrNotFound = errors.New("device not found")
	ErrInvalid  = errors.New("invalid device")
	ErrLimit    = fmt.Errorf("a person has up to %d devices", MaxPerPerson)
	// ErrGone means that the browser does not want notices any more, and was forgotten.
	ErrGone = errors.New("the device no longer takes notices")
	// ErrRefused means that the company that carries the notice did not take it now.
	ErrRefused = errors.New("the notice was not accepted; try again in a while")
)

const (
	MaxPerPerson = 10
	maxName      = 60
	timeout      = 10 * time.Second
	// keptFor is how long a notice waits for a phone that is off. The day's is old by night.
	keptFor = 12 * time.Hour
)

// hosts are the companies behind the browsers. The address comes from the browser of a person,
// and this server calls it, so it has to be one of theirs.
var hosts = []string{"fcm.googleapis.com", ".push.services.mozilla.com", ".notify.windows.com", ".push.apple.com"}

// Device is one browser of one person.
type Device struct {
	ID      string `json:"device_id"`
	UserID  string `json:"-"`
	OwnerID string `json:"-"`
	Name    string `json:"name"`
	// ShowMoney says whether amounts may appear, since a notice shows on a locked screen.
	ShowMoney  bool       `json:"show_money"`
	LastSentAt *time.Time `json:"last_sent_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`

	endpoint, key, auth string
	lastDay             string
}

// Subscription is what the browser gives.
type Subscription struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// Message is what appears on the phone. URL is the screen it opens.
type Message struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
}

// Store keeps the devices. Each call names the person, except those of the daily round.
type Store interface {
	// Key returns the key that signs, which is fresh the first time. Both are sealed.
	Key(ctx context.Context, fresh string) (string, error)
	// Add keeps a device, taking the place of the same browser whoever it was for.
	Add(ctx context.Context, d *Device, limit int) error
	List(ctx context.Context, userID string) ([]*Device, error)
	Get(ctx context.Context, userID, id string) (*Device, error)
	SetShowMoney(ctx context.Context, userID, id string, show bool) error
	Remove(ctx context.Context, userID, id string) error
	// Owners lists the accounts with a device that has not had the notice of the day.
	Owners(ctx context.Context, day string) ([]string, error)
	// Due lists those devices in one account, of people who can still sign in.
	Due(ctx context.Context, ownerID, day string) ([]*Device, error)
	// Sent records a notice. Day is empty for a test.
	Sent(ctx context.Context, id, day string, at time.Time) error
}

// Config is what the deployment decides.
type Config struct {
	// Contact is who the companies may write to about this server: an https address.
	Contact string
	// Host, in a test, is one more place a notice may go to, with Client to reach it.
	Host   string
	Client *http.Client
}

// Service sends the notices.
type Service struct {
	store  Store
	cfg    Config
	client *http.Client
	now    func() time.Time

	mu     sync.Mutex
	signer *signer
}

func NewService(store Store, cfg Config) *Service {
	client := cfg.Client
	if client == nil {
		client = netguard.NewClient(netguard.Options{Timeout: timeout})
	}
	if cfg.Contact == "" {
		cfg.Contact = "https://tractledger.pages.dev"
	}
	return &Service{store: store, cfg: cfg, client: client, now: time.Now}
}

// key makes the key of this deployment the first time, and keeps it: the devices only take
// notices signed by the one they saw.
func (s *Service) key(ctx context.Context) (*signer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.signer != nil {
		return s.signer, nil
	}
	fresh, err := newKey()
	if err != nil {
		return nil, err
	}
	if fresh, err = reconciliation.SealForStorage(fresh); err != nil {
		return nil, err
	}
	kept, err := s.store.Key(ctx, fresh)
	if err != nil {
		return nil, err
	}
	if kept, err = reconciliation.OpenFromStorage(kept); err != nil {
		return nil, fmt.Errorf("open the key of the notices: %w", err)
	}
	s.signer, err = openKey(kept)
	return s.signer, err
}

// PublicKey is what a browser needs to take notices from this server only.
func (s *Service) PublicKey(ctx context.Context) (string, error) {
	key, err := s.key(ctx)
	if err != nil {
		return "", err
	}
	return key.public, nil
}

// Add keeps the browser a person is at.
func (s *Service) Add(ctx context.Context, ownerID, userID, name string, showMoney bool, sub Subscription) (*Device, error) {
	if !s.allowed(sub.Endpoint) {
		return nil, fmt.Errorf("%w: endpoint", ErrInvalid)
	}
	if _, _, err := readKeys(sub.Keys.P256dh, sub.Keys.Auth); err != nil {
		return nil, err
	}
	if name = strings.TrimSpace(name); name == "" {
		name = "Navegador"
	}
	if utf8.RuneCountInString(name) > maxName {
		return nil, fmt.Errorf("%w: name", ErrInvalid)
	}
	d := &Device{ID: "dev_" + uuid.NewString(), OwnerID: ownerID, UserID: userID, Name: name, ShowMoney: showMoney,
		CreatedAt: s.now().UTC(), endpoint: sub.Endpoint, key: sub.Keys.P256dh, auth: sub.Keys.Auth}
	if err := s.store.Add(ctx, d, MaxPerPerson); err != nil {
		return nil, err
	}
	return d, nil
}

func (s *Service) allowed(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || len(endpoint) > 2000 || u.User != nil {
		return false
	}
	if s.cfg.Host != "" && u.Host == s.cfg.Host {
		return true
	}
	if u.Scheme != "https" || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, h := range hosts {
		if host == h || strings.HasPrefix(h, ".") && strings.HasSuffix(host, h) {
			return true
		}
	}
	return false
}

func (s *Service) List(ctx context.Context, userID string) ([]*Device, error) {
	return s.store.List(ctx, userID)
}

func (s *Service) SetShowMoney(ctx context.Context, userID, id string, show bool) error {
	return s.store.SetShowMoney(ctx, userID, id, show)
}

func (s *Service) Remove(ctx context.Context, userID, id string) error {
	return s.store.Remove(ctx, userID, id)
}

// Test sends a notice now to a device of the person. Write makes it, knowing if amounts may show.
func (s *Service) Test(ctx context.Context, userID, id string, write func(showMoney bool) Message) error {
	d, err := s.store.Get(ctx, userID, id)
	if err != nil {
		return err
	}
	return s.send(ctx, d, write(d.ShowMoney), "")
}

// Owners lists the accounts where somebody waits for the notice of a day.
func (s *Service) Owners(ctx context.Context, day string) ([]string, error) {
	return s.store.Owners(ctx, day)
}

// Daily sends the notice of a day to everybody in an account who did not have it yet. An error
// asks for the rest to be tried again, and nobody gets two.
func (s *Service) Daily(ctx context.Context, ownerID, day string, write func(showMoney bool) Message) (sent int, err error) {
	due, err := s.store.Due(ctx, ownerID, day)
	if err != nil {
		return 0, err
	}
	var errs []error
	for _, d := range due {
		switch err := s.send(ctx, d, write(d.ShowMoney), day); {
		case err == nil:
			sent++
		case !errors.Is(err, ErrGone):
			errs = append(errs, fmt.Errorf("device %s: %w", d.ID, err))
		}
	}
	return sent, errors.Join(errs...)
}

func (s *Service) send(ctx context.Context, d *Device, m Message, day string) error {
	status, err := s.post(ctx, d, m)
	if err != nil {
		return err
	}
	switch {
	case status >= 200 && status < 300:
		return s.store.Sent(ctx, d.ID, day, s.now().UTC())
	case status == http.StatusNotFound || status == http.StatusGone:
		// The person took the permission back, or cleaned the browser.
		if err := s.store.Remove(ctx, d.UserID, d.ID); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		return ErrGone
	}
	return fmt.Errorf("%w (status %d)", ErrRefused, status)
}

func (s *Service) post(ctx context.Context, d *Device, m Message) (status int, err error) {
	if !s.allowed(d.endpoint) {
		return 0, fmt.Errorf("%w: endpoint", ErrInvalid)
	}
	key, err := s.key(ctx)
	if err != nil {
		return 0, err
	}
	plain, err := json.Marshal(m)
	if err != nil {
		return 0, err
	}
	body, err := seal(plain, d.key, d.auth)
	if err != nil {
		return 0, err
	}
	u, err := url.Parse(d.endpoint)
	if err != nil {
		return 0, err
	}
	auth, err := key.header(u.Scheme+"://"+u.Host, s.cfg.Contact, s.now())
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", fmt.Sprint(int(keptFor.Seconds())))
	// A newer notice takes the place of one the phone did not get yet.
	req.Header.Set("Topic", "resumo")
	req.Header.Set("Urgency", "normal")
	res, err := s.client.Do(req)
	if err != nil {
		// What went wrong has the address of the device, which is a secret of the person.
		return 0, fmt.Errorf("%w: could not reach %s", ErrRefused, u.Hostname())
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4<<10))
	return res.StatusCode, nil
}
