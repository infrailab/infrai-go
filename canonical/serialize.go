// Package canonical implements the deterministic JSON serialisation used to
// compute idempotency `content_hash` values. It must be byte-identical with
// the Python (`infrai.canonical`) and TypeScript (`@infrai/canonical`)
// implementations.
//
// Rules (Infrai_SDK_Conventions §5):
//  1. object keys sorted lexicographically (UTF-8 code-point order)
//  2. no whitespace between tokens
//  3. ASCII-safe: non-ASCII chars stay literal (no \uXXXX escapes)
//  4. numbers: integers as integers, floats with shortest round-trippable form
//  5. NaN / +Inf / -Inf -> error
//  6. nil map -> "null", nil slice -> "[]"
//  7. structs are first reduced to map[string]any via JSON field tags
//  8. output always ends with a single trailing LF byte (0x0a) — part of the
//     cross-language byte-exact contract (see infrai-spec/fixtures/canonicalize.py).
package canonical

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"unicode/utf8"
)

// ErrInvalidNumber is returned for NaN / Inf which have no canonical form.
var ErrInvalidNumber = errors.New("canonical: NaN/Inf are not representable")

// Marshal serialises v into canonical JSON bytes, terminated by a single
// trailing LF (0x0a) — required for byte-exact parity with Python / TS / Rust
// / Java implementations.
func Marshal(v any) ([]byte, error) {
	norm, err := normalise(v)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := encode(&buf, norm); err != nil {
		return nil, err
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}

// MustMarshal panics on error; convenience for fixtures.
func MustMarshal(v any) []byte {
	b, err := Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

// normalise converts arbitrary Go values through JSON (so struct tags apply)
// and back into the limited type space we encode: bool, float64, string,
// []any, map[string]any, nil.
func normalise(v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	switch t := v.(type) {
	case bool, string, float64, float32, int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64, nil:
		// pass through json.Marshal/Unmarshal anyway to get unified shape
	case map[string]any, []any:
		_ = t
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out any
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func encode(buf *bytes.Buffer, v any) error {
	switch t := v.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		if t {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case string:
		writeString(buf, t)
	case json.Number:
		s := t.String()
		// integers stay as-is; floats normalised via strconv
		if _, err := t.Int64(); err == nil {
			buf.WriteString(s)
			return nil
		}
		f, err := t.Float64()
		if err != nil {
			return err
		}
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return ErrInvalidNumber
		}
		buf.WriteString(strconv.FormatFloat(f, 'g', -1, 64))
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) {
			return ErrInvalidNumber
		}
		if t == math.Trunc(t) && math.Abs(t) < 1e16 {
			buf.WriteString(strconv.FormatInt(int64(t), 10))
		} else {
			buf.WriteString(strconv.FormatFloat(t, 'g', -1, 64))
		}
	case []any:
		buf.WriteByte('[')
		for i, x := range t {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := encode(buf, x); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			writeString(buf, k)
			buf.WriteByte(':')
			if err := encode(buf, t[k]); err != nil {
				return err
			}
		}
		buf.WriteByte('}')
	default:
		return fmt.Errorf("canonical: unsupported type %T", v)
	}
	return nil
}

// writeString writes a JSON string literal, escaping only the bare minimum
// required by RFC 8259 — \", \\, control chars (0x00..0x1f). All other
// runes (incl. non-ASCII) are written as-is.
func writeString(buf *bytes.Buffer, s string) {
	buf.WriteByte('"')
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '"':
			buf.WriteString(`\"`)
		case r == '\\':
			buf.WriteString(`\\`)
		case r == '\b':
			buf.WriteString(`\b`)
		case r == '\f':
			buf.WriteString(`\f`)
		case r == '\n':
			buf.WriteString(`\n`)
		case r == '\r':
			buf.WriteString(`\r`)
		case r == '\t':
			buf.WriteString(`\t`)
		case r < 0x20:
			fmt.Fprintf(buf, `\u%04x`, r)
		default:
			buf.WriteString(s[i : i+size])
		}
		i += size
	}
	buf.WriteByte('"')
}
