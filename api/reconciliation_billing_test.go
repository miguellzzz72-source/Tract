package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// emptyCandidateSource satisfies the matcher's ledger dependency with nothing:
// the billing guard answers before matching, so the candidate list is unused.
type emptyCandidateSource struct{}

func (emptyCandidateSource) Candidates(context.Context, string, int, time.Time, time.Time) ([]*reconciliation.Candidate, error) {
	return nil, nil
}

// billingReconTestRouter mounts the reconciliation routes with billing attached,
// mirroring a hosted deployment where quota is enforced.
func billingReconTestRouter(store reconciliation.Store, svc *billing.Service) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	apiInstance := Api{reconStores: oneAccount(store), reconLedger: emptyCandidateSource{}, billing: svc, billingOwner: svc.DefaultOwner()}
	apiInstance.registerReconciliationV2Routes(router)
	apiInstance.registerReconciliationMatchRoutes(router)
	apiInstance.registerBillingRoutes(router)
	return router
}

const billingTwoRowCSV = "data;descricao;valor;documento;id\n" +
	"02/01/2026;PIX recebido;1.234,56;DOC-1;TX-1\n" +
	"03/01/2026;Tarifa;-0,10;DOC-2;TX-2\n"

func TestBillingMetersStatementLinesAndEnforcesQuota(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	svc := billing.NewService(billing.NewMemoryStore(), billing.Config{Now: func() time.Time { return now }})
	router := billingReconTestRouter(reconciliation.NewMemoryStore(), svc)
	ctx := context.Background()
	id := createReconSource(t, router, fileSourceBody)

	// Ingestion succeeds on the free plan and meters the stored lines.
	body, contentType := reconUpload(t, "extrato.csv", billingTwoRowCSV)
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Equal(t, "2", rec.Header().Get("X-Tract-Usage-Lines"))
	assert.Equal(t, "2026-12", rec.Header().Get("X-Tract-Usage-Period"))
	current, usage, err := svc.Usage(ctx, "default", 12)
	require.NoError(t, err)
	assert.Equal(t, int64(2), current.Lines)
	assert.NotEmpty(t, usage)

	// Re-uploading the same file stores nothing new (idempotency), so it must
	// not add usage either.
	body, contentType = reconUpload(t, "extrato.csv", billingTwoRowCSV)
	rec = reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	current, _, _ = svc.Usage(ctx, "default", 12)
	assert.Equal(t, int64(2), current.Lines, "duplicate rows must not be metered twice")

	// Fill the free quota (300 lines). The next ingest is refused with 402 and
	// the entitlement in error_detail.details.
	_, err = svc.RecordUsage(ctx, "default", 298)
	require.NoError(t, err)
	body, contentType = reconUpload(t, "extrato.csv", "data;descricao;valor;documento;id\n04/01/2026;Nova;-1,00;DOC-3;TX-3\n")
	rec = reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType)
	require.Equal(t, http.StatusPaymentRequired, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrBillQuotaExceeded), reconErrorCodeOf(t, rec))
	var blocked struct {
		Detail struct {
			Code    string `json:"code"`
			Details struct {
				Entitlement billing.Entitlement `json:"entitlement"`
			} `json:"details"`
		} `json:"error_detail"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &blocked))
	assert.True(t, blocked.Detail.Details.Entitlement.Blocked)
	assert.Equal(t, int64(300), blocked.Detail.Details.Entitlement.IncludedLines)

	// Matching is gated by the same rule.
	rec = reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/match", []byte(`{}`), "application/json")
	require.Equal(t, http.StatusPaymentRequired, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrBillQuotaExceeded), reconErrorCodeOf(t, rec))

	// The trial unlocks Pro (50k lines) and the same ingest now succeeds.
	rec = reconDo(t, router, http.MethodPost, "/billing/trial", []byte(`{}`), "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	body, contentType = reconUpload(t, "extrato.csv", "data;descricao;valor;documento;id\n04/01/2026;Nova;-1,00;DOC-3;TX-3\n")
	rec = reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	current, _, _ = svc.Usage(ctx, "default", 12)
	assert.Equal(t, int64(301), current.Lines)

	// Even the trial has a hard cap: at 50k lines matching is blocked again.
	_, err = svc.RecordUsage(ctx, "default", 50000)
	require.NoError(t, err)
	rec = reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/match", []byte(`{}`), "application/json")
	require.Equal(t, http.StatusPaymentRequired, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrBillQuotaExceeded), reconErrorCodeOf(t, rec))
}

func TestNoBillingLeavesReconciliationUnmetered(t *testing.T) {
	router := reconTestRouter(reconciliation.NewMemoryStore())
	id := createReconSource(t, router, fileSourceBody)
	body, contentType := reconUpload(t, "extrato.csv", billingTwoRowCSV)
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Empty(t, rec.Header().Get("X-Tract-Usage-Lines"))
}
