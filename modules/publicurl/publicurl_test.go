package publicurl

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/infrailab/infrai-go/transport"
)

func newRT(u string) *transport.Transport {
	return transport.New(transport.Config{BaseURL: u, APIKey: "k",
		HTTPClient: &http.Client{Timeout: 5 * time.Second}, SDKVersion: "t",
		Retry: transport.RetryPolicy{MaxAttempts: 1}})
}

func TestOpenTunnel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"url":"https://x.infrai.app","tunnel_id":"t_1","status":"open"}}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	res, err := m.OpenTunnel(context.Background(), &TunnelRequest{LocalPort: 8080})
	if err != nil || res.Data == nil || res.Data.TunnelID != "t_1" {
		t.Fatalf("got %+v err=%v", res, err)
	}
}

func TestCloseTunnel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	if err := m.CloseTunnel(context.Background(), "t_1"); err != nil {
		t.Fatal(err)
	}
}

func TestPublicURLError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(409)
		_, _ = w.Write([]byte(`{"code":"SUBDOMAIN_TAKEN","message":"taken"}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	_, err := m.OpenTunnel(context.Background(), &TunnelRequest{LocalPort: 8080, Subdomain: "taken"})
	if err == nil {
		t.Fatal("expected error")
	}
}
