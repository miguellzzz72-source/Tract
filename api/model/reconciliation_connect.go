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
package model

import (
	"github.com/miguellzzz72-source/tract/reconciliation"
)

// ConnectProviderRequest is the whole of an onboarding: a token.
//
// Name is optional and exists only so a client with two AbacatePay accounts can
// tell them apart in a list.
type ConnectProviderRequest struct {
	Token string `json:"token" binding:"required"`
	Name  string `json:"name"`
}

// ConnectProviderResponse is what onboarding answers.
//
// The source is returned so the caller knows the identifier to use afterwards, and
// the first pull is returned as the same Notice the scheduled run would send: the
// client sees exactly what they will be told tomorrow morning, which is the point
// of doing the pull now instead of at 06:00.
type ConnectProviderResponse struct {
	Source    SourceResponse         `json:"source"`
	FirstPull *reconciliation.Notice `json:"first_pull"`
}

// NewConnectProviderResponse converts the result for output.
func NewConnectProviderResponse(src *reconciliation.Source, notice *reconciliation.Notice) ConnectProviderResponse {
	return ConnectProviderResponse{
		Source:    NewSourceResponse(src),
		FirstPull: notice,
	}
}

// WebhookOutcomeResponse is what the provider receives.
//
// The body is ignored by the provider — only the status matters — but a human
// reading the delivery log in their dashboard will see it, so it says whether the
// event was new and whether a pull was started.
type WebhookOutcomeResponse struct {
	EventID   string `json:"event_id"`
	Event     string `json:"event"`
	Duplicate bool   `json:"duplicate"`
	Pull      string `json:"pull"`
}

// NewWebhookOutcomeResponse converts the outcome for output.
func NewWebhookOutcomeResponse(o *reconciliation.WebhookOutcome) WebhookOutcomeResponse {
	if o == nil {
		return WebhookOutcomeResponse{Pull: "ignored"}
	}
	pull := "ignored"
	if o.Duplicate {
		pull = "skipped: duplicate"
	} else if o.TriggerPull {
		pull = "scheduled"
	}
	return WebhookOutcomeResponse{
		EventID:   o.EventID,
		Event:     o.Event,
		Duplicate: o.Duplicate,
		Pull:      pull,
	}
}
