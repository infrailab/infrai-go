// Package observability exposes the observability module: logs / metrics / errors.
package observability

import (
	"context"
	"net/http"
	"time"

	"github.com/infrailab/infrai-go/transport"
)

// Module exposes observability.* capabilities.
type Module struct{ rt *transport.Transport }

// New constructs the observability module.
func New(rt *transport.Transport) *Module { return &Module{rt: rt} }

// LogLine is one structured log record.
type LogLine struct {
	Level     string         `json:"level"`
	Message   string         `json:"message"`
	Timestamp time.Time      `json:"timestamp,omitempty"`
	Tags      map[string]any `json:"tags,omitempty"`
	Service   string         `json:"service,omitempty"`
}

// MetricPoint is one numeric observation.
type MetricPoint struct {
	Name      string            `json:"name"`
	Value     float64           `json:"value"`
	Tags      map[string]string `json:"tags,omitempty"`
	Timestamp time.Time         `json:"timestamp,omitempty"`
}

// MetricBatch sends N metric points.
func (m *Module) MetricBatch(ctx context.Context, points []MetricPoint) error {
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/observability/metrics",
		Body: map[string]any{"points": points},
		Capability: "observability.metric.report",
	}, nil)
	return err
}

// CaptureError reports an exception.
func (m *Module) CaptureError(ctx context.Context, name, message string, tags map[string]any) error {
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/observability/errors",
		Body: map[string]any{"name": name, "message": message, "tags": tags},
		Capability: "observability.error.capture",
	}, nil)
	return err
}
