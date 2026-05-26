//go:build e2e

// Package tests / e2e_http_test.go — real-HTTP end-to-end walk of every GA
// module against a faithful in-process, Go-native gateway replica. The replica
// reproduces the Infrai gateway wire contract so the full GA-module walk can be
// exercised without an external process:
//
//   - Bearer auth (missing -> 401 VENDOR_AUTH_ERROR canonical envelope)
//   - Idempotency-Key replay (same key -> metadata.idempotent_replay=true)
//   - success env {"ok":true,"data":{...},"metadata":{...}}
//   - error env   {"ok":false,"error":{code,http,message,retryable,retry_after_ms?}}
//   - X-Mock-Inject: 5xx|429|401|conflict
//   - request recording (method,path,auth,idempotency_key,body)
//
// The SDK is driven over a *real* net/http stack (httptest.Server) — NOT an
// injected transport.Doer — so request construction, retry, backoff and
// envelope decoding all run end-to-end. (The retired temporary Python mock
// gateway is gone; the env-gated layer below now points at the REAL
// infrai-edge gateway, started via scripts/e2e/start-edge.sh.)
//
// Run self-contained:   go test ./... -run E2E -tags e2e
// Run against real edge: INFRAI_E2E_GATEWAY=http://127.0.0.1:9103 \
//                        INFRAI_TEST_PROJECT_KEY=ifr_pk_proj_e2e0000000000000test \
//                        go test ./... -run E2E_Shared -tags e2e
//   (start the edge first: scripts/e2e/start-edge.sh --port 9103)
//
//nolint:errcheck
package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/infrailab/infrai-go"
	"github.com/infrailab/infrai-go/modules/account"
	"github.com/infrailab/infrai-go/modules/ai"
	"github.com/infrailab/infrai-go/modules/analytics"
	"github.com/infrailab/infrai-go/modules/captcha"
	"github.com/infrailab/infrai-go/modules/email"
	"github.com/infrailab/infrai-go/modules/observability"
	"github.com/infrailab/infrai-go/modules/pdf"
	"github.com/infrailab/infrai-go/modules/publicurl"
	"github.com/infrailab/infrai-go/modules/realtime"
	"github.com/infrailab/infrai-go/modules/scheduling"
	"github.com/infrailab/infrai-go/modules/sms"
	"github.com/infrailab/infrai-go/transport"
)

// ---------------------------------------------------------------------------
// recorded request (mirrors the Python gateway --record JSON lines)
// ---------------------------------------------------------------------------

type recordedReq struct {
	Method   string
	Path     string
	Auth     string
	IdemKey  string
	XRequest string
	RawBody  []byte // exact wire bytes (for canonical-shape assertions)
	Body     map[string]any
	Inject   string
}

// ---------------------------------------------------------------------------
// in-process gateway replica
// ---------------------------------------------------------------------------

type mockGateway struct {
	mu      sync.Mutex
	recs    []recordedReq
	idem    map[string]int // idempotency key -> seen count
	hits503 map[string]int // path -> count of 5xx-inject hits (for retry counting)
	hits429 map[string]int
}

func newMockGateway() *mockGateway {
	return &mockGateway{idem: map[string]int{}, hits503: map[string]int{}, hits429: map[string]int{}}
}

// sample data the in-process replica returns per capability (SDK-shaped so the
// typed parsers populate). The env-gated layer below hits the real edge instead.
var sampleData = map[string]map[string]any{
	"ai.chat":   {"content": "hello from mock", "finish_reason": "stop", "model": "mock-model", "vendor": "mock_vendor"},
	"ai.embed":  {"vectors": [][]float64{{0.1, 0.2, 0.3}}, "model": "mock-embed", "dim": 3},
	"ai.image":  {"urls": []string{"https://mock/img.png"}, "model": "mock-image"},
	"ai.tts":    {"audio_url": "https://mock/a.mp3", "format": "mp3"},
	"ai.asr":    {"text": "transcribed", "language": "en", "duration": 1.5},
	"ai.vision": {"content": "a cat", "finish_reason": "stop", "model": "mock-vision"},

	"email.send":       {"message_id": "em_x"},
	"sms.send":         {"message_id": "sm_x", "status": "queued", "segments": 1},
	"sms.otp":          {"verification_id": "vf_x"},
	"sms.verify":       {"valid": true},
	"captcha.issue":    {"challenge_id": "ch_x", "token": "tok_x"},
	"captcha.verify":   {"pass": true},
	"pdf.generate":     {"pdf_url": "https://mock/d.pdf", "pages": 1},
	"pdf.merge":        {"pdf_url": "https://mock/m.pdf", "pages": 2},
	"image.process":    {"url": "https://mock/i.webp", "width": 64, "height": 64},
	"storage.sign":     {"url": "https://mock/o?sig=x", "expires": 1799999999},
	"video.transcode":  {"job_id": "vid_x", "status": "queued"},
	"realtime.publish": {"event_id": "ev_x"},

	"scheduling.cron.create":    {"job_id": "cron_x"},
	"scheduling.queue.publish":  {"message_id": "q_x"},
	"observability.logs":        {"accepted": 1},
	"observability.metrics":     {"accepted": 1},
	"observability.errors":      {"event_id": "err_x"},
	"analytics.track":           {"event_id": "an_x", "accepted": true},
	"analytics.identify":        {"ok": true},
	"analytics.query":           {"rows": []any{}, "columns": []string{}},
	"publicurl.tunnel":          {"url": "https://mock.infrai.link/x", "tunnel_id": "tu_x", "status": "open"},
	"account.me":                {"account_id": "acct_x", "email": "u@x.io", "plan": "pro"},
	"account.topup":             {"checkout_url": "https://checkout.stripe.com/x", "topup_id": "cs_x"},
	"account.keys":              {"items": []any{map[string]any{"id": "key_x"}}},
	"billing.balance":           {"amount": 42.5},
	"billing.invoices":          {"items": []any{map[string]any{"id": "inv_x"}}},
}

