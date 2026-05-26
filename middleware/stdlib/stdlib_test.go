package stdlib

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/infrailab/infrai-go"
)

func TestVerifyWebhookSuccess(t *testing.T) {
	secret := "whsec_test"
	body := []byte(`{"id":"evt_1","type":"ai.chat.done","created_at":1700000000,"data":{}}`)
	ts, sig := infrai.SignWebhook(body, secret, time.Now())

	got := false
	h := VerifyWebhook(secret, 300*time.Second)(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			ev := WebhookEventFromContext(r.Context())
			if ev == nil || ev.ID != "evt_1" {
				t.Errorf("event not in context: %+v", ev)
			}
			got = true
			w.WriteHeader(200)
		}))

	req := httptest.NewRequest("POST", "/hook", bytes.NewReader(body))
	req.Header.Set("X-Infrai-Signature", sig)
	req.Header.Set("X-Infrai-Timestamp", ts)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !got {
		t.Fatalf("expected handler to run, code=%d", rec.Code)
	}
}

func TestVerifyWebhookRejectsBadSignature(t *testing.T) {
	body := []byte(`{}`)
	h := VerifyWebhook("whsec_test", 300*time.Second)(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("downstream should not run")
		}))
	req := httptest.NewRequest("POST", "/hook", bytes.NewReader(body))
	req.Header.Set("X-Infrai-Signature", "deadbeef")
	req.Header.Set("X-Infrai-Timestamp", strconv.FormatInt(time.Now().Unix(), 10))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestVerifyWebhookRejectsExpired(t *testing.T) {
	secret := "whsec_test"
	body := []byte(`{"id":"x"}`)
	ts, sig := infrai.SignWebhook(body, secret, time.Now().Add(-1*time.Hour))
	h := VerifyWebhook(secret, 60*time.Second)(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("downstream should not run on expired")
		}))
	req := httptest.NewRequest("POST", "/hook", bytes.NewReader(body))
	req.Header.Set("X-Infrai-Signature", sig)
	req.Header.Set("X-Infrai-Timestamp", ts)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("expected 401 on expired, got %d", rec.Code)
	}
}

func TestRequestIDGeneratedAndPropagated(t *testing.T) {
	var seen string
	h := RequestID()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = RequestIDFromContext(r.Context())
		w.WriteHeader(200)
	}))
	req := httptest.NewRequest("GET", "/x", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if seen == "" {
		t.Fatal("expected generated request id")
	}
	if rec.Header().Get("X-Request-Id") == "" {
		t.Fatal("response header missing X-Request-Id")
	}
}

func TestRequestIDPreservesIncoming(t *testing.T) {
	want := "client-supplied-id"
	h := RequestID()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := RequestIDFromContext(r.Context()); got != want {
			t.Errorf("got %q want %q", got, want)
		}
		w.WriteHeader(200)
	}))
	req := httptest.NewRequest("GET", "/x", nil)
	req.Header.Set("X-Request-Id", want)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("X-Request-Id") != want {
		t.Errorf("response = %q", rec.Header().Get("X-Request-Id"))
	}
}

func TestRecovererCatchesPanic(t *testing.T) {
	var captured any
	h := Recoverer(func(e any) { captured = e })(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			panic("boom")
		}))
	req := httptest.NewRequest("GET", "/x", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 500 {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	if captured != "boom" {
		t.Fatalf("captured = %v", captured)
	}
}

func TestVerifyWebhookRestoresBody(t *testing.T) {
	secret := "x"
	body := []byte(`{"id":"e","type":"t","created_at":0,"data":{}}`)
	ts, sig := infrai.SignWebhook(body, secret, time.Now())

	var downstreamRead []byte
	h := VerifyWebhook(secret, 300*time.Second)(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			downstreamRead, _ = io.ReadAll(r.Body)
			w.WriteHeader(200)
		}))
	req := httptest.NewRequest("POST", "/hook", bytes.NewReader(body))
	req.Header.Set("X-Infrai-Signature", sig)
	req.Header.Set("X-Infrai-Timestamp", ts)
	req = req.WithContext(context.Background())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if !bytes.Equal(downstreamRead, body) {
		t.Fatalf("downstream got %q want %q", downstreamRead, body)
	}
}
