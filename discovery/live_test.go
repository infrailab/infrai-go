package discovery_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/infrailab/infrai-go/discovery"
)

// A LIVE detail for ai.chat carrying a DISTINCT vendor enum so we can prove the
// returned params reflect the LIVE data (not the embedded static shape, which
// has a `vendor` property with NO enum).
var liveVendors = []string{"openai", "anthropic", "deepseek", "moonshot"}

const liveAIChatDetail = `{
  "id": "ai.chat",
  "module": "ai-runtime",
  "namespace": "ai",
  "action": "chat",
  "method": "POST",
  "path": "/v1/ai/chat",
  "idempotent": true,
  "available": true,
  "vendors": ["openai","anthropic","deepseek","moonshot"],
  "regions": ["western","china"],
  "params": {
    "type": "object",
    "required": ["messages"],
    "properties": {
      "messages": {"type": "array"},
      "model": {"type": ["string","null"]},
      "vendor": {"type": ["string","null"], "enum": ["openai","anthropic","deepseek","moonshot"]}
    }
  },
  "errors": ["UNAUTHORIZED","RATE_LIMIT_VENDOR"],
  "examples": {"go": "client.AI().Chat(ctx, ...) // live"},
  "models_tracked": false
}`

const liveIndexDoc = `{
  "version": "live-1",
  "generated_at": "2026-05-26T00:00:00Z",
  "capabilities": [
    {"id":"ai.chat","module":"ai-runtime","namespace":"ai","method":"POST","path":"/v1/ai/chat","available":true,"regions":["western","china"],"vendors":["openai","anthropic","deepseek","moonshot"]},
    {"id":"email.send","module":"email","namespace":"email","method":"POST","path":"/v1/email/send","available":false,"regions":["western"],"vendors":[]}
  ]
}`

