package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	model2 "github.com/miguellzzz72-source/tract/api/model"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

// registerReconciliationConnectRoutes mounts the onboarding endpoints.
func (a Api) registerReconciliationConnectRoutes(router *gin.Engine) {
	router.POST("/reconciliation/connect/abacatepay", a.ConnectAbacatePay)
	router.POST("/reconciliation/connect/stripe", a.ConnectStripe)
	router.POST("/reconciliation/connect/mercadopago", a.ConnectMercadoPago)
	router.POST("/reconciliation/connect/pagarme", a.ConnectPagarMe)
	router.POST("/reconciliation/connect/asaas", a.ConnectAsaas)
}

// connectProvider is the body of every onboarding endpoint: connect is the part that
// belongs to one provider. The first pull counts against the plan like any other.
func (a Api) connectProvider(c *gin.Context, connect func(context.Context, *reconciliation.Service, model2.ConnectProviderRequest, reconciliation.CandidateSource) (*reconciliation.Source, *reconciliation.Notice, error)) {
	if !a.requireMatcher(c) {
		return
	}

	var req model2.ConnectProviderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil)
		return
	}
	if !a.requireBillableAction(c) ||
		!a.mayConnect(c, nil, &reconciliation.Source{Kind: reconciliation.KindHTTP, Active: true}) {
		return
	}

	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "BRL"
	}
	svc, ok := a.accountService(c), false
	if svc.ConnectTo, ok = a.ownBalance(c, req.BalanceID, currency); !ok {
		return
	}

	src, notice, err := connect(c.Request.Context(), svc, req, a.reconCandidates(c))
	if notice != nil {
		// Before the error: lines that were stored are charged even if matching them
		// failed.
		a.recordBillableUsage(c, notice.Records)
	}
	if err != nil {
		a.logHiddenError(c, err)
		a.respondConnectError(c, err)
		return
	}

	audited(c, src.ID, src.Name, "provider", string(src.Kind))
	c.JSON(http.StatusCreated, model2.NewConnectProviderResponse(src, notice))
}

// ConnectAsaas creates a working Asaas source from an API key. The key goes in
// the access_token header the provider expects; the provider is probed before
// anything is stored.
func (a Api) ConnectAsaas(c *gin.Context) {
	a.connectProvider(c, func(ctx context.Context, svc *reconciliation.Service, req model2.ConnectProviderRequest, cands reconciliation.CandidateSource) (*reconciliation.Source, *reconciliation.Notice, error) {
		return svc.ConnectAsaas(ctx, req.Token, req.Name, cands)
	})
}

// ConnectMercadoPago creates a working Mercado Pago source from an access
// token. currency selects the site's currency (BRL by default) and therefore
// the source precision; the provider is probed before anything is stored.
func (a Api) ConnectMercadoPago(c *gin.Context) {
	a.connectProvider(c, func(ctx context.Context, svc *reconciliation.Service, req model2.ConnectProviderRequest, cands reconciliation.CandidateSource) (*reconciliation.Source, *reconciliation.Notice, error) {
		return svc.ConnectMercadoPago(ctx, req.Token, req.Name, req.Currency, cands)
	})
}

// ConnectPagarMe creates a working Pagar.me source from a secret key. The key
// may be raw or the already-encoded Basic header shown by the dashboard; the
// provider is probed before anything is stored.
func (a Api) ConnectPagarMe(c *gin.Context) {
	a.connectProvider(c, func(ctx context.Context, svc *reconciliation.Service, req model2.ConnectProviderRequest, cands reconciliation.CandidateSource) (*reconciliation.Source, *reconciliation.Notice, error) {
		return svc.ConnectPagarMe(ctx, req.Token, req.Name, cands)
	})
}

// ConnectStripe creates a working Stripe source from a secret key.
//
// currency selects which balance to reconcile: a multi-currency account needs
// one source per currency, and the source precision follows that currency's
// exponent. The provider is probed before anything is stored, like AbacatePay.
func (a Api) ConnectStripe(c *gin.Context) {
	a.connectProvider(c, func(ctx context.Context, svc *reconciliation.Service, req model2.ConnectProviderRequest, cands reconciliation.CandidateSource) (*reconciliation.Source, *reconciliation.Notice, error) {
		return svc.ConnectStripe(ctx, req.Token, req.Name, req.Currency, cands)
	})
}

// ConnectAbacatePay creates a working source from a token.
//
// One field instead of six. The generic source route asks for the amount format,
// the sign convention, the records path and the field map — and a client who gets
// any of them wrong does not get an error, they get a reconciliation that is
// quietly wrong and conclude the product does not work. Here the provider's shape
// is ours to know.
//
// The provider is probed before anything is stored, so a bad token answers 422
// now instead of producing a source that fails every morning at 06:00.
func (a Api) ConnectAbacatePay(c *gin.Context) {
	a.connectProvider(c, func(ctx context.Context, svc *reconciliation.Service, req model2.ConnectProviderRequest, cands reconciliation.CandidateSource) (*reconciliation.Source, *reconciliation.Notice, error) {
		return svc.ConnectAbacatePay(ctx, req.Token, req.Name, cands)
	})
}

// respondConnectError separates "the token is wrong" from "the provider is down".
//
// Both stop the onboarding, and they send the client to different places: one to
// their AbacatePay dashboard, the other to their network or to us. Reporting both
// as the same failure would have them regenerating a key that was fine.
func (a Api) respondConnectError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, reconciliation.ErrInvalidSource):
		// A missing or malformed token is the caller's own input.
		respondCode(c, apierror.ErrGenValidation, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrProviderRejected):
		// The message is the error's own: prefixing it would repeat the same
		// sentence twice, and the code already says which failure this is.
		respondCode(c, apierror.ErrReconProviderRejected, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrTooManyRecords):
		respondCode(c, apierror.ErrReconSelectionTooLarge, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrAccountLimit):
		respondCode(c, apierror.ErrReconAccountLimit, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrProviderUnreachable):
		// A bad host, a 5xx, a timeout: not the client's key, so not a 4xx that
		// blames them.
		respondCode(c, apierror.ErrReconProviderUnreachable, err.Error(), nil, withMessageAsIs())
	case errors.Is(err, reconciliation.ErrNotANumber), errors.Is(err, reconciliation.ErrAmountPrecision),
		errors.Is(err, reconciliation.ErrAmountRange), errors.Is(err, reconciliation.ErrEmptyValue):
		// The provider answered, but with a payload this connector cannot read.
		// Reporting that as "unreachable" sends the client to check their network
		// for a provider contract problem.
		respondCode(c, apierror.ErrReconProviderRejected, err.Error(), nil)
	default:
		// A storage or internal failure is ours to diagnose from the logs; the
		// client gets an internal error rather than a misleading "provider down".
		respondCode(c, apierror.ErrGenInternal, "provider onboarding failed", nil)
	}
}
