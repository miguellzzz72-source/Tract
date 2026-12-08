/*
Copyright 2024 Tract Finance Authors.
Copyright 2024-2026 Tract Finance Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package reconnotify delivers reconciliation notices over the deployment's
// existing notification channels.
//
// It lives outside the reconciliation package because delivery is not the
// module's business: the module decides what is worth saying, this decides where
// it goes. The split also keeps the domain testable without an HTTP server.
package reconnotify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/reconciliation"
)

// Webhook posts the notice as JSON to a URL.
//
// JSON and not a formatted message, because a webhook is consumed by a program:
// the client's own alerting can route on findings_high without parsing a
// sentence. Text is included alongside for the channels that show a body.
type Webhook struct {
	URL     string
	Headers map[string]string
	// Client is injectable so a test does not depend on the network.
	Client *http.Client
	// Timeout bounds one delivery. Defaults to 10s: a notification that has not
	// arrived in ten seconds is not going to be read today, and blocking the
	// worker on it would delay the next source.
	Timeout time.Duration
}

// Notify implements reconciliation.Notifier.
func (w *Webhook) Notify(ctx context.Context, n *reconciliation.Notice) error {
	if n == nil {
		return nil
	}
	if strings.TrimSpace(w.URL) == "" {
		return fmt.Errorf("reconnotify: no webhook url configured")
	}

	payload := struct {
		Event     string                 `json:"event"`
		Subject   string                 `json:"subject"`
		Text      string                 `json:"text"`
		Notice    *reconciliation.Notice `json:"notice"`
		Timestamp time.Time              `json:"timestamp"`
	}{
		// A stable event name, so the receiver can route without inspecting the
		// body. It mirrors the shape the rest of the project already sends.
		Event:     "reconciliation.completed",
		Subject:   n.Subject(),
		Text:      n.Text(),
		Notice:    n,
		Timestamp: n.GeneratedAt,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("reconnotify: encode: %w", err)
	}

	timeout := w.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	client := w.Client
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("reconnotify: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range w.Headers {
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("reconnotify: post: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Read a little of the body: a 400 from a client's own endpoint usually
		// explains itself, and "status 400" alone sends them to their logs.
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("reconnotify: webhook answered %d: %s",
			resp.StatusCode, strings.TrimSpace(string(snippet)))
	}
	// Drain so the connection can be reused.
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return nil
}

// Slack posts the notice as a message to an incoming webhook.
//
// Slack receives the text and not the JSON: the point of a Slack message is that a
// person reads it in passing, and a wall of JSON is read by nobody.
type Slack struct {
	WebhookURL string
	Client     *http.Client
	Timeout    time.Duration
}

// Notify implements reconciliation.Notifier.
func (s *Slack) Notify(ctx context.Context, n *reconciliation.Notice) error {
	if n == nil {
		return nil
	}
	if strings.TrimSpace(s.WebhookURL) == "" {
		return fmt.Errorf("reconnotify: no slack webhook configured")
	}

	body, err := json.Marshal(map[string]string{"text": n.Text()})
	if err != nil {
		return fmt.Errorf("reconnotify: encode: %w", err)
	}

	timeout := s.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.WebhookURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("reconnotify: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("reconnotify: post: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("reconnotify: slack answered %d: %s",
			resp.StatusCode, strings.TrimSpace(string(snippet)))
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return nil
}

// Fanout delivers to several notifiers and succeeds if any of them did.
//
// Partial success is the useful outcome here. A client whose Slack channel was
// archived should still get the e-mail, and failing the whole notice because one
// channel refused would mean the other one never fires either.
type Fanout struct {
	Notifiers []reconciliation.Notifier
}

// Notify implements reconciliation.Notifier.
func (f *Fanout) Notify(ctx context.Context, n *reconciliation.Notice) error {
	if len(f.Notifiers) == 0 {
		return nil
	}
	var (
		delivered int
		errs      []string
	)
	for _, notifier := range f.Notifiers {
		if notifier == nil {
			continue
		}
		if err := notifier.Notify(ctx, n); err != nil {
			errs = append(errs, err.Error())
			continue
		}
		delivered++
	}
	if delivered > 0 {
		return nil
	}
	return fmt.Errorf("reconnotify: every channel failed: %s", strings.Join(errs, "; "))
}
