package idempotency

import (
	"strings"
	"testing"
)

func TestContentHashDeterministic(t *testing.T) {
	a, err := ContentHash(map[string]any{"a": 1, "b": 2})
	if err != nil {
		t.Fatal(err)
	}
	b, err := ContentHash(map[string]any{"b": 2, "a": 1}) // key order swapped
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("expected same hash, got %s != %s", a, b)
	}
}

func TestContentHashDifferentForDifferentBody(t *testing.T) {
	a, _ := ContentHash(map[string]any{"x": 1})
	b, _ := ContentHash(map[string]any{"x": 2})
	if a == b {
		t.Fatal("expected distinct hashes")
	}
}

func TestContentHashNil(t *testing.T) {
	a, err := ContentHash(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != 64 {
		t.Fatalf("expected 64-hex sha256, got %d chars", len(a))
	}
}

func TestKeyFormula(t *testing.T) {
	k1, _ := Key("acct_1", "req_1", "ai.chat", map[string]any{"x": 1})
	k2, _ := Key("acct_1", "req_1", "ai.chat", map[string]any{"x": 1})
	if k1 != k2 {
		t.Fatalf("expected stable key, got %s != %s", k1, k2)
	}
	k3, _ := Key("acct_1", "req_DIFF", "ai.chat", map[string]any{"x": 1})
	if k1 == k3 {
		t.Fatal("different request_id should yield different key")
	}
	k4, _ := Key("acct_1", "req_1", "ai.chat", map[string]any{"x": 2})
	if k1 == k4 {
		t.Fatal("different body should yield different key")
	}
}

func TestNewRequestIDFormat(t *testing.T) {
	id := NewRequestID()
	if len(id) != 36 {
		t.Fatalf("expected UUID length 36, got %d (%q)", len(id), id)
	}
	if strings.Count(id, "-") != 4 {
		t.Fatalf("expected 4 dashes, got %d (%q)", strings.Count(id, "-"), id)
	}
	// v7 has the 7 nibble in position 14 (index 14 of "xxxxxxxx-xxxx-7xxx-..." )
	if id[14] != '7' {
		t.Fatalf("expected UUID v7 (nibble '7' at index 14), got %c in %q", id[14], id)
	}
}

func TestNewRequestIDIsUnique(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 1000; i++ {
		id := NewRequestID()
		if seen[id] {
			t.Fatalf("duplicate id at iter %d: %s", i, id)
		}
		seen[id] = true
	}
}
