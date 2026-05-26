package discovery_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/infrailab/infrai-go/discovery"
)

// TestManifestContract guards against drift: the embedded manifest must be the
// v1 schema and carry exactly 84 capabilities. If the SSOT changes, re-sync
// (scripts/sync-discovery.sh) and update this count deliberately.
func TestManifestContract(t *testing.T) {
	if err := discovery.LoadError(); err != nil {
		t.Fatalf("embedded manifest failed to parse: %v", err)
	}
	if v := discovery.Version(); v != "v1" {
		t.Fatalf("manifest version = %q, want \"v1\"", v)
	}
	if n := len(discovery.Capabilities()); n != 84 {
		t.Fatalf("capability count = %d, want 84 (re-sync manifest if SSOT changed)", n)
	}
	regions := discovery.Regions()
	if len(regions) == 0 {
		t.Fatal("Regions() empty")
	}
}

func TestParamsAiChatPresent(t *testing.T) {
	res, err := discovery.Params("ai.chat")
	if err != nil {
		t.Fatalf("Params(ai.chat) err: %v", err)
	}
	if !res.Present {
		t.Fatal("ai.chat should have a non-empty params schema (Present=true)")
	}
	if len(res.Params) == 0 || string(res.Params) == "{}" {
		t.Fatalf("ai.chat params schema looks empty: %q", string(res.Params))
	}
	// Must be valid JSON with a "properties" object.
	var schema map[string]json.RawMessage
	if err := json.Unmarshal(res.Params, &schema); err != nil {
		t.Fatalf("params not valid JSON object: %v", err)
	}
	if _, ok := schema["properties"]; !ok {
		t.Fatalf("ai.chat schema missing 'properties': %v", schema)
	}
	if res.Note != "" {
		t.Fatalf("present schema should carry no Note, got %q", res.Note)
	}
}

func TestParamsEmptyHandledHonestly(t *testing.T) {
	// account.activate has empty params in the manifest — must be reported
	// honestly (Present=false + a Note), never fabricated.
	res, err := discovery.Params("account.activate")
	if err != nil {
		t.Fatalf("Params(account.activate) err: %v", err)
	}
	if res.Present {
		t.Fatal("account.activate should report Present=false (empty params)")
	}
	if res.Note == "" {
		t.Fatal("empty params should carry an explanatory Note")
	}
}

func TestExamplesAiChatGo(t *testing.T) {
	res, err := discovery.Examples("ai.chat", "go")
	if err != nil {
		t.Fatalf("Examples(ai.chat, go) err: %v", err)
	}
	if !res.IsCapability {
		t.Fatal("expected IsCapability=true")
	}
	if res.Code == "" {
		t.Fatal("ai.chat should have a Go example (Code non-empty)")
	}
	if res.Note != "" {
		t.Fatalf("present example should carry no Note, got %q", res.Note)
	}
}

func TestExamplesMissingLangIsHonest(t *testing.T) {
	// Find a capability that has at least one example but is missing some lang.
	// account.activate has no examples at all — assert honest fallback.
	res, err := discovery.Examples("account.activate", "go")
	if err != nil {
		t.Fatalf("Examples(account.activate, go) err: %v", err)
	}
	if res.Code != "" {
		t.Fatalf("did not expect a fabricated example, got %q", res.Code)
	}
	if res.Note == "" {
		t.Fatal("missing example should carry a Note")
	}
}

func TestExamplesNoLangReturnsAllForCapability(t *testing.T) {
	res, err := discovery.Examples("ai.chat", "")
	if err != nil {
		t.Fatalf("Examples(ai.chat, \"\") err: %v", err)
	}
	if res.ByCapability == nil || res.ByCapability["ai.chat"] == nil {
		t.Fatal("expected ByCapability[ai.chat] map")
	}
	if _, ok := res.ByCapability["ai.chat"]["go"]; !ok {
		t.Fatal("expected a go example in ai.chat's example map")
	}
	if len(res.AvailableLangs) == 0 {
		t.Fatal("expected non-empty AvailableLangs")
	}
}

