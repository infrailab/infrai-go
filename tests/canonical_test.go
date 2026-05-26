package tests

import (
	"math"
	"strings"
	"testing"

	"github.com/infrailab/infrai-go/canonical"
)

// TestCanonicalParityFixtures asserts byte-identical output across (input,
// expected) pairs. The expected strings are produced by the Python / TS
// canonical implementations and pinned here as the cross-language contract.
// All canonical output ends with a single trailing LF (0x0a).
func TestCanonicalParityFixtures(t *testing.T) {
	cases := []struct {
		name string
		in   any
		want string
	}{
		{"empty-object", map[string]any{}, "{}\n"},
		{"empty-array", []any{}, "[]\n"},
		{"null", nil, "null\n"},
		{"bool-true", true, "true\n"},
		{"bool-false", false, "false\n"},
		{"plain-int", 42, "42\n"},
		{"negative-int", -7, "-7\n"},
		{"float-trunc", 1.0, "1\n"},
		{"string-ascii", "hello", "\"hello\"\n"},
		// non-ASCII stays literal (no \uXXXX escapes)
		{"string-unicode", "café", "\"café\"\n"},
		{"string-cjk", "你好", "\"你好\"\n"},
		{"escape-quote", `a"b`, "\"a\\\"b\"\n"},
		{"escape-backslash", `a\b`, "\"a\\\\b\"\n"},
		{"escape-newline", "a\nb", "\"a\\nb\"\n"},
		{"escape-tab", "a\tb", "\"a\\tb\"\n"},
		// sort order: lexicographic on UTF-8 code points
		{"key-order-flat", map[string]any{"b": 1, "a": 2}, "{\"a\":2,\"b\":1}\n"},
		{"key-order-mixed", map[string]any{"z": 1, "A": 2, "a": 3},
			"{\"A\":2,\"a\":3,\"z\":1}\n"},
		// nested
		{"nested", map[string]any{
			"k": map[string]any{"y": []any{1, 2, 3}, "x": false},
		}, "{\"k\":{\"x\":false,\"y\":[1,2,3]}}\n"},
		// no whitespace
		{"array-ints", []any{1, 2, 3}, "[1,2,3]\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := canonical.Marshal(tc.in)
			if err != nil {
				t.Fatalf("Marshal err: %v", err)
			}
			if string(got) != tc.want {
				t.Errorf("\n got = %q\nwant = %q", string(got), tc.want)
			}
		})
	}
}

// TestCanonicalTrailingNewline asserts every output ends with a single LF
// (byte 0x0a) — part of the cross-language contract.
func TestCanonicalTrailingNewline(t *testing.T) {
	inputs := []any{
		map[string]any{}, []any{}, nil, true, 42, "x",
		map[string]any{"a": 1},
	}
	for _, in := range inputs {
		got, err := canonical.Marshal(in)
		if err != nil {
			t.Fatalf("Marshal err: %v", err)
		}
		if len(got) == 0 || got[len(got)-1] != '\n' {
			t.Errorf("missing trailing LF: %q", string(got))
		}
		// exactly one trailing LF (not multiple)
		if len(got) >= 2 && got[len(got)-2] == '\n' {
			t.Errorf("double trailing LF: %q", string(got))
		}
	}
}

func TestCanonicalDeterministicAcrossRuns(t *testing.T) {
	in := map[string]any{
		"to":   "alice@example.com",
		"from": "noreply@infrailab.com",
		"vars": map[string]any{"name": "Alice", "code": 12345},
	}
	a, err := canonical.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 64; i++ {
		b, err := canonical.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		if string(a) != string(b) {
			t.Fatalf("non-deterministic: %q != %q", a, b)
		}
	}
}

func TestCanonicalStructWithJSONTags(t *testing.T) {
	type Req struct {
		To       string `json:"to"`
		Body     string `json:"body"`
		Priority int    `json:"priority,omitempty"`
	}
	got, err := canonical.Marshal(&Req{To: "x", Body: "y"})
	if err != nil {
		t.Fatal(err)
	}
	want := "{\"body\":\"y\",\"to\":\"x\"}\n"
	if string(got) != want {
		t.Fatalf("got %q want %q", string(got), want)
	}
}

func TestCanonicalRejectsNaNInf(t *testing.T) {
	// Go's encoding/json rejects NaN/Inf during the json.Marshal step before
	// canonical even sees them. We assert the error path returns *some* error.
	bad := map[string]any{"x": math.Inf(1)}
	if _, err := canonical.Marshal(bad); err == nil {
		t.Fatal("expected error for +Inf")
	}
	bad2 := map[string]any{"x": math.NaN()}
	if _, err := canonical.Marshal(bad2); err == nil {
		t.Fatal("expected error for NaN")
	}
}

func TestCanonicalMustMarshal(t *testing.T) {
	b := canonical.MustMarshal(map[string]any{"a": 1})
	if string(b) != "{\"a\":1}\n" {
		t.Fatalf("got %q", string(b))
	}
}

func TestCanonicalEscapesControlChars(t *testing.T) {
	// 0x01 should become \u0001 in canonical JSON
	got, err := canonical.Marshal("\x01")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "\\u0001") {
		t.Fatalf("expected control-char escape, got %q", string(got))
	}
}
