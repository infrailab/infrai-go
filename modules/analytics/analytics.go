// Package analytics exposes the analytics module: track / identify / query.
package analytics

import (
	"context"
	"net/http"

	"github.com/infrailab/infrai-go/transport"
)

// Module exposes analytics.* capabilities.
type Module struct{ rt *transport.Transport }

// New constructs the analytics module.
func New(rt *transport.Transport) *Module { return &Module{rt: rt} }

// TrackEvent records a single behavioural event.
type TrackEvent struct {
	Kind       string         `json:"kind"`
	Name       string         `json:"name"`
	UserID     string         `json:"user_id,omitempty"`
	Properties map[string]any `json:"properties,omitempty"`
	Timestamp  int64          `json:"timestamp,omitempty"`
}

// Track sends a single event.
func (m *Module) Track(ctx context.Context, ev *TrackEvent) error {
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/analytics/track",
		Body: ev, Capability: "analytics.track",
	}, nil)
	return err
}

// Identify associates traits with a user id.
func (m *Module) Identify(ctx context.Context, userID string, traits map[string]any) error {
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/analytics/identify",
		Body: map[string]any{"user_id": userID, "traits": traits},
		Capability: "analytics.identify",
	}, nil)
	return err
}

// QueryRequest runs an analytics query.
type QueryRequest struct {
	Type    string         `json:"type"` // events / funnel / retention / cohort / path
	Filters map[string]any `json:"filters,omitempty"`
	Limit   int            `json:"limit,omitempty"`
}

// QueryResponse carries the result rows.
type QueryResponse struct {
	Ok   bool `json:"ok"`
	Data *struct {
		Rows []map[string]any `json:"rows"`
	} `json:"data,omitempty"`
}