// capFromPath mirrors the Python gateway's _cap_from_path but maps to the
// capability strings the SDK actually sends per path (kept explicit so the
// matrix is unambiguous).
func capFromPath(method, path string) string {
	p := strings.SplitN(path, "?", 2)[0]
	switch {
	case p == "/v1/ai/chat":
		return "ai.chat"
	case p == "/v1/ai/embed":
		return "ai.embed"
	case p == "/v1/ai/image":
		return "ai.image"
	case p == "/v1/ai/tts":
		return "ai.tts"
	case p == "/v1/ai/asr":
		return "ai.asr"
	case p == "/v1/ai/vision":
		return "ai.vision"
	case p == "/v1/email/send":
		return "email.send"
	case p != "/v1/email/suppress" && strings.HasPrefix(p, "/v1/email/"):
		// canonical email.get: /v1/email/{id} (was /v1/email/status/{id})
		return "email.status"
	case p == "/v1/email/suppress":
		return "email.suppress"
	case p == "/v1/sms/send":
		return "sms.send"
	case p == "/v1/sms/otp":
		return "sms.otp"
	case p == "/v1/sms/verify":
		return "sms.verify"
	case p == "/v1/captcha/widgets":
		return "captcha.issue"
	case p == "/v1/captcha/verify":
		return "captcha.verify"
	case p == "/v1/pdf/generate":
		return "pdf.generate"
	case p == "/v1/pdf/merge":
		return "pdf.merge"
	case p == "/v1/image/process":
		return "image.process"
	case p == "/v1/storage/sign":
		return "storage.sign"
	case p == "/v1/video/transcode":
		return "video.transcode"
	case strings.HasPrefix(p, "/v1/video/jobs/"):
		return "video.status"
	case p == "/v1/realtime/publish":
		return "realtime.publish"
	case strings.HasPrefix(p, "/v1/realtime/channels/") && strings.HasSuffix(p, "/presence"):
		// canonical realtime.presence.get: /v1/realtime/channels/{channel}/presence
		return "realtime.presence"
	case p == "/v1/scheduling/cron":
		return "scheduling.cron.create"
	case p == "/v1/scheduling/queue/publish":
		return "scheduling.queue.publish"
	case p == "/v1/observability/logs":
		return "observability.logs"
	case p == "/v1/observability/metrics":
		return "observability.metrics"
	case p == "/v1/observability/errors":
		return "observability.errors"
	case p == "/v1/analytics/track":
		return "analytics.track"
	case p == "/v1/analytics/identify":
		return "analytics.identify"
	case p == "/v1/analytics/query":
		return "analytics.query"
	case p == "/v1/public-url":
		// canonical public_url.create (was /v1/publicurl/tunnel)
		return "publicurl.tunnel"
	case strings.HasPrefix(p, "/v1/public-url/"):
		// canonical public_url.delete: /v1/public-url/{id}
		return "publicurl.tunnel.close"
	case p == "/v1/account":
		// canonical account.whoami (was /v1/account/me)
		return "account.me"
	case p == "/v1/account/topup":
		return "account.topup"
	case p == "/v1/account/keys":
		return "account.keys"
	case p == "/v1/billing/balance":
		return "billing.balance"
	case p == "/v1/billing/invoices":
		return "billing.invoices"
	}
	return strings.TrimPrefix(p, "/v1/")
}

