package fiber

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/infrailab/infrai-go"
)

func TestFiberVerifyWebhook(t *testing.T) {
	secret := "whsec"
	body := []byte(`{"id":"e1","type":"x","created_at":0,"data":{}}`)
	ts, sig := infrai.SignWebhook(body, secret, time.Now())

	h := VerifyWebhook(secret, time.Minute)(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	req := httptest.NewRequest("POST", "/hook", bytes.NewReader(body))
	req.Header.Set("X-Infrai-Signature", sig)
	req.Header.Set("X-Infrai-Timestamp", ts)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("expected 200 got %d", rec.Code)
	}
}

func TestFiberRequestID(t *testing.T) {
	h := RequestID()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	req := httptest.NewRequest("GET", "/x", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("X-Request-Id") == "" {
		t.Fatal("missing request id")
	}
}

func TestFiberRecoverer(t *testing.T) {
	h := Recoverer(nil)(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) { panic("x") }))
	req := httptest.NewRequest("GET", "/x", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 500 {
		t.Fatalf("expected 500 got %d", rec.Code)
	}
}
