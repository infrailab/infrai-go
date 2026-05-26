package image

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

func TestImageProcess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"url":"http://x/o.png","width":200,"height":100}}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	res, err := m.Process(context.Background(), &ProcessRequest{
		URL: "http://x/in.png",
		Ops: []Op{{Kind: "resize", Args: map[string]any{"width": 200}}},
	})
	if err != nil || res.Data == nil || res.Data.Width != 200 {
		t.Fatalf("got %+v err=%v", res, err)
	}
}

func TestImageResize(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"url":"http://x/r.png"}}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	res, err := m.Resize(context.Background(), "http://x/in.png", 100, 100)
	if err != nil || res.Data == nil || res.Data.URL == "" {
		t.Fatalf("got %+v err=%v", res, err)
	}
}

func TestImageError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"code":"IMAGE_INPUT_INVALID","message":"bad input"}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	_, err := m.Process(context.Background(), &ProcessRequest{})
	if err == nil {
		t.Fatal("expected error")
	}
}
