package video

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

func TestVideoStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"job_id":"v_1","status":"done","url":"http://x/out.mp4"}}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	res, err := m.Status(context.Background(), "v_1")
	if err != nil || res.Data == nil || res.Data.Status != "done" {
		t.Fatalf("got %+v err=%v", res, err)
	}
}

func TestVideoError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"code":"VIDEO_PROMPT_REJECTED","message":"nope"}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	_, err := m.Status(context.Background(), "v_x")
	if err == nil {
		t.Fatal("expected error")
	}
}
