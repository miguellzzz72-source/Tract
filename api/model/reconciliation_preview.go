package model

import "github.com/miguellzzz72-source/tract/reconciliation"

// SourcePreviewRequest is a source to try. Only config.url is needed when detect is true.
type SourcePreviewRequest struct {
	SourceID  string                      `json:"source_id"`
	Config    reconciliation.SourceConfig `json:"config"`
	Currency  string                      `json:"currency"`
	Precision int                         `json:"precision"`
	Detect    bool                        `json:"detect"`
}

// ToSource builds the source to try. It is always an http one: the others have nothing to find.
func (r SourcePreviewRequest) ToSource() *reconciliation.Source {
	src := SourceRequest{Name: "preview", Kind: reconciliation.KindHTTP, Config: r.Config, Currency: r.Currency, Precision: r.Precision}.ToSource()
	if src.Currency == "" {
		src.Currency = "BRL"
	}
	if src.Precision == 0 {
		src.Precision = 100
	}
	return src
}

// SourcePreviewResponse is what the source would bring.
type SourcePreviewResponse struct {
	reconciliation.Preview
	Records []RecordResponse `json:"records"`
}
