// Package tests contains the cross-package integration tests for the Go SDK.
//
// These tests intentionally live under `tests/` (a separate package) rather
// than next to the code under test so they exercise the public surface only.
package tests

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/infrailab/infrai-go"
	"github.com/infrailab/infrai-go/modules/ai"
)

func TestNewSetsDefaults(t *testing.T) {
	c := infrai.New()
	if c == nil {
		t.Fatal("New returned nil")
	}
	// implicit init via Transport()
	rt := c.Transport()
	if rt == nil {
		t.Fatal("Transport() nil")
	}
}

func TestNewAppliesOptions(t *testing.T) {
	c := infrai.New(
		infrai.WithAPIKey("sk_test_123"),
		infrai.WithBaseURL("https://api.example.com"),
		infrai.WithUserAgent("custom/1.0"),
		infrai.WithTimeout(5*time.Second),
	)
	if c == nil {
		t.Fatal("nil client")
	}
}

func TestClientLazyInitModulesAreSingletons(t *testing.T) {
	c := infrai.New(infrai.WithAPIKey("x"))
	a1 := c.AI()
	a2 := c.AI()
	if a1 != a2 {
		t.Fatalf("AI() should be a singleton, got %p vs %p", a1, a2)
	}
	if c.Email() == nil || c.SMS() == nil || c.Captcha() == nil || c.PDF() == nil {
		t.Fatal("module accessors returned nil")
	}
	if c.Image() == nil || c.Video() == nil || c.Realtime() == nil {
		t.Fatal("module accessors returned nil (2)")
	}
	// Deploy/DB/Auth archived 2026-05-24 (R9); storage/billing modules removed
	// 2026-05-26 (SDK⇄routes.json convergence — non-SSOT surface).
	if c.Account() == nil || c.PublicURL() == nil || c.Scheduling() == nil ||
		c.Observability() == nil || c.Analytics() == nil {
		t.Fatal("module accessors returned nil (4)")
	}
}

func TestVersionConstants(t *testing.T) {
	if infrai.Version == "" {
		t.Fatal("Version is empty")
	}
	if infrai.SDKAPIVersion == "" {
		t.Fatal("SDKAPIVersion is empty")
	}
	if infrai.CodegenHash == "" {
		t.Fatal("CodegenHash is empty")
	}
}

// TestClientCallsBackendOnce verifies the full Client -> Transport -> HTTP
// path. We point baseURL at an httptest.Server and assert the request reached
// it with the expected path/headers.
func TestClientCallsBackendOnce(t *testing.T) {
	var hits int
	var gotAuth, gotIdemKey string
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		gotAuth = r.Header.Get("Authorization")
		gotIdemKey = r.Header.Get("Idempotency-Key")
		gotPath = r.URL.Path
		w.Header().Set("X-Request-Id", "req-fixed-1")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"content":"hi","finish_reason":"stop","model":"m","vendor":"v"}}`))
	}))
	defer srv.Close()

	c := infrai.New(
		infrai.WithBaseURL(srv.URL),
		infrai.WithAPIKey("sk_unit_test"),
	)

	res, err := c.AI().Chat(context.Background(), &ai.ChatRequest{Messages: "hello"})
	if err != nil {
		t.Fatalf("Chat err: %v", err)
	}
	if !res.Ok || res.Data == nil || res.Data.Content != "hi" {
		t.Fatalf("unexpected response: %+v", res)
	}
	if hits != 1 {
		t.Fatalf("expected 1 hit, got %d", hits)
	}
	if !strings.HasPrefix(gotAuth, "Bearer sk_unit_test") {
		t.Fatalf("Authorization header missing or wrong: %q", gotAuth)
	}
	if gotIdemKey == "" {
		t.Fatal("Idempotency-Key header missing on POST")
	}
	if gotPath != "/v1/ai/chat" {
		t.Fatalf("path = %q", gotPath)
	}
}

func TestClientRetriesOn500ThenSucceeds(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 2 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"INTERNAL_ERROR","message":"boom"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"content":"ok"}}`))
	}))
	defer srv.Close()

	c := infrai.New(
		infrai.WithBaseURL(srv.URL),
		infrai.WithAPIKey("sk_test"),
	)
	res, err := c.AI().Chat(context.Background(), &ai.ChatRequest{Messages: "hi"})
	if err != nil {
		t.Fatalf("Chat err: %v", err)
	}
	if !res.Ok {
		t.Fatal("expected ok=true after retry")
	}
	if hits < 2 {
		t.Fatalf("expected at least 2 hits, got %d", hits)
	}
}

func TestClientSurfacesInfraiErrorOnAuthFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":"UNAUTHORIZED","message":"bad token","http_status":401}`))
	}))
	defer srv.Close()

	c := infrai.New(infrai.WithBaseURL(srv.URL), infrai.WithAPIKey("sk_bad"))
	_, err := c.AI().Chat(context.Background(), &ai.ChatRequest{Messages: "hi"})
	if err == nil {
		t.Fatal("expected error")
	}
	ie, ok := infrai.AsInfraiError(err)
	if !ok {
		t.Fatalf("expected InfraiError, got %T: %v", err, err)
	}
	if ie.Code() != "UNAUTHORIZED" {
		t.Fatalf("Code() = %q", ie.Code())
	}
	if infrai.IsRetryable(err) {
		t.Fatal("UNAUTHORIZED should not be retryable")
	}
}
