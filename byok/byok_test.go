package byok

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/infrailab/infrai-go/transport"
)

func TestRegistryRoundtrip(t *testing.T) {
	r := NewRegistry()
	r.Register(Key{Provider: ProviderOpenAI, Secret: "sk-xxx"})
	k, ok := r.Get(ProviderOpenAI)
	if !ok || k.Secret != "sk-xxx" {
		t.Fatalf("got %+v ok=%v", k, ok)
	}
}

func TestRegistryAllReturnsAll(t *testing.T) {
	r := NewRegistry()
	r.Register(Key{Provider: ProviderOpenAI, Secret: "a"})
	r.Register(Key{Provider: ProviderAnthropic, Secret: "b"})
	if len(r.All()) != 2 {
		t.Fatalf("want 2 keys, got %d", len(r.All()))
	}
}

func TestRegistryLastWriteWins(t *testing.T) {
	r := NewRegistry()
	r.Register(Key{Provider: ProviderTwilio, Secret: "v1"})
	r.Register(Key{Provider: ProviderTwilio, Secret: "v2"})
	k, _ := r.Get(ProviderTwilio)
	if k.Secret != "v2" {
		t.Fatalf("expected v2, got %q", k.Secret)
	}
}

func TestServerRegisterCallsBackend(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		// canonical SSOT path (byok.register): /v1/byok, was /v1/byok/register
		if r.URL.Path != "/v1/byok" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	rt := transport.New(transport.Config{
		BaseURL: srv.URL, APIKey: "k", SDKVersion: "t",
		HTTPClient: &http.Client{Timeout: 5 * time.Second},
		Retry:      transport.RetryPolicy{MaxAttempts: 1},
	})
	if err := ServerRegister(context.Background(), rt,
		Key{Provider: ProviderOpenAI, Secret: "sk", Region: "us-east"}); err != nil {
		t.Fatal(err)
	}
	if hits != 1 {
		t.Fatalf("hits=%d", hits)
	}
}
