package pdf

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

func TestPDFGenerate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/pdf/generate" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"pdf_url":"http://x/a.pdf","pages":3}}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	res, err := m.Generate(context.Background(), &GenerateRequest{HTML: "<p>hi</p>"})
	if err != nil || res.Data == nil || res.Data.Pages != 3 {
		t.Fatalf("got %+v err=%v", res, err)
	}
}

func TestPDFMerge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/pdf/merge" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"pdf_url":"http://x/merged.pdf"}}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	res, err := m.Merge(context.Background(), []string{"http://x/1.pdf", "http://x/2.pdf"})
	if err != nil || res.Data == nil || res.Data.PDFURL == "" {
		t.Fatalf("got %+v err=%v", res, err)
	}
}

func TestPDFError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"code":"PDF_GENERATE_FAILED","message":"bad html"}`))
	}))
	defer srv.Close()
	m := New(newRT(srv.URL))
	_, err := m.Generate(context.Background(), &GenerateRequest{HTML: "<bad"})
	if err == nil {
		t.Fatal("expected error")
	}
}
