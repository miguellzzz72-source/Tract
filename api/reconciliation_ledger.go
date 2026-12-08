/*
Copyright 2024 Tract Finance Authors.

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
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

func (a Api) registerReconciliationLedgerRoutes(router *gin.Engine) {
	router.POST("/reconciliation/ledger/import", a.ImportReconciliationLedger)
}

// ImportReconciliationLedger loads the client's ledger entries from a file.
//
// This is the other half of a reconciliation that most providers cannot offer: a
// payment provider has the statement, and only the client has the ledger. Importing
// it here is what turns "here is your statement" into "here is what does not add
// up".
//
// One endpoint for every ERP. The canonical fields and the field map are the same
// machinery the statement upload uses, so an ERP that exports CSV needs no adapter
// and no deployment.
func (a Api) ImportReconciliationLedger(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}

	currency := strings.ToUpper(strings.TrimSpace(c.PostForm("currency")))
	if currency == "" {
		respondCode(c, apierror.ErrGenValidation,
			"currency is required: the ledger has to be imported in the same unit as the statement", nil)
		return
	}

	precision, err := strconv.Atoi(strings.TrimSpace(c.PostForm("precision")))
	if err != nil || precision <= 0 {
		// No default. A ledger imported at the wrong precision is off by a hundred
		// on every row, and the error looks like a systematic divergence rather
		// than a unit mistake.
		respondCode(c, apierror.ErrGenValidation,
			"precision is required and must be positive, e.g. 100 for cents", nil)
		return
	}

	if cfg, cfgErr := config.Fetch(); cfgErr == nil && cfg.Server.MaxUploadSizeMB > 0 {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body,
			int64(cfg.Server.MaxUploadSizeMB)*1024*1024)
	}

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		respondCode(c, apierror.ErrGenValidation, `a file part named "file" is required`, nil)
		return
	}
	defer func() { _ = file.Close() }()

	format := formatFromFilename(header.Filename)
	if format == "" {
		respondCode(c, apierror.ErrGenValidation, "file must end in .csv or .json", nil)
		return
	}

	opts := reconciliation.ImportOptions{
		Currency:     currency,
		Precision:    precision,
		Label:        strings.TrimSpace(c.PostForm("label")),
		AmountFormat: strings.TrimSpace(c.PostForm("amount_format")),
	}
	if fieldMap := strings.TrimSpace(c.PostForm("field_map")); fieldMap != "" {
		if err := json.Unmarshal([]byte(fieldMap), &opts.FieldMap); err != nil {
			respondCode(c, apierror.ErrGenValidation,
				"field_map must be a JSON object of canonical field to column, e.g. {\"amount\":\"Valor\"}", nil)
			return
		}
	}

	result, err := a.reconService().ImportLedgerEntries(c.Request.Context(), file, format, opts)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusCreated, result)
}
