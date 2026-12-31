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
	"encoding/base64"
	"fmt"
	"strings"
)

// ConnectAbacatePay creates a working AbacatePay source from a token.
func (s *Service) ConnectAbacatePay(ctx context.Context, token, name string, cands CandidateSource) (*Source, *Notice, error) {
	token = normalizeProviderToken(token)
	if token == "" {
		return nil, nil, fmt.Errorf("%w: token is required", ErrInvalidSource)
	}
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
	return s.connectProvider(ctx, src, cands)
}

// ConnectStripe creates a working Stripe source from a secret key.
//
// Stripe accounts can hold several currencies, so one source reconciles one
// currency: the connector filters balance transactions by it, and the source
// precision comes from that currency's exponent (JPY has none, KWD has three).
// A multi-currency account needs one source per currency.
func (s *Service) ConnectStripe(ctx context.Context, token, name, currency string, cands CandidateSource) (*Source, *Notice, error) {
	token = normalizeProviderToken(token)
	if token == "" {
		return nil, nil, fmt.Errorf("%w: token is required", ErrInvalidSource)
	}
	if strings.TrimSpace(name) == "" {
		name = "Stripe"
	}
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if currency == "" {
		currency = "BRL"
	}

	src := &Source{
		Name:      strings.TrimSpace(name),
		Kind:      KindStripe,
		Currency:  currency,
		Precision: stripeCurrencyPrecision(currency),
		Active:    true,
		Config: SourceConfig{
			Headers:    map[string]string{"Authorization": "Bearer " + token},
			WindowDays: 1,
		},
	}
	return s.connectProvider(ctx, src, cands)
}

// ConnectMercadoPago creates a working Mercado Pago source from an access token.
//
// Mercado Pago runs separate sites, each with its own currency (BRL by default).
// The connector reads each payment's own currency_id; the source currency is the
// fallback for payloads that omit it, and its decimal places decide the
// precision (CLP has none, every other currency has two).
func (s *Service) ConnectMercadoPago(ctx context.Context, token, name, currency string, cands CandidateSource) (*Source, *Notice, error) {
	token = normalizeProviderToken(token)
	if token == "" {
		return nil, nil, fmt.Errorf("%w: token is required", ErrInvalidSource)
	}
	if strings.TrimSpace(name) == "" {
		name = "Mercado Pago"
	}
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if currency == "" {
		currency = "BRL"
	}

	src := &Source{
		Name:      strings.TrimSpace(name),
		Kind:      KindMercadoPago,
		Currency:  currency,
		Precision: mercadoPagoCurrencyPrecision(currency),
		Active:    true,
		Config: SourceConfig{
			Headers:    map[string]string{"Authorization": "Bearer " + token},
			WindowDays: 1,
		},
	}
	return s.connectProvider(ctx, src, cands)
}

// ConnectAsaas creates a working Asaas source from an API key.
//
// Asaas sends the key in an `access_token` header and quotes exclusively in
// BRL/centavos, so neither currency nor precision is a client decision.
func (s *Service) ConnectAsaas(ctx context.Context, token, name string, cands CandidateSource) (*Source, *Notice, error) {
	token = normalizeProviderToken(token)
	if token == "" {
		return nil, nil, fmt.Errorf("%w: API key is required", ErrInvalidSource)
	}
	if strings.TrimSpace(name) == "" {
		name = "Asaas"
	}

	src := &Source{
		Name:      strings.TrimSpace(name),
		Kind:      KindAsaas,
		Currency:  "BRL",
		Precision: asaasPrecision,
		Active:    true,
		Config: SourceConfig{
			Headers:    map[string]string{"access_token": token},
			WindowDays: 1,
		},
	}
	return s.connectProvider(ctx, src, cands)
}

// ConnectPagarMe creates a working Pagar.me source from a secret key.
//
// Pagar.me authenticates with HTTP Basic: the secret key is the username and
// the password is empty. The dashboard sometimes shows the already-encoded
// header, so normalizePagarMeCredential accepts either form.
func (s *Service) ConnectPagarMe(ctx context.Context, key, name string, cands CandidateSource) (*Source, *Notice, error) {
	credential := normalizePagarMeCredential(key)
	if credential == "" {
		return nil, nil, fmt.Errorf("%w: secret key is required", ErrInvalidSource)
	}
	if strings.TrimSpace(name) == "" {
		name = "Pagar.me"
	}

	src := &Source{
		Name:      strings.TrimSpace(name),
		Kind:      KindPagarMe,
		Currency:  "BRL",
		Precision: pagarMePrecision,
		Active:    true,
		Config: SourceConfig{
			Headers:    map[string]string{"Authorization": credential},
			WindowDays: 1,
		},
	}
	return s.connectProvider(ctx, src, cands)
}

// normalizePagarMeCredential turns a raw secret key or a pasted Basic header
// into the Authorization value Pagar.me expects.
func normalizePagarMeCredential(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if len(raw) >= 5 && strings.EqualFold(raw[:5], "basic") &&
		(len(raw) == 5 || raw[5] == ' ' || raw[5] == '\t') {
		encoded := strings.TrimSpace(raw[5:])
		if encoded == "" {
			return ""
		}
		return "Basic " + encoded
	}
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(raw+":"))
}

// normalizeProviderToken removes the scheme prefix a pasted token often carries.
// Both a prefix and a stray space produce a 401 that reads like a wrong key.
func normalizeProviderToken(token string) string {
	token = strings.TrimSpace(token)
	token = strings.TrimPrefix(token, "Bearer ")
	token = strings.TrimPrefix(token, "bearer ")
	return strings.TrimSpace(token)
}

// connectProvider probes, persists and runs the first ingest for a source.
//
// It is the shared body of every provider onboarding: probe before writing,
// then ingest and match so the caller gets an answer to the only question that
// matters — did it work, and is there anything wrong?
func (s *Service) connectProvider(ctx context.Context, src *Source, cands CandidateSource) (*Source, *Notice, error) {
	src.Config.BalanceID = s.ConnectTo
	if err := src.Validate(); err != nil {
		return nil, nil, err
	}

	to := s.now()
	from := to.AddDate(0, 0, -windowDays(src.Config.WindowDays))
	provider := s.HTTP
	if provider == nil {
		provider = &HTTPProvider{}
	}
	if _, _, err := provider.Fetch(ctx, src, from, to); err != nil {
		return nil, nil, s.fetchError(err)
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
			// The records are stored even so, and the caller has to know how many.
			return src, BuildNotice(src, &Run{SourceID: src.ID}, nil, records, s.now()), err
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
