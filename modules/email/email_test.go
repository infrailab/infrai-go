package email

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

func TestEmailSend(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"message_id":"e_1"}}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	res, err := m.Send(context.Background(), &SendRequest{
		To:      []string{"a@b.com"},
		Subject: "Hi",
		HTML:    "<p>hi</p>",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Data == nil || res.Data.MessageID != "e_1" {
		t.Fatalf("got %+v", res.Data)
	}
}

func TestEmailStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// canonical SSOT path (email.get): /v1/email/{id}, was /v1/email/status/{id}
		if r.URL.Path != "/v1/email/e_1" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"status":"delivered"}}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	res, err := m.Status(context.Background(), "e_1")
	if err != nil {
		t.Fatal(err)
	}
	if res["ok"] != true {
		t.Errorf("got %+v", res)
	}
}

func TestEmailSuppress(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	if err := m.Suppress(context.Background(), "x@y.com", "bounced"); err != nil {
		t.Fatal(err)
	}
}

func TestEmailError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"code":"INVALID_RECIPIENT","message":"bad to"}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	_, err := m.Send(context.Background(), &SendRequest{To: []string{"bad"}})
	if err == nil {
		t.Fatal("expected error")
	}
}
