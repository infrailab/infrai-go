// Package sms exposes the SMS module: OTP, marketing, transactional.
package sms

import (
	"context"
	"net/http"

	"github.com/infrailab/infrai-go/transport"
)

// Module exposes sms.* capabilities.
type Module struct{ rt *transport.Transport }

// New constructs the SMS module.
func New(rt *transport.Transport) *Module { return &Module{rt: rt} }

// SendRequest is one outbound SMS.
type SendRequest struct {
	To       string `json:"to"`        // E.164 phone number
	Body     string `json:"body"`
	From     string `json:"from,omitempty"`
	Route    string `json:"route,omitempty"`     // otp / promo / transactional
	Country  string `json:"country,omitempty"`   // ISO 3166-1 alpha-2
}

// SendResponse wraps the message id.
type SendResponse struct {
	Ok   bool `json:"ok"`
	Data *struct {
		MessageID string `json:"message_id"`
	} `json:"data,omitempty"`
}

// Send dispatches one SMS.
func (m *Module) Send(ctx context.Context, req *SendRequest) (*SendResponse, error) {
	var out SendResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/sms/send",
		Body: req, Capability: "sms.send",
	}, &out)
	return &out, err
}

// OTPRequest sends a one-time-password via SMS.
type OTPRequest struct {
	To       string `json:"to"`
	Template string `json:"template,omitempty"`
	Length   int    `json:"length,omitempty"`
	TTLSec   int    `json:"ttl_sec,omitempty"`
}

// OTPResponse carries the verification id.
type OTPResponse struct {
	Ok   bool `json:"ok"`
	Data *struct {
		VerificationID string `json:"verification_id"`
	} `json:"data,omitempty"`
}

// OTP sends an OTP and returns a verification_id used by Verify().
func (m *Module) OTP(ctx context.Context, req *OTPRequest) (*OTPResponse, error) {
	var out OTPResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/sms/otp",
		Body: req, Capability: "sms.otp",
	}, &out)
	return &out, err
}

// Verify checks an OTP code against the verification id.
func (m *Module) Verify(ctx context.Context, verificationID, code string) (bool, error) {
	var out struct {
		Ok   bool `json:"ok"`
		Data *struct {
			Valid bool `json:"valid"`
		} `json:"data,omitempty"`
	}
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/sms/verify",
		Body: map[string]string{"verification_id": verificationID, "code": code},
		Capability: "sms.verify",
	}, &out)
	if err != nil || out.Data == nil {
		return false, err
	}
	return out.Data.Valid, nil
}