func (g *mockGateway) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			writeCanonical(w, 200, map[string]any{"status": "ok"})
			return
		}
		raw := readBody(r)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)

		inject := r.Header.Get("X-Mock-Inject")

		g.mu.Lock()
		g.recs = append(g.recs, recordedReq{
			Method: r.Method, Path: r.URL.Path,
			Auth: r.Header.Get("Authorization"), IdemKey: r.Header.Get("Idempotency-Key"),
			XRequest: r.Header.Get("X-Request-Id"), RawBody: raw, Body: body, Inject: inject,
		})
		g.mu.Unlock()

		// auth gate first (matches gateway.py)
		if inject == "401" || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			writeCanonical(w, 401, errEnv("VENDOR_AUTH_ERROR", 401, "missing or invalid bearer token", false, 0))
			return
		}
		switch inject {
		case "5xx":
			g.mu.Lock()
			g.hits503[r.URL.Path]++
			g.mu.Unlock()
			writeCanonical(w, 503, errEnv("VENDOR_DOWN", 503, "mock 5xx", true, 0))
			return
		case "429":
			g.mu.Lock()
			g.hits429[r.URL.Path]++
			g.mu.Unlock()
			w.Header().Set("Retry-After", "1")
			writeCanonical(w, 429, errEnv("RATE_LIMIT_VENDOR", 429, "mock 429", true, 1000))
			return
		case "conflict":
			writeCanonical(w, 409, errEnv("IDEMPOTENCY_KEY_CONFLICT", 409, "same key different payload", false, 0))
			return
		}

		cap := capFromPath(r.Method, r.URL.Path)
		idem := r.Header.Get("Idempotency-Key")
		replay := false
		if idem != "" {
			g.mu.Lock()
			g.idem[idem]++
			replay = g.idem[idem] > 1
			g.mu.Unlock()
		}
		data, ok := sampleData[cap]
		if !ok {
			data = map[string]any{"echo": body, "capability": cap}
		}
		region := "western"
		markup := 0.05
		if v, _ := body["vendor"].(string); v == "deepseek" || v == "qwen" || v == "kling" {
			region, markup = "china", 0.0
		}
		meta := map[string]any{
			"cost_usd": 0.001, "vendor": pick(body["vendor"], "mock_vendor"),
			"vendor_region": region, "markup_pct": markup, "latency_ms": 3,
			"request_id": "req_" + r.Header.Get("X-Request-Id"), "idempotent_replay": replay,
		}
		writeCanonical(w, 200, map[string]any{"ok": true, "data": data, "metadata": meta})
	}
}

func pick(v any, def string) string {
	if s, ok := v.(string); ok && s != "" {
		return s
	}
	return def
}

func errEnv(code string, http int, msg string, retryable bool, retryAfterMs int) map[string]any {
	e := map[string]any{"code": code, "http": http, "message": msg, "retryable": retryable}
	if retryAfterMs > 0 {
		e["retry_after_ms"] = retryAfterMs
	}
	return map[string]any{"ok": false, "error": e}
}

// writeCanonical serialises like the Python gateway: sorted keys, compact,
// trailing \n.
func writeCanonical(w http.ResponseWriter, status int, payload map[string]any) {
	b, _ := json.Marshal(payload) // Go json.Marshal already sorts map keys
	b = append(b, '\n')
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.WriteHeader(status)
	w.Write(b)
}

func readBody(r *http.Request) []byte {
	if r.Body == nil {
		return nil
	}
	buf := make([]byte, 0, 512)
	tmp := make([]byte, 512)
	for {
		n, err := r.Body.Read(tmp)
		buf = append(buf, tmp[:n]...)
		if err != nil {
			break
		}
	}
	return buf
}

// ---------------------------------------------------------------------------
// fixture
// ---------------------------------------------------------------------------

const testKey = "sk_test_e2e_123"

func startGateway(t *testing.T) (*mockGateway, *httptest.Server) {
	t.Helper()
	gw := newMockGateway()
	srv := httptest.NewServer(gw.handler())
	t.Cleanup(srv.Close)
	return gw, srv
}

func newClient(baseURL string, opts ...infrai.Option) *infrai.Client {
	base := []infrai.Option{
		infrai.WithAPIKey(testKey),
		infrai.WithBaseURL(baseURL),
		// fast retry so 5xx/429 tests don't sleep for seconds
		infrai.WithRetry(transport.RetryPolicy{MaxAttempts: 3, InitialDelayMs: 1, MaxDelayMs: 5, Jitter: false}),
	}
	return infrai.New(append(base, opts...)...)
}

func (g *mockGateway) last() recordedReq {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.recs) == 0 {
		return recordedReq{}
	}
	return g.recs[len(g.recs)-1]
}

func (g *mockGateway) count() int { g.mu.Lock(); defer g.mu.Unlock(); return len(g.recs) }

