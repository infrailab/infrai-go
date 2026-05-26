package infrai

import (
	"net/http"
	"strconv"
	"testing"
	"time"
)

func TestVerifyWebhookRoundtrip(t *testing.T) {
	secret := "whsec_unit"
	body := []byte(`{"id":"evt_1","type":"ai.chat.done","created_at":1700000000,"data":{"model":"gpt-4"}}`)
	ts, sig := SignWebhook(body, secret, time.Now())

	headers := http.Header{
		"X-Infrai-Signature": []string{sig},
		"X-Infrai-Timestamp": []string{ts},
	}
	ev, err := VerifyWebhook(headers, body, secret, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if ev.ID != "evt_1" || ev.Type != "ai.chat.done" {
		t.Errorf("unexpected event: %+v", ev)
	}
}

func TestVerifyWebhookBadSignature(t *testing.T) {
	headers := http.Header{
		"X-Infrai-Signature": []string{"deadbeef"},
		"X-Infrai-Timestamp": []string{strconv.FormatInt(time.Now().Unix(), 10)},
	}
	_, err := VerifyWebhook(headers, []byte(`{}`), "whsec", time.Minute)
	if err == nil {
		t.Fatal("expected error on bad signature")
	}
}

func TestVerifyWebhookExpired(t *testing.T) {
	secret := "whsec"
	body := []byte(`{}`)
	ts, sig := SignWebhook(body, secret, time.Now().Add(-2*time.Hour))
	headers := http.Header{
		"X-Infrai-Signature": []string{sig},
		"X-Infrai-Timestamp": []string{ts},
	}
	_, err := VerifyWebhook(headers, body, secret, 5*time.Minute)
	if err == nil {
		t.Fatal("expected expired error")
	}
}

func TestVerifyWebhookMissingHeaders(t *testing.T) {
	_, err := VerifyWebhook(http.Header{}, []byte(`{}`), "whsec", time.Minute)
	if err == nil {
		t.Fatal("expected error on missing headers")
	}
}
