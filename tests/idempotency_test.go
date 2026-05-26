package tests

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"

	"github.com/infrailab/infrai-go"
	"github.com/infrailab/infrai-go/modules/ai"
	"github.com/infrailab/infrai-go/modules/sms"
)

// TestIdempotencyKeyDifferentBodiesDifferentKeys verifies that POSTs always
// carry an Idempotency-Key header and that different request bodies produce
// different keys.
func TestIdempotencyKeyDifferentBodiesDifferentKeys(t *testing.T) {
	var mu sync.Mutex
	var keys []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"message_id":"m"}}`))
	}))
	defer srv.Close()

	c := infrai.New(infrai.WithBaseURL(srv.URL), infrai.WithAPIKey("k"))
	_, err := c.SMS().Send(context.Background(), &sms.SendRequest{To: "+1", Body: "a"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.SMS().Send(context.Background(), &sms.SendRequest{To: "+1", Body: "b"})
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 {
		t.Fatalf("got %d keys", len(keys))
	}
	if keys[0] == "" || keys[1] == "" {
		t.Fatal("empty idempotency key")
	}
	if keys[0] == keys[1] {
		t.Fatalf("expected distinct keys, got %s == %s", keys[0], keys[1])
	}
}

// TestIdempotencyNamingConvention asserts the cross-language wire-protocol
// contract documented at docs/IDEMPOTENCY_NAMING_CONVENTION.md:
//
//   - HTTP header  : "Idempotency-Key" (RFC-style, hyphen-Cased)
//   - Body field   : "idempotency_key" (snake_case JSON canonical form)
//   - Go local name: "IdempotencyKey"  (Go convention: PascalCase exported field)
//
// Drift in any of these breaks idempotency matching against the gateway.
func TestIdempotencyNamingConvention(t *testing.T) {
	var hdrName string
	var bodyRaw []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// look up via the canonical header name; Go canonicalizes header keys
		// internally (MIME) so this matches both `Idempotency-Key` and `idempotency-key`
		// — but `Header.Get` always uses the canonical form.
		for k := range r.Header {
			if http.CanonicalHeaderKey(k) == "Idempotency-Key" {
				hdrName = k
				break
			}
		}
		bodyRaw, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"content":"hi","finish_reason":"stop","model":"m","vendor":"v"}}`))
	}))
	defer srv.Close()

	c := infrai.New(infrai.WithBaseURL(srv.URL), infrai.WithAPIKey("k"))
	_, err := c.AI().Chat(context.Background(), &ai.ChatRequest{
		Messages:       "hi",
		IdempotencyKey: "user-supplied-123",
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1. header naming
	if http.CanonicalHeaderKey(hdrName) != "Idempotency-Key" {
		t.Errorf("HTTP header name = %q; want canonical %q", hdrName, "Idempotency-Key")
	}

	// 2. body field naming: must be the snake_case form `idempotency_key`
	//    (and NOT `idempotencyKey` / `IdempotencyKey`).
	var parsed map[string]any
	if err := json.Unmarshal(bodyRaw, &parsed); err != nil {
		t.Fatalf("body not JSON: %v", err)
	}
	keys := make([]string, 0, len(parsed))
	for k := range parsed {
		keys = append(keys, k)
	}
	hasSnake := parsed["idempotency_key"] == "user-supplied-123"
	if !hasSnake {
		t.Errorf("body missing idempotency_key (snake_case); body keys = %v", keys)
	}
	for _, bad := range []string{"idempotencyKey", "IdempotencyKey"} {
		if _, ok := parsed[bad]; ok {
			t.Errorf("body must not use %q; canonical wire form is idempotency_key", bad)
		}
	}

	// 3. Go SDK local field naming: PascalCase exported field on the struct
	rt := reflect.TypeOf(ai.ChatRequest{})
	if _, ok := rt.FieldByName("IdempotencyKey"); !ok {
		t.Error("Go SDK ChatRequest must expose PascalCase field IdempotencyKey")
	}
}

func TestIdempotencyKeyOmittedOnGET(t *testing.T) {
	var idem string
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		idem = r.Header.Get("Idempotency-Key")
		path = r.URL.Path
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"account_id":"acc_1"}}`))
	}))
	defer srv.Close()

	c := infrai.New(infrai.WithBaseURL(srv.URL), infrai.WithAPIKey("k"))
	if _, err := c.Account().Me(context.Background()); err != nil {
		t.Fatal(err)
	}
	if idem != "" {
		t.Errorf("GET should not carry Idempotency-Key, got %q", idem)
	}
	// canonical SSOT path (account.whoami): /v1/account, was /v1/account/me
	if path != "/v1/account" {
		t.Errorf("path = %q", path)
	}
}
