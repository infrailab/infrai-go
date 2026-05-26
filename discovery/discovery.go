// Package discovery is the in-language §13.5 self-discovery surface for the Go
// SDK. It is a pure, dependency-free reader over the SHARED self-discovery
// manifest (infrai-spec/discovery/manifest.json), embedded into the compiled
// binary so there is no runtime file dependency.
//
// It mirrors the protocol's `help / params / examples / modules list` verbs as
// a library API, in parity with the Python (infrai.discover) and TypeScript
// (@infrai/sdk discover) SDKs:
//
//	import "github.com/infrailab/infrai-go/discovery"
//
//	discovery.Capabilities()                  // every capability entry
//	discovery.Modules()                        // grouped by module + region/availability
//	discovery.Help("ai.chat")                  // one capability entry (err on unknown id)
//	discovery.Params("ai.chat")                // params JSON Schema + present flag
//	discovery.Examples("ai.chat", "go")        // example code (or available langs)
//
// SSOT discipline: every value comes from the embedded manifest. Nothing is
// hand-authored. The manifest's reality is surfaced honestly: only a minority
// of capabilities publish a non-empty params schema (Params reports present=
// false for the rest), and not every capability has an example in every
// language (Examples reports the langs that DO exist, never a fabricated one).
package discovery

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// ExampleLangs is the closed set of languages an example may be emitted for.
// `json` is the request payload sample; the rest are SDK call snippets.
var ExampleLangs = []string{"python", "typescript", "go", "rust", "java", "json"}

// Capability is one entry of the discovery manifest's `capabilities` array.
// All fields are populated from the SSOT-generated manifest — never edited by
// hand. Params is the request JSON Schema (an empty object when none is
// published yet). Examples maps a language (see ExampleLangs) to a code/payload
// string; absent languages are simply not present in the map.
type Capability struct {
	ID               string            `json:"id"`
	Module           string            `json:"module"`
	Namespace        string            `json:"namespace"`
	Action           string            `json:"action"`
	Method           string            `json:"method"`
	Path             string            `json:"path"`
	Idempotent       bool              `json:"idempotent"`
	Availability     string            `json:"availability"`
	Regions          []string          `json:"regions"`
	Summary          string            `json:"summary"`
	RequestSchemaRef *string           `json:"request_schema_ref"`
	Params           json.RawMessage   `json:"params"`
	Errors           []string          `json:"errors"`
	Examples         map[string]string `json:"examples"`
}

// Manifest is the top-level shape of infrai-spec/discovery/manifest.json.
type Manifest struct {
	Version       string          `json:"version"`
	GeneratedFrom string          `json:"generated_from"`
	GeneratedNote string          `json:"generated_note"`
	Regions       []string        `json:"regions"`
	Capabilities  []Capability    `json:"capabilities"`
	Coverage      json.RawMessage `json:"coverage"`
}

// ModuleSummary groups a module's capabilities with the union of regions and
// availability tiers across them — the data behind §13.5's `modules list`.
type ModuleSummary struct {
	Module       string   `json:"module"`
	Capabilities []string `json:"capabilities"` // capability ids, sorted
	Availability []string `json:"availability"` // union of availability tiers, sorted
	Regions      []string `json:"regions"`      // union of regions, sorted
}

// ParamsResult is the honest result of Params: the JSON Schema plus a Present
// flag and (when absent) a Note explaining the gap. Schema is never fabricated.
type ParamsResult struct {
	ID               string          `json:"id"`
	Present          bool            `json:"present"`
	Params           json.RawMessage `json:"params"`
	RequestSchemaRef *string         `json:"request_schema_ref"`
	Note             string          `json:"note,omitempty"`
}

// ExamplesResult is the result of Examples. For a capability query, Code holds
// the requested-lang snippet (empty + Note when that lang is missing). For a
// module query (or a lang-less capability query) ByCapability carries the per-
// capability example maps. AvailableLangs always lists the langs that exist.
type ExamplesResult struct {
	Query          string                       `json:"query"`
	IsCapability   bool                         `json:"is_capability"`
	Lang           string                       `json:"lang,omitempty"`
	Code           string                       `json:"code,omitempty"`
	AvailableLangs []string                     `json:"available_langs"`
	ByCapability   map[string]map[string]string `json:"by_capability,omitempty"`
	Note           string                       `json:"note,omitempty"`
}

// UnknownCapabilityError is returned by Help/Params/Examples for an id that is
// not in the manifest. It carries best-effort "did you mean" suggestions.
type UnknownCapabilityError struct {
	ID          string
	Suggestions []string
}

// Error implements error.
func (e *UnknownCapabilityError) Error() string {
	if len(e.Suggestions) > 0 {
		return fmt.Sprintf("discovery: unknown capability %q. did you mean: %s? (try discovery.CapabilityIDs())",
			e.ID, strings.Join(e.Suggestions, ", "))
	}
	return fmt.Sprintf("discovery: unknown capability %q (try discovery.CapabilityIDs())", e.ID)
}