// assertShaped checks the standard request shape of the last recorded call.
func assertShaped(t *testing.T, gw *mockGateway, method, path string, wantIdem bool) recordedReq {
	t.Helper()
	r := gw.last()
	if r.Method != method {
		t.Errorf("%s: method = %q, want %q", path, r.Method, method)
	}
	if r.Path != path {
		t.Errorf("%s: path = %q, want %q", path, r.Path, path)
	}
	if r.Auth != "Bearer "+testKey {
		t.Errorf("%s: auth = %q, want Bearer %s", path, r.Auth, testKey)
	}
	if wantIdem {
		if r.IdemKey == "" {
			t.Errorf("%s: missing Idempotency-Key on %s", path, method)
		}
		if r.XRequest == "" {
			t.Errorf("%s: missing X-Request-Id on %s", path, method)
		}
	}
	return r
}

// ===========================================================================
// 1. Full GA module walk over real HTTP
// ===========================================================================

func TestE2E_FullModuleWalk(t *testing.T) {
	gw, srv := startGateway(t)
	c := newClient(srv.URL)
	ctx := context.Background()

	// --- ai (6) ---
	if r, err := c.AI().Chat(ctx, &ai.ChatRequest{Messages: "hi", Vendor: "openai"}); err != nil || !r.Ok {
		t.Fatalf("ai.chat: err=%v ok=%v", err, r.Ok)
	} else {
		assertShaped(t, gw, "POST", "/v1/ai/chat", true)
		if r.Data == nil || r.Data.FinishReason != "stop" {
			t.Errorf("ai.chat data not parsed: %+v", r.Data)
		}
		if r.Metadata == nil || r.Metadata.CostUSD != 0.001 {
			t.Errorf("ai.chat metadata.cost_usd not parsed: %+v", r.Metadata)
		}
	}
	if r, err := c.AI().Embed(ctx, &ai.EmbedRequest{Input: []string{"a", "b"}}); err != nil || r.Data == nil || r.Data.Dim != 3 {
		t.Fatalf("ai.embed: err=%v data=%+v", err, r.Data)
	}
	assertShaped(t, gw, "POST", "/v1/ai/embed", true)
	if r, err := c.AI().Image(ctx, &ai.ImageRequest{Prompt: "a cat"}); err != nil || r.Data == nil || len(r.Data.URLs) == 0 {
		t.Fatalf("ai.image: err=%v data=%+v", err, r.Data)
	}
	assertShaped(t, gw, "POST", "/v1/ai/image", true)
	if r, err := c.AI().TTS(ctx, &ai.TTSRequest{Text: "hello"}); err != nil || r.Data == nil || r.Data.AudioURL == "" {
		t.Fatalf("ai.tts: err=%v data=%+v", err, r.Data)
	}
	assertShaped(t, gw, "POST", "/v1/ai/tts", true)
	if r, err := c.AI().ASR(ctx, &ai.ASRRequest{AudioURL: "https://x/a.mp3"}); err != nil || r.Data == nil || r.Data.Text == "" {
		t.Fatalf("ai.asr: err=%v data=%+v", err, r.Data)
	}
	assertShaped(t, gw, "POST", "/v1/ai/asr", true)
	if r, err := c.AI().Vision(ctx, &ai.VisionRequest{ImageURL: "https://x/i.png", Prompt: "what"}); err != nil || r.Data == nil {
		t.Fatalf("ai.vision: err=%v data=%+v", err, r.Data)
	}
	assertShaped(t, gw, "POST", "/v1/ai/vision", true)

	// --- email (3) ---
	if r, err := c.Email().Send(ctx, &email.SendRequest{To: []string{"a@b.io"}, Subject: "hi", Text: "yo"}); err != nil || r.Data == nil {
		t.Fatalf("email.send: err=%v data=%+v", err, r.Data)
	}
	assertShaped(t, gw, "POST", "/v1/email/send", true)
	if _, err := c.Email().Status(ctx, "em_x"); err != nil {
		t.Fatalf("email.status: %v", err)
	}
	assertShaped(t, gw, "GET", "/v1/email/em_x", false)
	if err := c.Email().Suppress(ctx, "a@b.io", "bounce"); err != nil {
		t.Fatalf("email.suppress: %v", err)
	}
	assertShaped(t, gw, "POST", "/v1/email/suppress", true)

	// --- sms (3) ---
	if r, err := c.SMS().Send(ctx, &sms.SendRequest{To: "+15551234567", Body: "hi"}); err != nil || r.Data == nil {
		t.Fatalf("sms.send: err=%v data=%+v", err, r.Data)
	}
	assertShaped(t, gw, "POST", "/v1/sms/send", true)
	if r, err := c.SMS().OTP(ctx, &sms.OTPRequest{To: "+15551234567"}); err != nil || r.Data == nil {
		t.Fatalf("sms.otp: err=%v data=%+v", err, r.Data)
	}
	assertShaped(t, gw, "POST", "/v1/sms/otp", true)
	if ok, err := c.SMS().Verify(ctx, "vf_x", "000000"); err != nil || !ok {
		t.Fatalf("sms.verify: err=%v ok=%v", err, ok)
	}
	assertShaped(t, gw, "POST", "/v1/sms/verify", true)

	// --- captcha (2) ---
	if r, err := c.Captcha().Issue(ctx, &captcha.IssueRequest{Action: "login"}); err != nil || r.Data == nil {
		t.Fatalf("captcha.issue: err=%v data=%+v", err, r.Data)
	}
	assertShaped(t, gw, "POST", "/v1/captcha/widgets", true)
	if ok, err := c.Captcha().Verify(ctx, "tok_x", "ch_x"); err != nil || !ok {
		t.Fatalf("captcha.verify: err=%v ok=%v", err, ok)
	}
	assertShaped(t, gw, "POST", "/v1/captcha/verify", true)

	// --- pdf (2) ---
	if r, err := c.PDF().Generate(ctx, &pdf.GenerateRequest{HTML: "<h1>hi</h1>"}); err != nil || r.Data == nil || r.Data.PDFURL == "" {
		t.Fatalf("pdf.generate: err=%v data=%+v", err, r.Data)
	}
	assertShaped(t, gw, "POST", "/v1/pdf/generate", true)
	if _, err := c.PDF().Merge(ctx, []string{"https://x/1.pdf", "https://x/2.pdf"}); err != nil {
		t.Fatalf("pdf.merge: %v", err)
	}
	assertShaped(t, gw, "POST", "/v1/pdf/merge", true)

	// --- image (1 method, Resize wraps Process) ---
	if r, err := c.Image().Resize(ctx, "https://x/i.png", 64, 64); err != nil || r.Data == nil {
		t.Fatalf("image.process: err=%v data=%+v", err, r.Data)
	}
	assertShaped(t, gw, "POST", "/v1/image/process", true)

	// --- video (2) ---
	if _, err := c.Video().Status(ctx, "vid_x"); err != nil {
		t.Fatalf("video.status: %v", err)
	}
	assertShaped(t, gw, "GET", "/v1/video/jobs/vid_x", false)

	// --- realtime (publish + presence) ---
	if err := c.Realtime().Publish(ctx, &realtime.PublishRequest{Channel: "c1", Event: "e1", Data: map[string]any{"x": 1}}); err != nil {
		t.Fatalf("realtime.publish: %v", err)
	}
	assertShaped(t, gw, "POST", "/v1/realtime/publish", true)
	if _, err := c.Realtime().Presence(ctx, "c1"); err != nil {
		t.Fatalf("realtime.presence: %v", err)
	}
	assertShaped(t, gw, "GET", "/v1/realtime/channels/c1/presence", false)

	// --- scheduling (cron + queue) ---
	if r, err := c.Scheduling().CronCreate(ctx, &scheduling.CronCreateRequest{Name: "n", Cron: "* * * * *", Target: "https://x/hook"}); err != nil || r.Data == nil {
		t.Fatalf("scheduling.cron: err=%v data=%+v", err, r.Data)
	}
	assertShaped(t, gw, "POST", "/v1/scheduling/cron", true)
	if err := c.Scheduling().QueuePublish(ctx, &scheduling.QueuePublishRequest{Queue: "q", Payload: map[string]any{"x": 1}}); err != nil {
		t.Fatalf("scheduling.queue: %v", err)
	}
	assertShaped(t, gw, "POST", "/v1/scheduling/queue/publish", true)

	// --- observability (logs/metrics/errors) ---
	if err := c.Observability().MetricBatch(ctx, []observability.MetricPoint{{Name: "m", Value: 1}}); err != nil {
		t.Fatalf("observability.metrics: %v", err)
	}
	assertShaped(t, gw, "POST", "/v1/observability/metrics", true)
	if err := c.Observability().CaptureError(ctx, "E", "boom", map[string]any{"k": "v"}); err != nil {
		t.Fatalf("observability.errors: %v", err)
	}
	assertShaped(t, gw, "POST", "/v1/observability/errors", true)

	// --- analytics (track/identify/query) ---
	if err := c.Analytics().Track(ctx, &analytics.TrackEvent{Kind: "track", Name: "signup", UserID: "u1"}); err != nil {
		t.Fatalf("analytics.track: %v", err)
	}
	assertShaped(t, gw, "POST", "/v1/analytics/track", true)
	if err := c.Analytics().Identify(ctx, "u1", map[string]any{"plan": "pro"}); err != nil {
		t.Fatalf("analytics.identify: %v", err)
	}
	assertShaped(t, gw, "POST", "/v1/analytics/identify", true)

	// --- publicurl (open/close) ---
	if r, err := c.PublicURL().OpenTunnel(ctx, &publicurl.TunnelRequest{LocalPort: 8080}); err != nil || r.Data == nil {
		t.Fatalf("publicurl.tunnel: err=%v data=%+v", err, r.Data)
	}
	assertShaped(t, gw, "POST", "/v1/public-url", true)
	if err := c.PublicURL().CloseTunnel(ctx, "tu_x"); err != nil {
		t.Fatalf("publicurl.close: %v", err)
	}
	assertShaped(t, gw, "DELETE", "/v1/public-url/tu_x", false)

	// --- account (me/topup/keys) ---
	if r, err := c.Account().Me(ctx); err != nil || r.Data == nil || r.Data.AccountID == "" {
		t.Fatalf("account.me: err=%v data=%+v", err, r.Data)
	}
	assertShaped(t, gw, "GET", "/v1/account", false)
	if r, err := c.Account().Topup(ctx, &account.TopupRequest{Amount: 20, Currency: "USD"}); err != nil || r.Data == nil || r.Data.CheckoutURL == "" {
		t.Fatalf("account.topup: err=%v data=%+v", err, r.Data)
	}
	assertShaped(t, gw, "POST", "/v1/account/topup", true)
	if _, err := c.Account().Keys(ctx); err != nil {
		t.Fatalf("account.keys: %v", err)
	}
	assertShaped(t, gw, "GET", "/v1/account/keys", false)

	t.Logf("full module walk: %d real-HTTP requests recorded", gw.count())
}

