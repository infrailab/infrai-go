package routes

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestTableMatchesSSOT guards that routes/routes.go stays aligned with the SSOT
// infrai-spec/gateway/routes.json — if GW-FIX regenerates the JSON, this fails
// until the Go table is regenerated, eliminating hand-written path drift.
func TestTableMatchesSSOT(t *testing.T) {
	candidates := []string{}
	if root := os.Getenv("INFRAI_SPEC_ROOT"); root != "" {
		candidates = append(candidates, filepath.Join(root, "gateway", "routes.json"))
	}
	// go/routes/ -> ../../../infrai-spec/gateway/routes.json
	candidates = append(candidates, filepath.Join("..", "..", "..", "infrai-spec", "gateway", "routes.json"))

	var raw []byte
	var err error
	found := ""
	for _, c := range candidates {
		raw, err = os.ReadFile(c)
		if err == nil {
			found = c
			break
		}
	}
	if found == "" {
		t.Skipf("routes.json not found (tried %v); skipping SSOT guard", candidates)
	}

	var doc struct {
		Routes map[string]struct {
			Method     string   `json:"method"`
			Path       string   `json:"path"`
			Idempotent bool     `json:"idempotent"`
			Module     string   `json:"module"`
			PathParams []string `json:"path_params"`
		} `json:"routes"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse routes.json: %v", err)
	}

	if len(doc.Routes) != len(Table) {
		t.Errorf("route count: SSOT=%d, Go table=%d", len(doc.Routes), len(Table))
	}
	for cap, want := range doc.Routes {
		got, ok := Table[cap]
		if !ok {
			t.Errorf("missing capability %q in Go table", cap)
			continue
		}
		if got.Method != want.Method || got.Path != want.Path || got.Idempotent != want.Idempotent {
			t.Errorf("capability %q: Go=%+v, SSOT method=%s path=%s idem=%v",
				cap, got, want.Method, want.Path, want.Idempotent)
		}
	}
}

func TestResolvePathParams(t *testing.T) {
	method, path := Resolve("email.get", map[string]string{"id": "em_123"})
	if method != "GET" || path != "/v1/email/em_123" {
		t.Errorf("email.get resolved to %s %s", method, path)
	}
	_, p := Resolve("ai.realtime.token", nil)
	if p != "/v1/ai/realtime/token" {
		t.Errorf("ai.realtime.token = %s", p)
	}
}