// ---------------------------------------------------------------------------
// embedded manifest load (parsed once, lazily)
// ---------------------------------------------------------------------------

var (
	loadOnce sync.Once
	manifest Manifest
	byID     map[string]Capability
	loadErr  error
)

func load() {
	loadOnce.Do(func() {
		if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
			loadErr = fmt.Errorf("discovery: parsing embedded manifest: %w", err)
			return
		}
		byID = make(map[string]Capability, len(manifest.Capabilities))
		for _, c := range manifest.Capabilities {
			byID[c.ID] = c
		}
	})
}

// LoadError reports any error encountered parsing the embedded manifest. It is
// nil in all normal builds (the manifest is validated at generation time); it
// exists so callers can surface a clear message if a corrupt copy is vendored.
func LoadError() error { load(); return loadErr }

// Version returns the manifest schema version (e.g. "v1").
func Version() string { load(); return manifest.Version }

// Regions returns the regions this manifest spans (e.g. ["western","china"]).
func Regions() []string { load(); return append([]string(nil), manifest.Regions...) }

// Coverage returns the manifest's honest coverage stats as raw JSON
// (totals, with_params, per-language example counts).
func Coverage() json.RawMessage { load(); return manifest.Coverage }

// Raw returns the parsed top-level manifest (for advanced callers).
func Raw() Manifest { load(); return manifest }

// ---------------------------------------------------------------------------
// listings
// ---------------------------------------------------------------------------