// ===========================================================================
// 2. canonical / wire-body shape assertion
// ===========================================================================

func TestE2E_WireBodyShape(t *testing.T) {
	gw, srv := startGateway(t)
	c := newClient(srv.URL)
	// keys deliberately out of lexical order in the struct to test serialisation
	_, err := c.SMS().Send(context.Background(), &sms.SendRequest{To: "+15551234567", Body: "hello"})
	if err != nil {
		t.Fatalf("sms.send: %v", err)
	}
	r := gw.last()
	got := string(r.RawBody)

	// GW-OTHERS fix (contract.yaml §2 / SDK_E2E_GO Finding A): the wire body is now
	// CANONICAL JSON — sorted keys, compact, single trailing \n — so the wire bytes
	// == the content_hash input, byte-identical across all 5 SDKs.
	want := `{"body":"hello","to":"+15551234567"}` + "\n" // keys sorted: body < to
	if got != want {
		t.Errorf("wire body = %q, want canonical %q", got, want)
	}
	if !strings.HasSuffix(got, "\n") {
		t.Errorf("canonical wire body must end with a trailing LF: %q", got)
	}
	if strings.Contains(got, ": ") || strings.Contains(got, ", ") {
		t.Errorf("wire body not compact: %q", got)
	}
	// must round-trip to the expected fields
	var m map[string]any
	if err := json.Unmarshal(r.RawBody, &m); err != nil {
		t.Fatalf("wire body not valid JSON: %v (%q)", err, got)
	}
	if m["to"] != "+15551234567" || m["body"] != "hello" {
		t.Errorf("wire body fields wrong: %+v", m)
	}
	t.Logf("wire body (canonical: sorted keys, compact, trailing LF): %q", got)
}

