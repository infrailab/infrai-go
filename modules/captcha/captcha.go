// Package captcha exposes the captcha module: issue + verify.
package captcha

import (
	"context"
	"net/http"

	"github.com/infrailab/infrai-go/transport"
)

// Module exposes captcha.* capabilities.
type Module struct{ rt *transport.Transport }

// New constructs the captcha module.
func New(rt *transport.Transport) *Module { return &Module{rt: rt} }

// IssueRequest creates a fresh challenge.
type IssueRequest struct {
	Mode   string `json:"mode,omitempty"`   // managed / byok
	Action string `json:"action,omitempty"` // login / signup / ...
}

// IssueResponse carries the challenge id + client token.
type IssueResponse struct {
	Ok   bool `json:"ok"`
	Data *struct {
		ChallengeID string `json:"challenge_id"`
		Token       string `json:"token"`
	} `json:"data,omitempty"`
}

// Issue creates a new captcha challenge.
func (m *Module) Issue(ctx context.Context, req *IssueRequest) (*IssueResponse, error) {
	var out IssueResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/captcha/widgets",
		Body: req, Capability: "captcha.widget.create",
	}, &out)
	return &out, err
}

// Verify validates a client-submitted response token.
func (m *Module) Verify(ctx context.Context, token, challengeID string) (bool, error) {
	var out struct {
		Ok   bool `json:"ok"`
		Data *struct {
			Pass bool `json:"pass"`
		} `json:"data,omitempty"`
	}
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/captcha/verify",
		Body: map[string]string{"token": token, "challenge_id": challengeID},
		Capability: "captcha.verify",
	}, &out)
	if err != nil || out.Data == nil {
		return false, err
	}
	return out.Data.Pass, nil
}
