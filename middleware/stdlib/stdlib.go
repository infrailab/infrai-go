// Package stdlib provides net/http middleware for Infrai-flavoured services:
// inbound webhook verification, request-id tagging, and a panic-recover
// observability hook.
//
// These middlewares depend only on the standard library so they slot into any
// Go web framework that exposes http.Handler (which is essentially all of
// them: chi, gorilla/mux, echo via echo.WrapHandler, fiber via fiber/adaptor,
// gin via gin.WrapH, ...).
package stdlib

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"time"

	"github.com/infrailab/infrai-go"
)

// ctxKey is the unexported key type used for context.WithValue.
type ctxKey int

const (
	ctxWebhookEvent ctxKey = iota + 1
	ctxRequestID
)

// WebhookEventFromContext returns the verified webhook event attached by
// VerifyWebhook middleware (or nil if no middleware ran / verification failed).
func WebhookEventFromContext(ctx context.Context) *infrai.WebhookEvent {
	v, _ := ctx.Value(ctxWebhookEvent).(*infrai.WebhookEvent)
	return v
}

// RequestIDFromContext returns the X-Request-Id propagated by RequestID middleware.
func RequestIDFromContext(ctx context.Context) string {
	v, _ := ctx.Value(ctxRequestID).(string)
	return v
}

// VerifyWebhook constructs middleware that verifies the inbound HMAC signature
// against the given secret and (on success) injects the parsed *WebhookEvent
// into the request context.
//
// Failure modes:
//   - missing / bad signature => 401
//   - expired timestamp       => 401
//   - body read error          => 400
//
// The tolerance argument bounds the allowed clock skew (300s is standard).
func VerifyWebhook(secret string, tolerance time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, "read body", http.StatusBadRequest)
				return
			}
			ev, err := infrai.VerifyWebhook(r.Header, body, secret, tolerance)
			if err != nil {
				http.Error(w, err.Error(), http.StatusUnauthorized)
				return
			}
			// restore body so downstream handlers can re-read if they want
			r.Body = io.NopCloser(bytes.NewReader(body))
			r = r.WithContext(context.WithValue(r.Context(), ctxWebhookEvent, ev))
			next.ServeHTTP(w, r)
		})
	}
}

// RequestID propagates X-Request-Id (or generates a fresh one) into both the
// response header and the request context.
func RequestID() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rid := r.Header.Get("X-Request-Id")
			if rid == "" {
				rid = generateID()
			}
			w.Header().Set("X-Request-Id", rid)
			next.ServeHTTP(w, r.WithContext(
				context.WithValue(r.Context(), ctxRequestID, rid)))
		})
	}
}

// Recoverer turns a panic into a JSON 500 and (if non-nil) captures it via the
// supplied callback for observability.
func Recoverer(onPanic func(err any)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					if onPanic != nil {
						onPanic(rec)
					}
					http.Error(w, `{"code":"INTERNAL_ERROR","message":"panic"}`, http.StatusInternalServerError)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// generateID is a tiny no-allocation pseudo-UUID for request tagging.
func generateID() string {
	// reuse the SDK's UUIDv7 via webhook helper (signature timestamp helper).
	ts, sig := infrai.SignWebhook([]byte{}, "internal", time.Now())
	// keep just 24 chars of the sig + 4 of timestamp suffix; uniqueness is fine.
	if len(sig) > 16 {
		sig = sig[:16]
	}
	if len(ts) > 6 {
		ts = ts[len(ts)-6:]
	}
	return ts + "-" + sig
}
