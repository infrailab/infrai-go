package transport

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	infraerr "github.com/infrailab/infrai-go/errors"
)

func newTransport(srvURL string, retries int) *Transport {
	return New(Config{
		BaseURL:    srvURL,
		APIKey:     "test",
		HTTPClient: &http.Client{Timeout: 5 * time.Second},
		SDKVersion: "test",
		Retry:      RetryPolicy{MaxAttempts: retries, InitialDelayMs: 1, MaxDelayMs: 5},
	})
}

func TestTransportDoGET(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Errorf("method = %q", r.Method)
		}
		if got := r.Header.Get("Idempotency-Key"); got != "" {
			t.Errorf("GET should not have idem key, got %q", got)
		}
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	rt := newTransport(srv.URL, 1)
	var out map[string]any
	_, err := rt.Do(context.Background(), &Request{
		Method: "GET", Path: "/v1/x", NoIdemKey: true,
	}, &out)
	if err != nil {
		t.Fatal(err)
	}
	if out["ok"] != true {
		t.Fatalf("got %+v", out)
	}
}

func TestTransportRetryOnRetryableError(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(500)
			_, _ = w.Write([]byte(`{"code":"INTERNAL_ERROR","message":"oops"}`))
			return
		}
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	rt := newTransport(srv.URL, 3)
	_, err := rt.Do(context.Background(), &Request{Method: "POST", Path: "/v1/x", Body: map[string]string{"k": "v"}}, nil)
	if err != nil {
		t.Fatalf("expected eventual success, got %v", err)
	}
	if hits != 3 {
		t.Fatalf("hits=%d", hits)
	}
}

func TestTransportNoRetryOnAuthError(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"code":"UNAUTHORIZED","message":"x"}`))
	}))
	defer srv.Close()
	rt := newTransport(srv.URL, 3)
	_, err := rt.Do(context.Background(), &Request{Method: "GET", Path: "/v1/x", NoIdemKey: true}, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	ie, ok := infraerr.As(err)
	if !ok || ie.Code() != "UNAUTHORIZED" {
		t.Fatalf("got %+v", ie)
	}
	if hits != 1 {
		t.Fatalf("expected single attempt, got %d", hits)
	}
}

func TestTransportPassesAuthAndUA(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" {
			t.Errorf("auth = %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("User-Agent") == "" {
			t.Errorf("no UA")
		}
		if r.Header.Get("X-Infrai-SDK") == "" {
			t.Errorf("no X-Infrai-SDK header")
		}
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	rt := newTransport(srv.URL, 1)
	_, err := rt.Do(context.Background(), &Request{Method: "GET", Path: "/x", NoIdemKey: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
}

func TestRateLimiterAllowsTokens(t *testing.T) {
	rl := NewRateLimiter(2, 1000)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := rl.Wait(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRetryPolicyDelayBounds(t *testing.T) {
	p := RetryPolicy{MaxAttempts: 3, InitialDelayMs: 10, MaxDelayMs: 100, Jitter: false}
	d1 := p.delay(1)
	d2 := p.delay(2)
	d3 := p.delay(3)
	if d1 > d2 {
		t.Errorf("expected non-decreasing: d1=%v d2=%v", d1, d2)
	}
	if d3 > time.Duration(p.MaxDelayMs)*time.Millisecond {
		t.Errorf("d3=%v exceeds max %dms", d3, p.MaxDelayMs)
	}
}

// --- GW-OTHERS contract alignment tests (canonical body / Retry-After / request_id) ---

// TestWireBodyIsCanonical asserts the on-wire body is canonical JSON
// (sorted keys, compact, trailing \n) — contract.yaml §2 / SDK_E2E_GO Finding A.
func TestWireBodyIsCanonical(t *testing.T) {
	var raw []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(buf)
		raw = buf
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	tr := newTransport(srv.URL, 1)
	// unsorted keys on input; canonical serializer must sort + add trailing LF
	body := map[string]any{"zeta": 1, "alpha": 2, "mike": map[string]any{"y": 1, "x": 2}}
	_, err := tr.Do(context.Background(), &Request{Method: "POST", Path: "/v1/x", Body: body, Capability: "x"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"alpha":2,"mike":{"x":2,"y":1},"zeta":1}` + "\n"
	if string(raw) != want {
		t.Errorf("wire body = %q, want %q", string(raw), want)
	}
}

// TestRetryAfterHeaderParsed asserts the Retry-After header lands on
// InfraiError.RetryAfterMs (header-first precedence) — contract.yaml §5 / Finding B.
func TestRetryAfterHeaderParsed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "2")
		w.WriteHeader(429)
		_, _ = w.Write([]byte(`{"ok":false,"error":{"code":"RATE_LIMIT_VENDOR","http":429,"retry_after_ms":500}}`))
	}))
	defer srv.Close()
	tr := newTransport(srv.URL, 1) // no retry so we inspect the error directly
	_, err := tr.Do(context.Background(), &Request{Method: "POST", Path: "/v1/x", Body: map[string]any{"a": 1}, Capability: "x"}, nil)
	ie, ok := infraerr.As(err)
	if !ok {
		t.Fatalf("expected InfraiError, got %v", err)
	}
	// header (2s = 2000ms) wins over the body field (500ms)
	if ie.RetryAfterMs != 2000 {
		t.Errorf("RetryAfterMs = %d, want 2000 (header-first)", ie.RetryAfterMs)
	}
}

// TestRequestIDFromMetadata asserts request_id is read from metadata.request_id
// (not just the header) — contract.yaml §6.
func TestRequestIDFromMetadata(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// deliberately DO NOT set X-Request-Id header; only metadata carries it.
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{},"metadata":{"request_id":"req_from_meta"}}`))
	}))
	defer srv.Close()
	tr := newTransport(srv.URL, 1)
	resp, err := tr.Do(context.Background(), &Request{Method: "GET", Path: "/v1/x", NoIdemKey: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.RequestID != "req_from_meta" {
		t.Errorf("RequestID = %q, want req_from_meta", resp.RequestID)
	}
}

// TestErrorRequestIDFromEnvelope asserts request_id falls back to error.request_id
// on error envelopes (contract.yaml §6).
func TestErrorRequestIDFromEnvelope(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"ok":false,"error":{"code":"INVALID_ARGUMENT","http":400,"request_id":"req_err_meta"}}`))
	}))
	defer srv.Close()
	tr := newTransport(srv.URL, 1)
	_, err := tr.Do(context.Background(), &Request{Method: "POST", Path: "/v1/x", Body: map[string]any{"a": 1}, Capability: "x"}, nil)
	ie, ok := infraerr.As(err)
	if !ok {
		t.Fatalf("expected InfraiError, got %v", err)
	}
	if ie.RequestID != "req_err_meta" {
		t.Errorf("RequestID = %q, want req_err_meta", ie.RequestID)
	}
}
