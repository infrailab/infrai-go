// Package pdf exposes the PDF module: generate / merge / sign.
package pdf

import (
	"context"
	"net/http"

	"github.com/infrailab/infrai-go/transport"
)

// Module exposes pdf.* capabilities.
type Module struct{ rt *transport.Transport }

// New constructs the PDF module.
func New(rt *transport.Transport) *Module { return &Module{rt: rt} }

// GenerateRequest renders HTML/Markdown to a PDF.
type GenerateRequest struct {
	HTML     string `json:"html,omitempty"`
	Markdown string `json:"markdown,omitempty"`
	URL      string `json:"url,omitempty"`
	PageSize string `json:"page_size,omitempty"`
	Engine   string `json:"engine,omitempty"`
}

// GenerateResponse carries the rendered PDF URL.
type GenerateResponse struct {
	Ok   bool `json:"ok"`
	Data *struct {
		PDFURL string `json:"pdf_url"`
		Pages  int    `json:"pages,omitempty"`
	} `json:"data,omitempty"`
}

// Generate renders a PDF.
func (m *Module) Generate(ctx context.Context, req *GenerateRequest) (*GenerateResponse, error) {
	var out GenerateResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/pdf/generate",
		Body: req, Capability: "pdf.generate",
	}, &out)
	return &out, err
}

// Merge combines multiple PDF URLs into one.
func (m *Module) Merge(ctx context.Context, urls []string) (*GenerateResponse, error) {
	var out GenerateResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/pdf/merge",
		Body: map[string]any{"urls": urls},
		Capability: "pdf.merge",
	}, &out)
	return &out, err
}