// liveServer serves canned discovery docs. envelope wraps the body in {ok,data}
// to exercise the unwrap path; notFound is the set of capability ids the detail
// endpoint answers 404 for.
func liveServer(t *testing.T, envelope bool, notFound map[string]bool) *httptest.Server {
	t.Helper()
	write := func(w http.ResponseWriter, raw string) {
		w.Header().Set("Content-Type", "application/json")
		if envelope {
			w.Write([]byte(`{"ok":true,"data":` + raw + `}`))
			return
		}
		w.Write([]byte(raw))
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/discovery":
			write(w, liveIndexDoc)
		case strings.HasPrefix(r.URL.Path, "/v1/discovery/"):
			cap := strings.TrimPrefix(r.URL.Path, "/v1/discovery/")
			if notFound[cap] {
				w.WriteHeader(http.StatusNotFound)
				w.Write([]byte(`{"error":{"code":"MODULE_NOT_FOUND","message":"unknown capability"}}`))
				return
			}
			if cap == "ai.chat" {
				write(w, liveAIChatDetail)
				return
			}
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error":{"code":"MODULE_NOT_FOUND","message":"unknown"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func newDiscoverer(baseURL string) *discovery.Discoverer {
	return discovery.NewDiscoverer(&http.Client{Timeout: 5 * time.Second}, baseURL)
}

// ---------------------------------------------------------------------------
// LIVE PATH — the edge answers; params reflect the CURRENT vendor enum
// ---------------------------------------------------------------------------

func TestLiveParamsReflectCurrentVendorEnum(t *testing.T) {
	srv := liveServer(t, false, nil)
	defer srv.Close()
	d := newDiscoverer(srv.URL)

	res, err := d.Params(context.Background(), "ai.chat")
	if err != nil {
		t.Fatalf("Params(ai.chat) live err: %v", err)
	}
	if res.Source != discovery.SourceLive {
		t.Fatalf("Source = %q, want %q", res.Source, discovery.SourceLive)
	}
	if res.Note != "" {
		t.Fatalf("live path should carry no offline note, got %q", res.Note)
	}
	if !res.Present {
		t.Fatal("ai.chat live schema should be Present")
	}
	enum := vendorEnum(t, res.Schema)
	if strings.Join(enum, ",") != strings.Join(liveVendors, ",") {
		t.Fatalf("vendor enum = %v, want the LIVE %v", enum, liveVendors)
	}
	if !contains(enum, "moonshot") {
		t.Fatalf("expected 'moonshot' (a vendor the static shape lacks) in %v", enum)
	}
}

func TestLiveHelpSurfacesVendorsAndSource(t *testing.T) {
	srv := liveServer(t, false, nil)
	defer srv.Close()
	d := newDiscoverer(srv.URL)

	info, err := d.Help(context.Background(), "ai.chat")
	if err != nil {
		t.Fatalf("Help(ai.chat) live err: %v", err)
	}
	if info.Source != discovery.SourceLive {
		t.Fatalf("Source = %q, want live", info.Source)
	}
	if strings.Join(info.Vendors, ",") != strings.Join(liveVendors, ",") {
		t.Fatalf("Vendors = %v, want %v", info.Vendors, liveVendors)
	}
	if !info.Available {
		t.Fatal("ai.chat should be Available on the live path")
	}
	// Availability is the stable field backfilled from the embedded manifest.
	if info.Availability == "" {
		t.Fatal("Availability should be backfilled from the static manifest")
	}
	if info.Method != "POST" || info.Path != "/v1/ai/chat" {
		t.Fatalf("method/path = %q %q", info.Method, info.Path)
	}
}

func TestLiveEnvelopeIsUnwrapped(t *testing.T) {
	srv := liveServer(t, true /* envelope */, nil)
	defer srv.Close()
	d := newDiscoverer(srv.URL)

	res, err := d.Params(context.Background(), "ai.chat")
	if err != nil {
		t.Fatalf("Params(ai.chat) enveloped live err: %v", err)
	}
	if res.Source != discovery.SourceLive {
		t.Fatalf("Source = %q, want live (envelope must be unwrapped)", res.Source)
	}
	enum := vendorEnum(t, res.Schema)
	if !contains(enum, "moonshot") {
		t.Fatalf("envelope-wrapped live enum not reflected: %v", enum)
	}
}

func TestLiveModulesCarryAvailableAndVendors(t *testing.T) {
	srv := liveServer(t, false, nil)
	defer srv.Close()
	d := newDiscoverer(srv.URL)

	res, err := d.Modules(context.Background())
	if err != nil {
		t.Fatalf("Modules() live err: %v", err)
	}
	if res.Source != discovery.SourceLive {
		t.Fatalf("Source = %q, want live", res.Source)
	}
	var aiRT *discovery.LiveModuleSummary
	for i := range res.Modules {
		if res.Modules[i].Module == "ai-runtime" {
			aiRT = &res.Modules[i]
		}
	}
	if aiRT == nil {
		t.Fatal("ai-runtime module missing from live modules result")
	}
	var chat *discovery.ModuleCapRow
	for i := range aiRT.Capabilities {
		if aiRT.Capabilities[i].ID == "ai.chat" {
			chat = &aiRT.Capabilities[i]
		}
	}
	if chat == nil {
		t.Fatal("ai.chat row missing")
	}
	if chat.Available == nil || !*chat.Available {
		t.Fatalf("ai.chat Available = %v, want true", chat.Available)
	}
	if strings.Join(chat.Vendors, ",") != strings.Join(liveVendors, ",") {
		t.Fatalf("ai.chat Vendors = %v, want %v", chat.Vendors, liveVendors)
	}
	if chat.Availability == "" {
		t.Fatal("ai.chat Availability should be backfilled from the static manifest")
	}
}

func TestLive404IsUnknownCapability(t *testing.T) {
	// A live 404 is an honest "unknown" — NOT a static fallback. It must return
	// an *UnknownCapabilityError with suggestions, never the stale static entry.
	srv := liveServer(t, false, map[string]bool{"ai.chatt": true})
	defer srv.Close()
	d := newDiscoverer(srv.URL)

	_, err := d.Help(context.Background(), "ai.chatt")
	if err == nil {
		t.Fatal("expected error for a live 404 capability")
	}
	var uce *discovery.UnknownCapabilityError
	if !errors.As(err, &uce) {
		t.Fatalf("expected *UnknownCapabilityError, got %T: %v", err, err)
	}
	if !contains(uce.Suggestions, "ai.chat") {
		t.Fatalf("expected 'ai.chat' in suggestions, got %v", uce.Suggestions)
	}
}

// ---------------------------------------------------------------------------
// FALLBACK PATH — edge down / 500 → labelled static-fallback + note
// ---------------------------------------------------------------------------

func TestFallbackOnServerDown(t *testing.T) {
	// A server that is started then immediately closed → connection refused.
	srv := liveServer(t, false, nil)
	srv.Close()
	d := newDiscoverer(srv.URL)

	res, err := d.Params(context.Background(), "ai.chat")
	if err != nil {
		t.Fatalf("Params should fall back, not error: %v", err)
	}
	if res.Source != discovery.SourceStaticFallback {
		t.Fatalf("Source = %q, want %q", res.Source, discovery.SourceStaticFallback)
	}
	if !strings.Contains(res.Note, "offline") {
		t.Fatalf("fallback should carry an offline note, got %q", res.Note)
	}
	// The stable shape still carries the param STRUCTURE (required: messages).
	var schema map[string]json.RawMessage
	if err := json.Unmarshal(res.Schema, &schema); err != nil {
		t.Fatalf("fallback schema not valid JSON: %v", err)
	}
	if _, ok := schema["properties"]; !ok {
		t.Fatalf("fallback ai.chat schema missing properties: %v", schema)
	}
}

func TestFallbackOn500(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":{"code":"INTERNAL_ERROR"}}`))
	}))
	defer srv.Close()
	d := newDiscoverer(srv.URL)

	info, err := d.Help(context.Background(), "ai.chat")
	if err != nil {
		t.Fatalf("Help should fall back on 500, not error: %v", err)
	}
	if info.Source != discovery.SourceStaticFallback {
		t.Fatalf("Source = %q, want static-fallback on 500", info.Source)
	}
	if !strings.Contains(info.Note, "offline") {
		t.Fatalf("expected offline note, got %q", info.Note)
	}
	if info.ID != "ai.chat" || info.Method == "" {
		t.Fatalf("fallback entry not populated: %+v", info)
	}
}