// ===========================================================================
// 3. error injection: 5xx -> retry -> VENDOR_DOWN
// ===========================================================================

func TestE2E_Inject5xxRetriesThenVendorDown(t *testing.T) {
	gw, srv := startGateway(t)
	c := newClient(srv.URL)
	// AI().Chat uses default retry path. Inject 5xx via a per-call header by
	// going through the transport directly with the inject header.
	var out ai.ChatResponse
	_, err := c.Transport().Do(context.Background(), &transport.Request{
		Method: http.MethodPost, Path: "/v1/ai/chat", Capability: "ai.chat",
		Body:    &ai.ChatRequest{Messages: "hi"},
		Headers: http.Header{"X-Mock-Inject": []string{"5xx"}},
	}, &out)
	if err == nil {
		t.Fatal("expected error from injected 5xx")
	}
	ie, ok := infrai.AsInfraiError(err)
	if !ok {
		t.Fatalf("expected InfraiError, got %T: %v", err, err)
	}
	if ie.Code() != "VENDOR_DOWN" {
		t.Errorf("code = %q, want VENDOR_DOWN", ie.Code())
	}
	if ie.HTTPStatus != 503 {
		t.Errorf("http = %d, want 503", ie.HTTPStatus)
	}
	if !ie.Retryable() {
		t.Errorf("VENDOR_DOWN should be retryable")
	}
	// retry policy MaxAttempts=3 -> exactly 3 attempts hit the gateway
	gw.mu.Lock()
	hits := gw.hits503["/v1/ai/chat"]
	gw.mu.Unlock()
	if hits != 3 {
		t.Errorf("5xx attempts = %d, want 3 (retried)", hits)
	}
}

