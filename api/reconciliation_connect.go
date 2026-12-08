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
package api

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	model2 "github.com/miguellzzz72-source/tract/api/model"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

// registerReconciliationConnectRoutes mounts the onboarding endpoints.
func (a Api) registerReconciliationConnectRoutes(router *gin.Engine) {
	router.POST("/reconciliation/connect/abacatepay", a.ConnectAbacatePay)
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
	if !a.requireMatcher(c) {
		return
	}

	var req model2.ConnectProviderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil)
		return
	}

	ctx := c.Request.Context()
	src, notice, err := a.reconService().ConnectAbacatePay(ctx, req.Token, req.Name, a.reconLedger)
	if err != nil {
		a.respondConnectError(c, err)
		return
	}

	c.JSON(http.StatusCreated, model2.NewConnectProviderResponse(src, notice))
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
	default:
		// Anything else is the provider not answering: a bad host, a 5xx, a
		// timeout. Not the client's key, so not a 4xx that blames them.
		respondCode(c, apierror.ErrReconProviderUnreachable, err.Error(), nil)
	}
}