func TestFallbackModulesLabelled(t *testing.T) {
	srv := liveServer(t, false, nil)
	srv.Close()
	d := newDiscoverer(srv.URL)

	res, err := d.Modules(context.Background())
	if err != nil {
		t.Fatalf("Modules should fall back: %v", err)
	}
	if res.Source != discovery.SourceStaticFallback {
		t.Fatalf("Source = %q, want static-fallback", res.Source)
	}
	if !strings.Contains(res.Note, "offline") {
		t.Fatalf("expected offline note, got %q", res.Note)
	}
	found := false
	for _, m := range res.Modules {
		if m.Module == "ai-runtime" {
			found = true
		}
	}
	if !found {
		t.Fatal("ai-runtime missing from fallback modules")
	}
}

func TestFallbackNonJSONBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("<html>not json</html>"))
	}))
	defer srv.Close()
	d := newDiscoverer(srv.URL)

	res, err := d.Params(context.Background(), "ai.chat")
	if err != nil {
		t.Fatalf("Params should fall back on non-JSON: %v", err)
	}
	if res.Source != discovery.SourceStaticFallback {
		t.Fatalf("Source = %q, want static-fallback on non-JSON body", res.Source)
	}
}

func TestFallbackUnknownIDStillErrors(t *testing.T) {
	// Edge down + a truly unknown id → the static fallback still returns an
	// *UnknownCapabilityError (not a fabricated entry).
	srv := liveServer(t, false, nil)
	srv.Close()
	d := newDiscoverer(srv.URL)

	if _, err := d.Help(context.Background(), "nope.nope"); err == nil {
		t.Fatal("expected UnknownCapabilityError for unknown id on fallback")
	}
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func vendorEnum(t *testing.T, schema json.RawMessage) []string {
	t.Helper()
	var s struct {
		Properties struct {
			Vendor struct {
				Enum []string `json:"enum"`
			} `json:"vendor"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(schema, &s); err != nil {
		t.Fatalf("schema not valid JSON: %v", err)
	}
	return s.Properties.Vendor.Enum
}

func contains(ss []string, want string) bool {
	for _, s := range ss {
		if s == want {
			return true
		}
	}
	return false
}
