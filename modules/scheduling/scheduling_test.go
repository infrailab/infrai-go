package scheduling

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

func TestCronCreate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/scheduling/cron" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"job_id":"cron_1"}}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	res, err := m.CronCreate(context.Background(), &CronCreateRequest{
		Name: "nightly", Cron: "0 0 * * *", Target: "https://example.com/hook"})
	if err != nil || res.Data == nil || res.Data.JobID != "cron_1" {
		t.Fatalf("got %+v err=%v", res, err)
	}
}

func TestQueuePublish(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/scheduling/queue/publish" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	if err := m.QueuePublish(context.Background(), &QueuePublishRequest{
		Queue: "q1", Payload: map[string]any{"x": 1}}); err != nil {
		t.Fatal(err)
	}
}

func TestCronError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"code":"INVALID_ARGUMENT","message":"bad cron"}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	_, err := m.CronCreate(context.Background(), &CronCreateRequest{})
	if err == nil {
		t.Fatal("expected error")
	}
}
