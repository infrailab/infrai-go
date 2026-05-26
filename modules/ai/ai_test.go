package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/infrailab/infrai-go/transport"
)

func newTestTransport(srvURL string) *transport.Transport {
	return transport.New(transport.Config{
		BaseURL:    srvURL,
		APIKey:     "test",
		HTTPClient: &http.Client{Timeout: 5 * time.Second},
		Timeout:    5 * time.Second,
		SDKVersion: "test",
		Retry:      transport.RetryPolicy{MaxAttempts: 1},
	})
}

func TestAIChatRoundtrip(t *testing.T) {
	var gotPath, gotIdem string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotIdem = r.Header.Get("Idempotency-Key")
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"content":"hello","finish_reason":"stop","model":"m","vendor":"v"}}`))
	}))
	defer srv.Close()

	m := New(newTestTransport(srv.URL))
	res, err := m.Chat(context.Background(), &ChatRequest{Messages: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Data == nil || res.Data.Content != "hello" {
		t.Fatalf("unexpected: %+v", res)
	}
	if gotPath != "/v1/ai/chat" {
		t.Errorf("path = %q", gotPath)
	}
	if gotIdem == "" {
		t.Error("missing Idempotency-Key")
	}
}

func TestAIEmbedRoundtrip(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"vectors":[[1,2,3]],"model":"e5","dim":3}}`))
	}))
	defer srv.Close()
	m := New(newTestTransport(srv.URL))
	res, err := m.Embed(context.Background(), &EmbedRequest{Input: []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Data == nil || res.Data.Dim != 3 || len(res.Data.Vectors) != 1 {
		t.Fatalf("got %+v", res.Data)
	}
}

func TestAIErrorMapping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(402)
		_, _ = w.Write([]byte(`{"code":"INSUFFICIENT_CREDIT","message":"wallet empty"}`))
	}))
	defer srv.Close()
	m := New(newTestTransport(srv.URL))
	_, err := m.Chat(context.Background(), &ChatRequest{Messages: "x"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestAIImageTTSASRVision(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		switch r.URL.Path {
		case "/v1/ai/image":
			_, _ = w.Write([]byte(`{"ok":true,"data":{"urls":["http://x/1.png"],"model":"sd"}}`))
		case "/v1/ai/tts":
			_, _ = w.Write([]byte(`{"ok":true,"data":{"audio_url":"http://x/a.mp3","format":"mp3"}}`))
		case "/v1/ai/asr":
			_, _ = w.Write([]byte(`{"ok":true,"data":{"text":"hello","language":"en"}}`))
		case "/v1/ai/vision":
			_, _ = w.Write([]byte(`{"ok":true,"data":{"content":"a cat","finish_reason":"stop"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	m := New(newTestTransport(srv.URL))
	if _, err := m.Image(context.Background(), &ImageRequest{Prompt: "p"}); err != nil {
		t.Error(err)
	}
	if _, err := m.TTS(context.Background(), &TTSRequest{Text: "t"}); err != nil {
		t.Error(err)
	}
	if _, err := m.ASR(context.Background(), &ASRRequest{AudioURL: "http://x"}); err != nil {
		t.Error(err)
	}
	if _, err := m.Vision(context.Background(), &VisionRequest{ImageURL: "http://x"}); err != nil {
		t.Error(err)
	}
}