func TestExamplesByModule(t *testing.T) {
	// "ai" is a namespace; the ai-runtime module slug also works. Use the
	// module slug from a known capability.
	entry, err := discovery.Get("ai.chat")
	if err != nil {
		t.Fatalf("Get(ai.chat): %v", err)
	}
	res, err := discovery.Examples(entry.Module, "go")
	if err != nil {
		t.Fatalf("Examples(%q, go) err: %v", entry.Module, err)
	}
	if res.IsCapability {
		t.Fatal("module query should report IsCapability=false")
	}
	if len(res.ByCapability) == 0 {
		t.Fatalf("expected at least one capability with a go example in module %q", entry.Module)
	}
}

func TestHelpUnknownIDReturnsError(t *testing.T) {
	_, err := discovery.Help("ai.chatt")
	if err == nil {
		t.Fatal("expected error for unknown capability")
	}
	var uce *discovery.UnknownCapabilityError
	if !errors.As(err, &uce) {
		t.Fatalf("expected *UnknownCapabilityError, got %T: %v", err, err)
	}
	if uce.ID != "ai.chatt" {
		t.Fatalf("error ID = %q", uce.ID)
	}
	// "did you mean" should cheaply suggest ai.chat (substring match).
	found := false
	for _, s := range uce.Suggestions {
		if s == "ai.chat" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected 'ai.chat' in suggestions, got %v", uce.Suggestions)
	}
}

func TestParamsUnknownIDReturnsError(t *testing.T) {
	if _, err := discovery.Params("nope.nope"); err == nil {
		t.Fatal("expected error from Params on unknown id")
	}
}

func TestExamplesUnknownIDReturnsError(t *testing.T) {
	if _, err := discovery.Examples("totally-unknown", "go"); err == nil {
		t.Fatal("expected error from Examples on unknown id/module")
	}
}

func TestModulesCarryRegionAndAvailability(t *testing.T) {
	mods := discovery.Modules()
	if len(mods) == 0 {
		t.Fatal("Modules() returned nothing")
	}
	totalCaps := 0
	for _, m := range mods {
		if m.Module == "" {
			t.Fatal("module summary missing module name")
		}
		if len(m.Capabilities) == 0 {
			t.Fatalf("module %q has no capabilities", m.Module)
		}
		if len(m.Availability) == 0 {
			t.Fatalf("module %q missing availability tiers", m.Module)
		}
		if len(m.Regions) == 0 {
			t.Fatalf("module %q missing regions", m.Module)
		}
		totalCaps += len(m.Capabilities)
	}
	// Every capability belongs to exactly one module, so the sum equals 84.
	if totalCaps != len(discovery.Capabilities()) {
		t.Fatalf("module capability sum = %d, want %d", totalCaps, len(discovery.Capabilities()))
	}
}

func TestCapabilityFieldsPopulated(t *testing.T) {
	c, err := discovery.Get("ai.chat")
	if err != nil {
		t.Fatalf("Get(ai.chat): %v", err)
	}
	if c.ID != "ai.chat" || c.Namespace != "ai" || c.Action != "chat" {
		t.Fatalf("unexpected id/namespace/action: %+v", c)
	}
	if c.Method == "" || c.Path == "" || c.Module == "" {
		t.Fatalf("method/path/module not populated: %+v", c)
	}
	if c.Availability == "" || len(c.Regions) == 0 {
		t.Fatalf("availability/regions not populated: %+v", c)
	}
}

func TestCoverageIsValidJSON(t *testing.T) {
	cov := discovery.Coverage()
	if len(cov) == 0 {
		t.Fatal("coverage empty")
	}
	var m map[string]any
	if err := json.Unmarshal(cov, &m); err != nil {
		t.Fatalf("coverage not valid JSON: %v", err)
	}
	if _, ok := m["capabilities_total"]; !ok {
		t.Fatalf("coverage missing capabilities_total: %v", m)
	}
}
