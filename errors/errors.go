// Package errors provides InfraiError — the canonical SDK error type — along
// with the codegen-emitted closed-set Code registry (see codes.go).
//
// InfraiError implements the standard `error` interface plus convenience
// accessors (.Code, .Retryable, .Module) so callers can do:
//
//	if ie, ok := infrai.AsInfraiError(err); ok && ie.Retryable() { ... }
package errors

import (
	"encoding/json"
	"errors"
	"fmt"
)

// InfraiError is the structured server-side error returned by every infrai
// endpoint. It mirrors the kernel `ErrorInfo` JSON schema.
type InfraiError struct {
	// CodeStr is the closed-set error code string (e.g. "INSUFFICIENT_CREDIT").
	CodeStr string `json:"code"`
	// MessageStr is a human-readable description (may be localised).
	MessageStr string `json:"message"`
	// HTTPStatus is the HTTP status returned by the gateway.
	HTTPStatus int `json:"http_status,omitempty"`
	// ModuleStr is the originating module (e.g. "ai", "sms").
	ModuleStr string `json:"module,omitempty"`
	// RequestID is the per-call UUID v7.
	RequestID string `json:"request_id,omitempty"`
	// RetryAfterMs is the server-directed backoff window in milliseconds.
	// Sourced (header-first) from the HTTP `Retry-After` header (seconds ×1000)
	// or the `error.retry_after_ms` envelope field — see contract.yaml §5.
	RetryAfterMs int64 `json:"retry_after_ms,omitempty"`
	// Details carries optional structured context (rate-limit window, etc).
	Details map[string]any `json:"details,omitempty"`
}

// Error implements error.
func (e *InfraiError) Error() string {
	if e == nil {
		return "<nil InfraiError>"
	}
	if e.ModuleStr != "" {
		return fmt.Sprintf("infrai[%s/%s]: %s", e.ModuleStr, e.CodeStr, e.MessageStr)
	}
	return fmt.Sprintf("infrai[%s]: %s", e.CodeStr, e.MessageStr)
}

// Code returns the closed-set error code string.
func (e *InfraiError) Code() string {
	if e == nil {
		return ""
	}
	return e.CodeStr
}

// Module returns the originating module (may be "").
func (e *InfraiError) Module() string {
	if e == nil {
		return ""
	}
	return e.ModuleStr
}

// Spec returns the registered Spec for this code (or zero value if unknown).
func (e *InfraiError) Spec() Spec {
	if e == nil {
		return Spec{}
	}
	if s, ok := Registry[e.CodeStr]; ok {
		return s
	}
	return Spec{Code: e.CodeStr, HTTPStatus: e.HTTPStatus}
}

// Retryable reports whether this error code is server-declared retryable.
func (e *InfraiError) Retryable() bool {
	if e == nil {
		return false
	}
	if s, ok := Registry[e.CodeStr]; ok {
		return s.Retryable
	}
	return false
}

// IsRetryable reports whether err wraps a retryable InfraiError.
func IsRetryable(err error) bool {
	if err == nil {
		return false
	}
	var ie *InfraiError
	if errors.As(err, &ie) {
		return ie.Retryable()
	}
	return false
}

// As is a typed alternative to errors.As for InfraiError.
func As(err error) (*InfraiError, bool) {
	if err == nil {
		return nil, false
	}
	var ie *InfraiError
	if errors.As(err, &ie) {
		return ie, true
	}
	return nil, false
}

// New constructs an InfraiError from a closed-set Code, looking up its Spec
// for HTTP status and retryable defaults.
func New(code Code, message string) *InfraiError {
	cs := string(code)
	ie := &InfraiError{CodeStr: cs, MessageStr: message}
	if s, ok := Registry[cs]; ok {
		ie.HTTPStatus = s.HTTPStatus
		if ie.MessageStr == "" {
			ie.MessageStr = s.HumanHint
		}
	}
	return ie
}

// NewModule constructs a module-scoped InfraiError.
func NewModule(module string, code Code, message string) *InfraiError {
	ie := New(code, message)
	ie.ModuleStr = module
	return ie
}

// FromJSON parses a server JSON body into an InfraiError. If the body has no
// "code" field it returns nil so the caller can fall back to status-only.
func FromJSON(body []byte, httpStatus int) *InfraiError {
	var ie InfraiError
	if err := json.Unmarshal(body, &ie); err != nil {
		return nil
	}
	if ie.CodeStr == "" {
		// some servers wrap: {"error": {...}}
		var w struct {
			Error InfraiError `json:"error"`
		}
		if err := json.Unmarshal(body, &w); err == nil && w.Error.CodeStr != "" {
			ie = w.Error
		}
	}
	if ie.CodeStr == "" {
		return nil
	}
	if ie.HTTPStatus == 0 {
		ie.HTTPStatus = httpStatus
	}
	return &ie
}

// Known reports whether the code is registered in the SSOT registry.
func Known(code string) bool { _, ok := Registry[code]; return ok }
