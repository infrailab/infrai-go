package realtime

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

func TestRealtimePublish(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	if err := m.Publish(context.Background(), &PublishRequest{
		Channel: "room-1", Event: "msg", Data: map[string]any{"text": "hi"}}); err != nil {
		t.Fatal(err)
	}
}

func TestRealtimePresence(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"members":[{"id":"u1"}],"count":1}}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	res, err := m.Presence(context.Background(), "room-1")
	if err != nil || res.Data == nil || res.Data.Count != 1 {
		t.Fatalf("got %+v err=%v", res, err)
	}
}

func TestRealtimeError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"code":"REALTIME_CHANNEL_NOT_FOUND","message":"x"}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	_, err := m.Presence(context.Background(), "nope")
	if err == nil {
		t.Fatal("expected error")
	}
}
