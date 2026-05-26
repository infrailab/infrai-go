package sms

import (
	"context"
	"encoding/json"
	"io"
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

func TestSMSSend(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"message_id":"sms_1"}}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	res, err := m.Send(context.Background(), &SendRequest{To: "+15551234567", Body: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Data == nil || res.Data.MessageID != "sms_1" {
		t.Fatalf("got %+v", res.Data)
	}
	if body["to"] != "+15551234567" {
		t.Errorf("to = %v", body["to"])
	}
}

func TestSMSOTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"verification_id":"v_1"}}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	res, err := m.OTP(context.Background(), &OTPRequest{To: "+1", Length: 6, TTLSec: 300})
	if err != nil || res.Data == nil || res.Data.VerificationID != "v_1" {
		t.Fatalf("got %+v err=%v", res, err)
	}
}

func TestSMSVerify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"valid":true}}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	ok, err := m.Verify(context.Background(), "v_1", "123456")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected valid")
	}
}

func TestSMSErrorMapping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"code":"INVALID_PHONE_NUMBER","message":"bad"}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	_, err := m.Send(context.Background(), &SendRequest{To: "bad", Body: "x"})
	if err == nil {
		t.Fatal("expected error")
	}
}
