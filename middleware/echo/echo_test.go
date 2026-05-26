package echo

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/infrailab/infrai-go"
)

func TestEchoVerifyWebhook(t *testing.T) {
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

func TestEchoRequestID(t *testing.T) {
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

func TestEchoRecoverer(t *testing.T) {
	var pe any
	h := Recoverer(func(e any) { pe = e })(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) { panic("x") }))
	req := httptest.NewRequest("GET", "/x", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 500 || pe != "x" {
		t.Fatalf("code=%d panic=%v", rec.Code, pe)
	}
}

func TestEchoBadSignatureRejected(t *testing.T) {
	h := VerifyWebhook("whsec", time.Minute)(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) { t.Fatal("downstream ran") }))
	req := httptest.NewRequest("POST", "/x", bytes.NewReader([]byte("{}")))
	req.Header.Set("X-Infrai-Signature", "deadbeef")
	req.Header.Set("X-Infrai-Timestamp", strconv.FormatInt(time.Now().Unix(), 10))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("expected 401 got %d", rec.Code)
	}
}
