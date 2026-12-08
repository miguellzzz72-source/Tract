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

package reconciliation

// Connecting a provider.
//
// The generic source route asks for six fields, and a client who gets the amount
// format or the sign convention wrong does not get an error — they get a
// reconciliation that is quietly wrong, conclude the product does not work, and
// leave. Onboarding exists to remove that step: the client supplies a token, and
// everything else is a property of the provider rather than a decision they have
// to make.
//
// The important part is not the shortcut, it is the order. The provider is probed
// *before* anything is stored. A connector that saved first and pulled later would
// leave behind a source that fails every morning at 06:00, and the client would
// discover it by noticing that nothing ever arrived — the worst possible way to
// learn that a token was pasted with a trailing space.

import (
	"context"
	"fmt"
	"strings"
)

// ConnectAbacatePay creates a working AbacatePay source from a token.
//
// It pulls once and matches what arrived, so the caller gets an answer to the only
// question that matters at this point: did it work, and is there anything wrong?
// The returned Notice is the same object the scheduled run would notify with, so
// onboarding and the daily run cannot describe the same result differently.
//
// cands may be nil, in which case the records are imported and not matched. The
// source is created either way — a deployment without a ledger can still onboard.
func (s *Service) ConnectAbacatePay(ctx context.Context, token, name string, cands CandidateSource) (*Source, *Notice, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, nil, fmt.Errorf("%w: token is required", ErrInvalidSource)
	}
	// A pasted token routinely arrives with a scheme prefix or a stray space. Both
	// produce a 401 that reads like a wrong key, so they are removed here rather
	// than left for the provider to reject.
	token = strings.TrimPrefix(token, "Bearer ")
	token = strings.TrimPrefix(token, "bearer ")
	token = strings.TrimSpace(token)

	if strings.TrimSpace(name) == "" {
		name = "AbacatePay"
	}

	src := &Source{
		Name: strings.TrimSpace(name),
		Kind: KindAbacatePay,
		// Not a decision the client makes: AbacatePay counts in centavos and quotes
		// in BRL. Letting these be configured would reintroduce the factor-of-a-
		// hundred error this connector exists to prevent.
		Currency:  "BRL",
		Precision: abacatePayPrecision,
		Active:    true,
		Config: SourceConfig{
			Headers:    map[string]string{"Authorization": "Bearer " + token},
			WindowDays: 1,
		},
	}
	if err := src.Validate(); err != nil {
		return nil, nil, err
	}

	// Probe before persisting. Nothing is written unless the provider answers.
	to := s.now()
	from := to.AddDate(0, 0, -windowDays(src.Config.WindowDays))
	provider := s.HTTP
	if provider == nil {
		provider = &HTTPProvider{}
	}
	if _, _, err := provider.Fetch(ctx, src, from, to); err != nil {
		return nil, nil, err
	}

	if err := s.Store.SaveSource(ctx, src); err != nil {
		return nil, nil, fmt.Errorf("save source: %w", err)
	}

	// The real ingest, now that the token is known to work. It fetches again: one
	// extra request on a one-time operation is a fair price for not having to undo
	// a half-created source, and it keeps the ingest lifecycle in one place.
	ing, err := s.IngestHTTP(ctx, src)
	if err != nil {
		return src, nil, err
	}

	records := 0
	if ing != nil {
		records = ing.RecordCount
	}

	var run *Run
	if cands != nil && ing != nil && records > 0 {
		run, err = s.MatchRun(ctx, src, ing.ID, RunConfig{}, cands)
		if err != nil && run == nil {
			return src, nil, err
		}
	}

	exceptions, xerr := s.Store.Exceptions(ctx, runIDOf(run), "", "", 0, 0)
	if xerr != nil {
		exceptions = nil
	}
	if run == nil {
		// No match happened, so there is no run to hang findings on. The notice
		// still reports what arrived, which is what onboarding has to say.
		run = &Run{ID: "", SourceID: src.ID}
	}

	return src, BuildNotice(src, run, exceptions, records, s.now()), nil
}

// runIDOf is the empty string for a nil run, so a store call stays safe.
func runIDOf(r *Run) string {
	if r == nil {
		return ""
	}
	return r.ID
}
