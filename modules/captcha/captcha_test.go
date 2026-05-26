package captcha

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

func TestCaptchaIssue(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"challenge_id":"c_1","token":"tok"}}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	res, err := m.Issue(context.Background(), &IssueRequest{Action: "login"})
	if err != nil || res.Data == nil || res.Data.ChallengeID != "c_1" {
		t.Fatalf("got %+v err=%v", res, err)
	}
}

func TestCaptchaVerify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"pass":true}}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	ok, err := m.Verify(context.Background(), "tok", "c_1")
	if err != nil || !ok {
		t.Fatalf("got %v err=%v", ok, err)
	}
}

func TestCaptchaError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"code":"CAPTCHA_TOKEN_INVALID","message":"bad"}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	_, err := m.Issue(context.Background(), &IssueRequest{})
	if err == nil {
		t.Fatal("expected error")
	}
}