// Capabilities returns every capability entry, sorted by id.
func Capabilities() []Capability {
	load()
	out := make([]Capability, len(manifest.Capabilities))
	copy(out, manifest.Capabilities)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// CapabilityIDs returns every capability id, sorted.
func CapabilityIDs() []string {
	load()
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// Has reports whether id is a known capability.
func Has(id string) bool {
	load()
	_, ok := byID[id]
	return ok
}

// Modules returns capabilities grouped by module, each row carrying the union
// of regions and availability tiers across its capabilities — §13.5's
// `modules list`, sorted by module name.
func Modules() []ModuleSummary {
	load()
	type acc struct {
		caps  []string
		avail map[string]struct{}
		regs  map[string]struct{}
	}
	grouped := map[string]*acc{}
	for _, c := range manifest.Capabilities {
		mod := c.Module
		if mod == "" {
			mod = "(unknown)"
		}
		g := grouped[mod]
		if g == nil {
			g = &acc{avail: map[string]struct{}{}, regs: map[string]struct{}{}}
			grouped[mod] = g
		}
		g.caps = append(g.caps, c.ID)
		av := c.Availability
		if av == "" {
			av = "ga"
		}
		g.avail[av] = struct{}{}
		for _, r := range c.Regions {
			g.regs[r] = struct{}{}
		}
	}
	out := make([]ModuleSummary, 0, len(grouped))
	for mod, g := range grouped {
		out = append(out, ModuleSummary{
			Module:       mod,
			Capabilities: sortedUnique(g.caps),
			Availability: keysSorted(g.avail),
			Regions:      keysSorted(g.regs),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Module < out[j].Module })
	return out
}

// ---------------------------------------------------------------------------
// single-capability lookups
// ---------------------------------------------------------------------------

// Get returns the raw manifest entry for id, or an *UnknownCapabilityError.
func Get(id string) (Capability, error) {
	load()
	if c, ok := byID[id]; ok {
		return c, nil
	}
	return Capability{}, &UnknownCapabilityError{ID: id, Suggestions: Suggest(id, 3)}
}

// Help returns the full capability entry for id (the data behind §13.5
// `infrai help`). It returns an *UnknownCapabilityError for an unknown id.
func Help(id string) (Capability, error) { return Get(id) }

// Params returns the request params JSON Schema for id along with a present
// flag (false when the manifest publishes no schema for it yet — honest, NOT a
// fabricated shape). It returns an *UnknownCapabilityError for an unknown id.
func Params(id string) (ParamsResult, error) {
	c, err := Get(id)
	if err != nil {
		return ParamsResult{}, err
	}
	present := schemaPresent(c.Params)
	res := ParamsResult{
		ID:               c.ID,
		Present:          present,
		Params:           c.Params,
		RequestSchemaRef: c.RequestSchemaRef,
	}
	if !present {
		if c.RequestSchemaRef != nil && *c.RequestSchemaRef != "" {
			res.Note = fmt.Sprintf("no machine-readable params schema is published for %q yet; reference: %s. "+
				"See discovery.Examples(%q, \"go\") / the SDK module types.", c.ID, *c.RequestSchemaRef, c.ID)
		} else {
			res.Note = fmt.Sprintf("no machine-readable params schema is published for %q yet; "+
				"see discovery.Examples(%q, \"go\") / the SDK module types for the request shape.", c.ID, c.ID)
		}
	}
	return res, nil
}

// Examples returns example code for a capability id, or for a module slug.
//
//   - Capability id with lang: the snippet for that lang in Code; if that lang
//     is absent, Code is "" and Note + AvailableLangs report what exists.
//   - Capability id without lang (lang==""): ByCapability carries the full
//     {lang: code} map for that capability.
//   - Module slug: ByCapability carries each member capability's example map
//     (filtered to lang when given). AvailableLangs is the union across them.
//
// It returns an *UnknownCapabilityError when idOrModule matches neither a
// capability nor a module.
func Examples(idOrModule, lang string) (ExamplesResult, error) {
	load()
	if c, ok := byID[idOrModule]; ok {
		avail := keysSortedStr(c.Examples)
		if lang != "" {
			res := ExamplesResult{
				Query:          idOrModule,
				IsCapability:   true,
				Lang:           lang,
				AvailableLangs: avail,
			}
			if code, ok := c.Examples[lang]; ok {
				res.Code = code
			} else if len(avail) > 0 {
				res.Note = fmt.Sprintf("no %q example for %q; available: %s.", lang, c.ID, strings.Join(avail, ", "))
			} else {
				res.Note = fmt.Sprintf("no examples published for %q yet.", c.ID)
			}
			return res, nil
		}
		res := ExamplesResult{
			Query:          idOrModule,
			IsCapability:   true,
			AvailableLangs: avail,
			ByCapability:   map[string]map[string]string{c.ID: copyExamples(c.Examples)},
		}
		if len(avail) == 0 {
			res.Note = fmt.Sprintf("no examples published for %q yet.", c.ID)
		}
		return res, nil
	}

	// Treat as a module slug or namespace.
	members := membersOf(idOrModule)
	if len(members) == 0 {
		return ExamplesResult{}, &UnknownCapabilityError{ID: idOrModule, Suggestions: Suggest(idOrModule, 3)}
	}
	res := ExamplesResult{
		Query:        idOrModule,
		IsCapability: false,
		ByCapability: map[string]map[string]string{},
	}
	langSet := map[string]struct{}{}
	for _, c := range members {
		for l := range c.Examples {
			langSet[l] = struct{}{}
		}
		if lang != "" {
			if code, ok := c.Examples[lang]; ok {
				res.ByCapability[c.ID] = map[string]string{lang: code}
			}
		} else if len(c.Examples) > 0 {
			res.ByCapability[c.ID] = copyExamples(c.Examples)
		}
	}
	res.AvailableLangs = keysSorted(langSet)
	if lang != "" {
		res.Lang = lang
		if _, ok := langSet[lang]; !ok {
			avail := "(none)"
			if len(res.AvailableLangs) > 0 {
				avail = strings.Join(res.AvailableLangs, ", ")
			}
			res.Note = fmt.Sprintf("no %q examples in module %q; available: %s.", lang, idOrModule, avail)
		}
	}
	return res, nil
}

// Suggest returns up to limit best-effort "did you mean" ids for an unknown id.
// It ranks by (in order): substring match, small edit distance (catches typos
// like "ai.chatt" -> "ai.chat"), then action-tail match (e.g. "send" -> *.send).
func Suggest(id string, limit int) []string {
	load()
	if limit <= 0 {
		limit = 3
	}
	needle := strings.ToLower(id)
	tail := needle
	if i := strings.LastIndex(needle, "."); i >= 0 {
		tail = needle[i+1:]
	}
	var subs, near, tails []string
	seen := map[string]struct{}{}
	add := func(dst *[]string, cid string) {
		if _, ok := seen[cid]; ok {
			return
		}
		seen[cid] = struct{}{}
		*dst = append(*dst, cid)
	}
	for _, cid := range CapabilityIDs() {
		lc := strings.ToLower(cid)
		switch {
		case needle != "" && strings.Contains(lc, needle):
			add(&subs, cid)
		case needle != "" && levenshtein(needle, lc) <= editThreshold(needle):
			add(&near, cid)
		}
		parts := strings.Split(lc, ".")
		if tail != "" && parts[len(parts)-1] == tail {
			add(&tails, cid)
		}
	}
	out := append(append(subs, near...), tails...)
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// editThreshold scales the allowed edit distance with the query length so short
// ids don't over-match (~25%, min 1, cap 3).
func editThreshold(s string) int {
	t := len(s) / 4
	if t < 1 {
		t = 1
	}
	if t > 3 {
		t = 3
	}
	return t
}

// levenshtein is a small edit-distance for the "did you mean" hint.
func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min3(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

func min3(a, b, c int) int {
	m := a
	if b < m {
		m = b
	}
	if c < m {
		m = c
	}
	return m
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

// schemaPresent reports whether a params RawMessage is a non-empty JSON object.
func schemaPresent(raw json.RawMessage) bool {
	t := strings.TrimSpace(string(raw))
	if t == "" || t == "{}" || t == "null" {
		return false
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		// Not an object (array/scalar) — treat any non-empty value as present.
		return true
	}
	return len(m) > 0
}

// membersOf returns capabilities whose module slug or namespace equals name.
func membersOf(name string) []Capability {
	var out []Capability
	for _, c := range manifest.Capabilities {
		if c.Module == name || c.Namespace == name {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func copyExamples(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func sortedUnique(in []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func keysSorted(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func keysSortedStr(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
