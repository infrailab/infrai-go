// Package image exposes the image-process module: resize / crop / convert.
package image

import (
	"context"
	"net/http"

	"github.com/infrailab/infrai-go/transport"
)

// Module exposes image.* (process) capabilities.
type Module struct{ rt *transport.Transport }

// New constructs the image module.
func New(rt *transport.Transport) *Module { return &Module{rt: rt} }

// ProcessRequest applies an ordered list of ops to an input URL.
type ProcessRequest struct {
	URL    string         `json:"url"`
	Ops    []Op           `json:"ops"`
	Format string         `json:"format,omitempty"`
	Fit    string         `json:"fit,omitempty"`
}

// Op is one image-pipeline step.
type Op struct {
	Kind string         `json:"kind"`
	Args map[string]any `json:"args,omitempty"`
}

// ProcessResponse carries the output URL.
type ProcessResponse struct {
	Ok   bool `json:"ok"`
	Data *struct {
		URL    string `json:"url"`
		Width  int    `json:"width,omitempty"`
		Height int    `json:"height,omitempty"`
	} `json:"data,omitempty"`
}

// Process runs the ops pipeline.
func (m *Module) Process(ctx context.Context, req *ProcessRequest) (*ProcessResponse, error) {
	var out ProcessResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/image/process",
		Body: req, Capability: "image.process",
	}, &out)
	return &out, err
}

// Resize is a shortcut for a single resize op.
func (m *Module) Resize(ctx context.Context, url string, width, height int) (*ProcessResponse, error) {
	return m.Process(ctx, &ProcessRequest{
		URL: url,
		Ops: []Op{{Kind: "resize", Args: map[string]any{"width": width, "height": height}}},
	})
}
