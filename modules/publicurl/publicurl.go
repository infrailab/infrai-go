// Package publicurl exposes the public-url (tunnel/share) module.
package publicurl

import (
	"context"
	"net/http"

	"github.com/infrailab/infrai-go/transport"
)

// Module exposes publicurl.* capabilities.
type Module struct{ rt *transport.Transport }

// New constructs the publicurl module.
func New(rt *transport.Transport) *Module { return &Module{rt: rt} }

// TunnelRequest opens an inbound tunnel to a local port.
type TunnelRequest struct {
	LocalPort int    `json:"local_port"`
	Subdomain string `json:"subdomain,omitempty"`
	Auth      string `json:"auth,omitempty"`
}

// TunnelResponse carries the publicly-accessible URL.
type TunnelResponse struct {
	Ok   bool `json:"ok"`
	Data *struct {
		URL      string `json:"url"`
		TunnelID string `json:"tunnel_id"`
		Status   string `json:"status"`
	} `json:"data,omitempty"`
}

// OpenTunnel registers a new tunnel.
func (m *Module) OpenTunnel(ctx context.Context, req *TunnelRequest) (*TunnelResponse, error) {
	var out TunnelResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/public-url",
		Body: req, Capability: "public_url.create",
	}, &out)
	return &out, err
}

// CloseTunnel tears down a tunnel.
func (m *Module) CloseTunnel(ctx context.Context, tunnelID string) error {
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodDelete, Path: "/v1/public-url/" + tunnelID,
		Capability: "public_url.delete", PathParams: map[string]string{"id": tunnelID}, NoIdemKey: true,
	}, nil)
	return err
}