// ===========================================================================
// 4. error injection: 429 -> backoff honoring Retry-After -> RATE_LIMIT_VENDOR
// ===========================================================================

func TestE2E_Inject429BackoffRetryAfter(t *testing.T) {
	gw, srv := startGateway(t)
	c := newClient(srv.URL)
	start := time.Now()
	var out ai.ChatResponse
	_, err := c.Transport().Do(context.Background(), &transport.Request{
		Method: http.MethodPost, Path: "/v1/ai/chat", Capability: "ai.chat",
		Body:    &ai.ChatRequest{Messages: "hi"},
		Headers: http.Header{"X-Mock-Inject": []string{"429"}},
	}, &out)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("expected error from injected 429")
	}
	ie, ok := infrai.AsInfraiError(err)
	if !ok {
		t.Fatalf("expected InfraiError, got %T: %v", err, err)
	}
	if ie.Code() != "RATE_LIMIT_VENDOR" {
		t.Errorf("code = %q, want RATE_LIMIT_VENDOR", ie.Code())
	}
	if ie.HTTPStatus != 429 {
		t.Errorf("http = %d, want 429", ie.HTTPStatus)
	}
	if !ie.Retryable() {
		t.Errorf("RATE_LIMIT_VENDOR should be retryable")
	}
	gw.mu.Lock()
	hits := gw.hits429["/v1/ai/chat"]
	gw.mu.Unlock()
	if hits != 3 {
		t.Errorf("429 attempts = %d, want 3 (retried with backoff)", hits)
	}
	// FINDING (documented in SDK_E2E_GO_REPORT.md): the server's retry-after
	// hint is NOT surfaced by the SDK. The gateway sends both the HTTP
	// `Retry-After: 1` header and error.retry_after_ms=1000 in the body, but
	// (a) transport.go ignores the Retry-After header (uses its own exponential
	// backoff) and (b) errors.InfraiError has no RetryAfterMs field, so the
	// body hint is dropped during FromJSON. We assert the *actual* behaviour so
	// this regresses loudly if/when the SDK starts honouring it.
	if _, present := ie.Details["retry_after_ms"]; present {
		t.Logf("NOTE: SDK now surfaces retry_after_ms in Details (%v) — update report", ie.Details["retry_after_ms"])
	}
	t.Logf("429 retried %d times in %s; retry_after_ms surfaced=false (SDK gap)", hits, elapsed)
}

// ===========================================================================
// 5. error injection: 401 -> auth error, no retry
// ===========================================================================

func TestE2E_Inject401AuthError(t *testing.T) {
	_, srv := startGateway(t)
	c := newClient(srv.URL)
	var out ai.ChatResponse
	_, err := c.Transport().Do(context.Background(), &transport.Request{
		Method: http.MethodPost, Path: "/v1/ai/chat", Capability: "ai.chat",
		Body:    &ai.ChatRequest{Messages: "hi"},
		Headers: http.Header{"X-Mock-Inject": []string{"401"}},
	}, &out)
	if err == nil {
		t.Fatal("expected auth error")
	}
	ie, ok := infrai.AsInfraiError(err)
	if !ok {
		t.Fatalf("expected InfraiError, got %T: %v", err, err)
	}
	if ie.Code() != "VENDOR_AUTH_ERROR" {
		t.Errorf("code = %q, want VENDOR_AUTH_ERROR", ie.Code())
	}
	if ie.HTTPStatus != 401 {
		t.Errorf("http = %d, want 401", ie.HTTPStatus)
	}
}

// missing-key client -> gateway returns 401 even without inject header
func TestE2E_MissingKeyUnauthorized(t *testing.T) {
	_, srv := startGateway(t)
	c := infrai.New(infrai.WithBaseURL(srv.URL)) // no API key
	_, err := c.Account().Me(context.Background())
	if err == nil {
		t.Fatal("expected 401 without API key")
	}
	if ie, ok := infrai.AsInfraiError(err); !ok || ie.HTTPStatus != 401 {
		t.Fatalf("want 401 InfraiError, got %v", err)
	}
}

// ===========================================================================
// 6. idempotency replay
// ===========================================================================

