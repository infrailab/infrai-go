package analytics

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

func TestAnalyticsTrack(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	if err := m.Track(context.Background(), &TrackEvent{
		Kind: "behavioural", Name: "page_view", UserID: "u1"}); err != nil {
		t.Fatal(err)
	}
}

func TestAnalyticsIdentify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	if err := m.Identify(context.Background(), "u1", map[string]any{"plan": "pro"}); err != nil {
		t.Fatal(err)
	}
}

func TestAnalyticsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"code":"ANALYTICS_EVENT_NAME_INVALID","message":"x"}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	err := m.Track(context.Background(), &TrackEvent{})
	if err == nil {
		t.Fatal("expected error")
	}
}
