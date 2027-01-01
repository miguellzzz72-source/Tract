package webhooks

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
)

const (
	attemptTimeout = 10 * time.Second
	// atOnce is how many deliveries one address gets at the same time. The workers are
	// everybody's, so one that is slow to answer gets one, and the next does not wait for it.
	atOnce = 5
	slow   = 2 * time.Second
	// turnWait is how long a delivery waits for its turn at an address that answers quickly. It
	// is what lets a batch of a thousand go out in seconds.
	turnWait = 500 * time.Millisecond
	// BusyPause is how long a delivery waits when its address already has as many.
	BusyPause = 3 * time.Second
	// givesUpAfter is how long an address may fail before it is turned off.
	givesUpAfter = 5 * 24 * time.Hour
)

// pauses are the waits between attempts. The last attempt comes a day and a bit after the first.
var pauses = []time.Duration{10 * time.Second, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 5 * time.Hour, 8 * time.Hour, 12 * time.Hour}

// Sign makes the signature of a body, as standardwebhooks.com has it: over the id, the moment
// and the body, with the secret without its prefix.
func Sign(secret, id string, at time.Time, payload []byte) (string, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, secretPrefix))
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + strconv.FormatInt(at.Unix(), 10) + "."))
	mac.Write(payload)
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil)), nil
}

// enter takes one of the places of an address, if there is one or there will be soon.
func (s *Service) enter(ctx context.Context, webhookID string) bool {
	for deadline := time.Now().Add(turnWait); ; {
		s.mu.Lock()
		places := atOnce
		if s.slow[webhookID] {
			places = 1
		}
		ok := s.busy[webhookID] < places
		if ok {
			s.busy[webhookID]++
		}
		s.mu.Unlock()
		if ok || places == 1 || time.Now().After(deadline) || ctx.Err() != nil {
			return ok
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (s *Service) leave(webhookID string, took time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if took > slow {
		s.slow[webhookID] = true
	} else {
		delete(s.slow, webhookID)
	}
	if s.busy[webhookID]--; s.busy[webhookID] <= 0 {
		delete(s.busy, webhookID)
	}
}

// Attempt makes one attempt of a delivery. The error is for the queue, which calls again: it
// is about this server, and never about who did not answer.
func (s *Service) Attempt(ctx context.Context, webhookID, deliveryID string, attempt int) error {
	if !s.enter(ctx, webhookID) {
		return ErrBusy
	}
	began := time.Now()
	defer func() { s.leave(webhookID, time.Since(began)) }()
	d, w, err := s.store.Claim(ctx, deliveryID, attempt, s.now().UTC())
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	d.Response, d.Problem = s.post(ctx, d, w)
	now := s.now().UTC()
	d.LastAt, d.NextAt = &now, nil
	switch {
	case d.Problem == "":
		d.Status, w.FailingSince = Delivered, nil
	default:
		if w.FailingSince == nil {
			w.FailingSince = &now
		}
		if now.Sub(*w.FailingSince) >= givesUpAfter {
			w.Active, w.GaveUpAt = false, &now
			logrus.WithFields(logrus.Fields{"webhook_id": w.ID, "owner_id": w.OwnerID}).Warn("webhooks: an address failed for days and was turned off")
			s.forget(w.OwnerID)
		}
		if d.Attempts > len(pauses) || !w.Active {
			d.Status = Failed
			break
		}
		next := now.Add(pauses[d.Attempts-1])
		d.NextAt = &next
	}
	// The worker may be stopping, and what happened has to be written all the same.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.store.Settle(ctx, d, w); err != nil {
		return err
	}
	if d.NextAt != nil {
		return s.enqueue(ctx, d, d.NextAt.Sub(now))
	}
	return nil
}

// ErrBusy means that the address has enough on its way, and the delivery waits a moment.
var ErrBusy = errors.New("the address is busy")

func (s *Service) post(ctx context.Context, d *Delivery, w *Webhook) (status int, problem string) {
	secret, err := reconciliation.OpenFromStorage(w.sealed)
	if err != nil {
		logrus.WithError(err).WithField("webhook_id", w.ID).Error("webhooks: could not open a signing secret")
		return 0, "secret"
	}
	now := s.now()
	signature, err := Sign(secret, d.EventID, now, d.Payload)
	if err != nil {
		return 0, "secret"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL, bytes.NewReader(d.Payload))
	if err != nil {
		return 0, "address"
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Tract-Webhooks/1")
	req.Header.Set("webhook-id", d.EventID)
	req.Header.Set("webhook-timestamp", strconv.FormatInt(now.Unix(), 10))
	req.Header.Set("webhook-signature", signature)
	res, err := s.client.Do(req)
	if err != nil {
		return 0, problemOf(err)
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4<<10))
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return res.StatusCode, ""
	}
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		return res.StatusCode, "redirect"
	}
	return res.StatusCode, "status"
}

// problemOf says what went wrong in one word. The error itself has addresses of this network,
// and is for the log.
func problemOf(err error) string {
	var dns *net.DNSError
	var timeout net.Error
	var cert *tls.CertificateVerificationError
	var unknown x509.UnknownAuthorityError
	var host x509.HostnameError
	switch {
	case errors.As(err, &dns):
		return "dns"
	case errors.As(err, &cert), errors.As(err, &unknown), errors.As(err, &host):
		return "certificate"
	case errors.As(err, &timeout) && timeout.Timeout():
		return "timeout"
	}
	return "connection"
}

// Rescue asks again for the deliveries that should have been tried and were not, as when the
// queue lost them. It also forgets the old ones.
func (s *Service) Rescue(ctx context.Context) error {
	now := s.now().UTC()
	if n, err := s.store.Prune(ctx, now.Add(-Kept)); err != nil {
		return err
	} else if n > 0 {
		logrus.WithField("deleted", n).Info("webhooks: forgot old deliveries")
	}
	late, err := s.store.Overdue(ctx, now.Add(-10*time.Minute), 500)
	if err != nil {
		return err
	}
	for _, d := range late {
		if err := s.enqueue(ctx, d, 0); err != nil {
			return err
		}
	}
	return nil
}