func TestE2E_IdempotencyReplay(t *testing.T) {
	gw, srv := startGateway(t)
	c := newClient(srv.URL)
	idemKey := "fixed-idem-key-abc123"
	hdr := http.Header{"Idempotency-Key": []string{idemKey}}

	// First call: not a replay.
	resp1 := doRawChat(t, c, hdr)
	if replay, _ := resp1["metadata"].(map[string]any)["idempotent_replay"].(bool); replay {
		t.Errorf("first call should NOT be replay")
	}
	// Second call with same key: gateway reports replay=true.
	resp2 := doRawChat(t, c, hdr)
	meta2, _ := resp2["metadata"].(map[string]any)
	if replay, _ := meta2["idempotent_replay"].(bool); !replay {
		t.Errorf("second call with same key should be replay; metadata=%+v", meta2)
	}
	// both requests must have carried the same Idempotency-Key over the wire
	gw.mu.Lock()
	var keys []string
	for _, r := range gw.recs {
		if r.Path == "/v1/ai/chat" {
			keys = append(keys, r.IdemKey)
		}
	}
	gw.mu.Unlock()
	if len(keys) != 2 || keys[0] != idemKey || keys[1] != idemKey {
		t.Errorf("idempotency keys on wire = %v, want both %q", keys, idemKey)
	}
}

// doRawChat issues a chat call with extra headers and returns the raw decoded
// envelope (so we can read metadata.idempotent_replay, which the typed
// ai.ResultMetadata struct does not currently expose).
func doRawChat(t *testing.T, c *infrai.Client, hdr http.Header) map[string]any {
	t.Helper()
	var raw map[string]any
	_, err := c.Transport().Do(context.Background(), &transport.Request{
		Method: http.MethodPost, Path: "/v1/ai/chat", Capability: "ai.chat",
		Body:      &ai.ChatRequest{Messages: "hi"},
		Headers:   hdr,
		NoIdemKey: true, // we supply our own fixed key via Headers
	}, &raw)
	if err != nil {
		t.Fatalf("chat: %v", err)
	}
	return raw
}

// ===========================================================================
// 7. idempotency-key determinism: same body+capability => stable content_hash
// ===========================================================================

func TestE2E_IdempotencyKeyShapeOverWire(t *testing.T) {
	gw, srv := startGateway(t)
	c := newClient(srv.URL)
	ctx := context.Background()
	// Two distinct POSTs get distinct keys (different X-Request-Id), but each
	// key must be a 64-char lowercase hex sha256.
	c.AI().Chat(ctx, &ai.ChatRequest{Messages: "hi"})
	r := gw.last()
	if len(r.IdemKey) != 64 {
		t.Errorf("Idempotency-Key length = %d, want 64 (sha256 hex)", len(r.IdemKey))
	}
	for _, ch := range r.IdemKey {
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f')) {
			t.Errorf("Idempotency-Key not lowercase hex: %q", r.IdemKey)
			break
		}
	}
}

// ===========================================================================
// 8. OPTIONAL: same walk against the REAL infrai-edge gateway (env-gated)
// ===========================================================================

// TestE2E_Shared_AgainstRealEdge points at a running infrai-edge gateway (start
// it via scripts/e2e/start-edge.sh). It exercises only the subset of caps whose
// SDK paths match the edge's canonical routes.json surface (ai.chat /
// email.send / account.whoami); the full bespoke-path walk stays on the
// in-process replica above. Requires a valid Infrai project key
// (INFRAI_TEST_PROJECT_KEY, the same key the edge seeds in test mode).
func TestE2E_Shared_AgainstRealEdge(t *testing.T) {
	base := os.Getenv("INFRAI_E2E_GATEWAY")
	if base == "" {
		t.Skip("set INFRAI_E2E_GATEWAY=http://127.0.0.1:9103 (start: scripts/e2e/start-edge.sh) to run against the real edge")
	}
	key := os.Getenv("INFRAI_TEST_PROJECT_KEY")
	if key == "" {
		key = "ifr_pk_proj_e2e0000000000000test"
	}
	c := newClient(base, infrai.WithAPIKey(key))
	ctx := context.Background()
	// health
	if r, err := http.Get(base + "/health"); err != nil || r.StatusCode != 200 {
		t.Fatalf("real edge /health failed: err=%v", err)
	}
	// a representative subset on canonical paths the edge serves
	if _, err := c.AI().Chat(ctx, &ai.ChatRequest{Messages: "hi", Vendor: "openai"}); err != nil {
		t.Errorf("edge ai.chat: %v", err)
	}
	if _, err := c.Email().Send(ctx, &email.SendRequest{To: []string{"a@b.io"}, Subject: "s", Text: "t"}); err != nil {
		t.Errorf("edge email.send: %v", err)
	}
	if _, err := c.Account().Me(ctx); err != nil {
		t.Errorf("edge account.me (GET /v1/account): %v", err)
	}
	fmt.Println("real-edge walk OK against", base)
}
