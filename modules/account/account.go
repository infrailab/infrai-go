// Package account exposes the account module: profile / topup / byok / keys.
package account

import (
	"context"
	"net/http"

	"github.com/infrailab/infrai-go/transport"
)

// Module exposes account.* capabilities.
type Module struct{ rt *transport.Transport }

// New constructs the account module.
func New(rt *transport.Transport) *Module { return &Module{rt: rt} }

// MeResponse carries the current authenticated account.
type MeResponse struct {
	Ok   bool `json:"ok"`
	Data *struct {
		AccountID string `json:"account_id"`
		Email     string `json:"email,omitempty"`
		Plan      string `json:"plan,omitempty"`
	} `json:"data,omitempty"`
}

// Me returns the current authenticated account.
func (m *Module) Me(ctx context.Context) (*MeResponse, error) {
	var out MeResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodGet, Path: "/v1/account",
		Capability: "account.whoami", NoIdemKey: true,
	}, &out)
	return &out, err
}

// TopupRequest creates a new top-up checkout.
type TopupRequest struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency,omitempty"`
	Method   string  `json:"method,omitempty"`
}

// TopupResponse carries the checkout URL.
type TopupResponse struct {
	Ok   bool `json:"ok"`
	Data *struct {
		CheckoutURL string `json:"checkout_url"`
		TopupID     string `json:"topup_id"`
	} `json:"data,omitempty"`
}

// Topup creates a new top-up session.
func (m *Module) Topup(ctx context.Context, req *TopupRequest) (*TopupResponse, error) {
	var out TopupResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/account/topup",
		Body: req, Capability: "account.topup",
	}, &out)
	return &out, err
}

// KeysListResponse lists API keys.
type KeysListResponse struct {
	Ok   bool `json:"ok"`
	Data *struct {
		Items []map[string]any `json:"items"`
	} `json:"data,omitempty"`
}

// Keys lists all API keys.
func (m *Module) Keys(ctx context.Context) (*KeysListResponse, error) {
	var out KeysListResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodGet, Path: "/v1/account/keys",
		Capability: "account.keys.list", NoIdemKey: true,
	}, &out)
	return &out, err
}
