// Package email exposes the comm-email module: send / template / bulk.
package email

import (
	"context"
	"net/http"

	"github.com/infrailab/infrai-go/transport"
)

// Module exposes email.* capabilities.
type Module struct{ rt *transport.Transport }

// New constructs the email module.
func New(rt *transport.Transport) *Module { return &Module{rt: rt} }

// SendRequest is one outbound email.
type SendRequest struct {
	To         []string       `json:"to"`
	From       string         `json:"from,omitempty"`
	Subject    string         `json:"subject"`
	HTML       string         `json:"html,omitempty"`
	Text       string         `json:"text,omitempty"`
	TemplateID string         `json:"template_id,omitempty"`
	Vars       map[string]any `json:"vars,omitempty"`
	ReplyTo    string         `json:"reply_to,omitempty"`
}

// SendResponse is the result of email.Send.
type SendResponse struct {
	Ok      bool   `json:"ok"`
	Data    *struct{ MessageID string `json:"message_id"` } `json:"data,omitempty"`
}

// Send dispatches one transactional email.
func (m *Module) Send(ctx context.Context, req *SendRequest) (*SendResponse, error) {
	var out SendResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/email/send",
		Body: req, Capability: "email.send",
	}, &out)
	return &out, err
}

// Status returns delivery status for a previously-sent message.
func (m *Module) Status(ctx context.Context, messageID string) (map[string]any, error) {
	var out map[string]any
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodGet, Path: "/v1/email/" + messageID,
		Capability: "email.get", PathParams: map[string]string{"id": messageID}, NoIdemKey: true,
	}, &out)
	return out, err
}

// Suppress adds an address to the suppression list.
func (m *Module) Suppress(ctx context.Context, address, reason string) error {
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/email/suppress",
		Body: map[string]string{"address": address, "reason": reason},
		Capability: "email.suppress",
	}, nil)
	return err
}
