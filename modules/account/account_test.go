package account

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

func TestAccountMe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"account_id":"a_1","email":"x@y.com","plan":"pro"}}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	res, err := m.Me(context.Background())
	if err != nil || res.Data == nil || res.Data.AccountID != "a_1" {
		t.Fatalf("got %+v err=%v", res, err)
	}
}

func TestAccountTopup(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"checkout_url":"http://pay/1","topup_id":"t_1"}}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	res, err := m.Topup(context.Background(), &TopupRequest{Amount: 25, Currency: "USD"})
	if err != nil || res.Data == nil || res.Data.TopupID != "t_1" {
		t.Fatalf("got %+v err=%v", res, err)
	}
}

func TestAccountKeys(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"items":[{"id":"k1"}]}}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	res, err := m.Keys(context.Background())
	if err != nil || res.Data == nil || len(res.Data.Items) != 1 {
		t.Fatalf("got %+v err=%v", res, err)
	}
}

func TestAccountError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"code":"UNAUTHORIZED","message":"x"}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	_, err := m.Me(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
}
