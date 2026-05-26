// Package realtime exposes the realtime module: presence / channels / publish.
package realtime

import (
	"context"
	"net/http"

	"github.com/infrailab/infrai-go/transport"
)

// Module exposes realtime.* capabilities.
type Module struct{ rt *transport.Transport }

// New constructs the realtime module.
func New(rt *transport.Transport) *Module { return &Module{rt: rt} }

// PublishRequest sends one message to a channel.
type PublishRequest struct {
	Channel string         `json:"channel"`
	Event   string         `json:"event"`
	Data    map[string]any `json:"data"`
}

// Publish broadcasts an event.
func (m *Module) Publish(ctx context.Context, req *PublishRequest) error {
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/realtime/publish",
		Body: req, Capability: "realtime.publish",
	}, nil)
	return err
}

// PresenceListResponse carries the active members of a channel.
type PresenceListResponse struct {
	Ok   bool `json:"ok"`
	Data *struct {
		Members []map[string]any `json:"members"`
		Count   int              `json:"count"`
	} `json:"data,omitempty"`
}

// Presence returns the active members of a channel.
func (m *Module) Presence(ctx context.Context, channel string) (*PresenceListResponse, error) {
	var out PresenceListResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodGet, Path: "/v1/realtime/channels/" + channel + "/presence",
		Capability: "realtime.presence.get", PathParams: map[string]string{"channel": channel}, NoIdemKey: true,
	}, &out)
	return &out, err
}
