// live.go — the LIVE-FIRST §13.5 discovery layer for the Go SDK.
//
// Two layers, mirroring the edge (infrai_edge/routes/discovery.py) and the
// Python (infrai.discover) + the §13.5 protocol:
//
//   - LIVE, dynamic (DEFAULT) — the edge's `GET /v1/discovery` /
//     `GET /v1/discovery/{cap}` meta-endpoints serve the CURRENT availability,
//     the CURRENT active vendor list per capability (overlaid onto the `vendor`
//     enum in the params schema), and the regions those vendors cover. A vendor
//     going down / coming back is reflected immediately. This is what makes
//     DiscoverParams("ai.chat") show the *current* vendor enum.
//   - STATIC shape (FALLBACK) — the embedded SSOT manifest (embed.go). It is the
//     STABLE shape (capability ids, method/path, param FIELD STRUCTURE,
//     examples, errors) but HARDCODES availability/regions and carries NO
//     current vendor info. Used ONLY when the edge is unreachable (no network /
//     connection refused / timeout / non-2xx / non-JSON). It is ALWAYS labelled
//     Source == SourceStaticFallback so stale vendor/availability is never
//     presented as current.
//
// The package-level sync funcs (Modules/Help/Params/Examples/...) remain the
// pure OFFLINE/shape path. The Discoverer methods here add the live-first path:
// they GET the edge first and fall back to the embedded static manifest on any
// transport error / non-2xx / non-JSON, returning a Source marker. A live 404
// is an honest "unknown capability" — it returns an *UnknownCapabilityError,
// NOT a static fallback (so a typo is never silently masked by stale data).
//
// Transport reuse: a Discoverer is built from the SDK Client's own *http.Client,
// baseURL and (optional) bearer key — no new dependency, no second HTTP client.
// Tests drive it with httptest.Server; no real edge is required.
//
//	d := client.Discover()                 // bound to the client's transport
//	res, _ := d.Params(ctx, "ai.chat")     // res.Source == "live" | "static-fallback"
//	res.Schema                              // params JSON Schema (live vendor enum)
package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Source labels which layer answered a live-first projection.
const (
	SourceLive           = "live"            // the edge answered
	SourceStaticFallback = "static-fallback" // the embedded manifest answered (edge unreachable / forced offline)
)

// fallbackNote is attached to any static-fallback projection so a caller (or a
// CLI) can explain the offline posture to a human.
const fallbackNote = "offline — showing the stable shape from the embedded manifest; " +
	"connect to the edge for current vendors / availability"

// DefaultLiveTimeout is the per-call context timeout used by a Discoverer when
// the caller's context carries no earlier deadline. Short so an unreachable edge
// falls back fast.
const DefaultLiveTimeout = 2500 * time.Millisecond

// httpDoer is the minimal HTTP interface a Discoverer needs (satisfied by
// *http.Client). It lets tests inject a mock without a server when desired,
// though the shipped tests use httptest.Server.
type httpDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// Discoverer is the LIVE-FIRST §13.5 surface bound to an SDK transport. It is
// constructed from the Client's own baseURL + *http.Client (+ optional bearer
// key) via NewDiscoverer / Client.Discover(). Safe for concurrent use.
type Discoverer struct {
	baseURL   string
	apiKey    string // optional; discovery is PUBLIC, the key is sent only if set
	http      httpDoer
	userAgent string
	timeout   time.Duration
}

// DiscovererOption customises a Discoverer.
type DiscovererOption func(*Discoverer)

// WithDiscoveryAPIKey sets the bearer token sent on discovery GETs. Discovery is
// PUBLIC; the key is sent only when present (it never forces one).
func WithDiscoveryAPIKey(k string) DiscovererOption { return func(d *Discoverer) { d.apiKey = k } }

// WithDiscoveryUserAgent overrides the User-Agent sent on discovery GETs.
func WithDiscoveryUserAgent(ua string) DiscovererOption {
	return func(d *Discoverer) { d.userAgent = ua }
}

// WithDiscoveryTimeout overrides the per-call live timeout (default
// DefaultLiveTimeout). Use 0 to keep the default.
func WithDiscoveryTimeout(t time.Duration) DiscovererOption {
	return func(d *Discoverer) {
		if t > 0 {
			d.timeout = t
		}
	}
}

// NewDiscoverer builds a live-first Discoverer from an HTTP client + base URL.
// Pass the SDK Client's own *http.Client and configured baseURL so the live
// path reuses the same transport (proxy / mTLS / replay) — no new dependency.
// A nil httpClient falls back to a fresh *http.Client. baseURL "" defaults to
// https://api.infrailab.com (the SDK default).
func NewDiscoverer(httpClient *http.Client, baseURL string, opts ...DiscovererOption) *Discoverer {
	if baseURL == "" {
		baseURL = "https://api.infrailab.com"
	}
	var doer httpDoer
	if httpClient != nil {
		doer = httpClient
	} else {
		doer = &http.Client{}
	}
	d := &Discoverer{
		baseURL:   strings.TrimRight(baseURL, "/"),
		http:      doer,
		userAgent: "infrai-go-discovery",
		timeout:   DefaultLiveTimeout,
	}
	for _, o := range opts {
		o(d)
	}
	return d
}

// ---------------------------------------------------------------------------
// live-first result types — each carries the Source marker
// ---------------------------------------------------------------------------

// LiveCapability is one row of the live `GET /v1/discovery` index. The live
// index omits the stable fields (availability/action/summary/idempotent), so
// when merged for Modules() they are backfilled from the embedded manifest.
type LiveCapability struct {
	ID        string   `json:"id"`
	Module    string   `json:"module"`
	Namespace string   `json:"namespace"`
	Method    string   `json:"method"`
	Path      string   `json:"path"`
	Available bool     `json:"available"`
	Regions   []string `json:"regions"`
	Vendors   []string `json:"vendors"`
}

// liveIndex is the bare `GET /v1/discovery` payload shape.
type liveIndex struct {
	Version      string           `json:"version"`
	GeneratedAt  string           `json:"generated_at"`
	Capabilities []LiveCapability `json:"capabilities"`
}

// liveDetail is the bare `GET /v1/discovery/{cap}` payload shape.
type liveDetail struct {
	ID            string            `json:"id"`
	Module        string            `json:"module"`
	Namespace     string            `json:"namespace"`
	Action        string            `json:"action"`
	Method        string            `json:"method"`
	Path          string            `json:"path"`
	Idempotent    bool              `json:"idempotent"`
	Available     bool              `json:"available"`
	Vendors       []string          `json:"vendors"`
	Regions       []string          `json:"regions"`
	Params        json.RawMessage   `json:"params"`
	Errors        []string          `json:"errors"`
	Examples      map[string]string `json:"examples"`
	ModelsTracked any               `json:"models_tracked"`
	ParamsNote    string            `json:"params_note"`
}

// CapabilityInfo is the merged live+static view of one capability (the data
// behind Help / Get). On the live path the dynamic facts (Available / Vendors /
// Regions / Params with the vendor enum overlaid) come from the edge and the
// stable facts (Availability / Summary / Examples / Errors when the live payload
// omits them) are backfilled from the embedded manifest. On the fallback path
// every field comes from the embedded manifest (Available defaults true, Vendors
// empty — honestly unknown offline).
type CapabilityInfo struct {
	Source string `json:"source"` // "live" | "static-fallback"
	Note   string `json:"note,omitempty"`

	ID           string            `json:"id"`
	Module       string            `json:"module"`
	Namespace    string            `json:"namespace"`
	Action       string            `json:"action"`
	Method       string            `json:"method"`
	Path         string            `json:"path"`
	Idempotent   bool              `json:"idempotent"`
	Availability string            `json:"availability"`
	Available    bool              `json:"available"` // live availability (true on fallback — unknown)
	Vendors      []string          `json:"vendors"`   // current active vendors (empty on fallback)
	Regions      []string          `json:"regions"`
	Summary      string            `json:"summary,omitempty"`
	Params       json.RawMessage   `json:"params"`
	Errors       []string          `json:"errors"`
	Examples     map[string]string `json:"examples"`
	ParamsNote   string            `json:"params_note,omitempty"`
}

// ParamsLiveResult is the live-first params projection: the JSON Schema (with the
// current vendor enum overlaid on the live path) plus the Source marker and a
// Present flag (false when no request schema is published — honest, NOT
// fabricated).
type ParamsLiveResult struct {
	ID      string          `json:"id"`
	Source  string          `json:"source"`
	Note    string          `json:"note,omitempty"`
	Present bool            `json:"present"`
	Schema  json.RawMessage `json:"schema"`
}

// ModulesLiveResult is the live-first modules projection: the grouped modules
// plus the Source marker. On the live path each row carries Available + the
// current Vendors; Availability is backfilled from the embedded manifest.
type ModulesLiveResult struct {
	Source  string              `json:"source"`
	Note    string              `json:"note,omitempty"`
	Modules []LiveModuleSummary `json:"modules"`
}

// LiveModuleSummary is a module group for the live-first Modules() result. It
// extends the static ModuleSummary with the live per-capability rows.
type LiveModuleSummary struct {
	Module       string         `json:"module"`
	Availability []string       `json:"availability"`
	Regions      []string       `json:"regions"`
	Capabilities []ModuleCapRow `json:"capabilities"`
}

// ModuleCapRow is one capability row inside a LiveModuleSummary.
type ModuleCapRow struct {
	ID           string   `json:"id"`
	Namespace    string   `json:"namespace"`
	Action       string   `json:"action"`
	Method       string   `json:"method"`
	Path         string   `json:"path"`
	Idempotent   bool     `json:"idempotent"`
	Availability string   `json:"availability"`
	Regions      []string `json:"regions"`
	Summary      string   `json:"summary,omitempty"`
	Available    *bool    `json:"available,omitempty"` // live-only (nil on static fallback)
	Vendors      []string `json:"vendors,omitempty"`   // live-only
}

// ---------------------------------------------------------------------------
// live transport — public GET against the edge, reusing the client's *http.Client
// ---------------------------------------------------------------------------

// errLiveUnreachable is the internal sentinel meaning "could not reach a usable
// live answer" (transport error / non-2xx other than 404 / non-JSON). It
// triggers the static fallback. It is never returned to callers.
type errLiveUnreachable struct{ reason string }

func (e *errLiveUnreachable) Error() string { return "discovery: live edge unreachable: " + e.reason }

// liveGet issues a public GET against {baseURL}{path}, decoding the BARE payload
// (or the inner data of an {ok,data} envelope) into out. It returns:
//   - nil on a 2xx with a JSON body (out populated),
//   - (sentinel) errLiveUnreachable on any transport error / 5xx / other 4xx /
//     non-JSON body → caller falls back to static,
//   - http.StatusNotFound as a status int (not an error) so the caller can map a
//     404 to UnknownCapability (an honest live "unknown", NOT a fallback).
func (d *Discoverer) liveGet(ctx context.Context, path string, out any) (status int, err error) {
	// Bound the live attempt so an unreachable edge falls back fast. Honour an
	// earlier caller deadline if it is sooner.
	cctx := ctx
	if d.timeout > 0 {
		var cancel context.CancelFunc
		cctx, cancel = context.WithTimeout(ctx, d.timeout)
		defer cancel()
	}
	req, rerr := http.NewRequestWithContext(cctx, http.MethodGet, d.baseURL+path, nil)
	if rerr != nil {
		return 0, &errLiveUnreachable{reason: rerr.Error()}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", d.userAgent)
	// PUBLIC endpoint: send the bearer only if the client has a key.
	if d.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+d.apiKey)
	}

	resp, derr := d.http.Do(req)
	if derr != nil {
		return 0, &errLiveUnreachable{reason: derr.Error()}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	// A 404 from the detail endpoint is a definitive "unknown capability" from
	// the LIVE surface — surface the status so the caller raises UnknownCapability
	// rather than masking the typo with stale static data.
	if resp.StatusCode == http.StatusNotFound {
		return http.StatusNotFound, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, &errLiveUnreachable{reason: fmt.Sprintf("edge HTTP %d", resp.StatusCode)}
	}

	payload, perr := unwrapEnvelope(body)
	if perr != nil {
		return resp.StatusCode, &errLiveUnreachable{reason: perr.Error()}
	}
	if err := json.Unmarshal(payload, out); err != nil {
		return resp.StatusCode, &errLiveUnreachable{reason: "non-JSON discovery response: " + err.Error()}
	}
	return resp.StatusCode, nil
}

// unwrapEnvelope returns the inner `data` of a success envelope ({ok,data,...})
// or the body unchanged when it is the bare discovery doc. A non-object body or
// parse failure surfaces an error so the caller treats it as unreachable.
func unwrapEnvelope(body []byte) (json.RawMessage, error) {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return nil, fmt.Errorf("empty discovery response")
	}
	var env struct {
		OK   *bool           `json:"ok"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		// Not even a JSON object — let the caller's typed Unmarshal report it.
		return json.RawMessage(body), nil
	}
	if env.OK != nil && len(env.Data) > 0 {
		return env.Data, nil
	}
	return json.RawMessage(body), nil
}

// ---------------------------------------------------------------------------
// live-first projections
// ---------------------------------------------------------------------------

// Params returns the request params JSON Schema for id — LIVE-FIRST. On the live
// path the returned schema's `vendor` enum reflects the CURRENT active vendors
// (overlaid by the edge). On a live 404 it returns an *UnknownCapabilityError.
// On any transport error / non-2xx / non-JSON it falls back to the embedded
// static schema, with Source == SourceStaticFallback + a note. Present is false
// when no request schema is published (honest empty, never fabricated).
func (d *Discoverer) Params(ctx context.Context, id string) (ParamsLiveResult, error) {
	detail, source, err := d.resolve(ctx, id)
	if err != nil {
		return ParamsLiveResult{}, err
	}
	schema := detail.Params
	if len(schema) == 0 {
		schema = json.RawMessage("{}")
	}
	res := ParamsLiveResult{
		ID:      id,
		Source:  source,
		Present: schemaPresent(schema),
		Schema:  schema,
	}
	if source == SourceStaticFallback {
		res.Note = fallbackNote
	}
	return res, nil
}

// Help returns the merged capability info for id — LIVE-FIRST. On the live path
// it carries the current Available/Vendors/Regions and the params schema with
// the live vendor enum; stable fields are backfilled from the embedded manifest.
// On a live 404 it returns an *UnknownCapabilityError; otherwise it falls back
// to the embedded static entry (Source == SourceStaticFallback + note).
func (d *Discoverer) Help(ctx context.Context, id string) (CapabilityInfo, error) {
	return d.resolveInfo(ctx, id)
}

// Get is an alias of Help — the full merged capability entry, LIVE-FIRST.
func (d *Discoverer) Get(ctx context.Context, id string) (CapabilityInfo, error) {
	return d.resolveInfo(ctx, id)
}

// Examples returns the example map for a capability id — LIVE-FIRST. Examples
// content is the same stable shape across both layers; the Source marker tells
// which surface answered. A live 404 returns an *UnknownCapabilityError.
func (d *Discoverer) Examples(ctx context.Context, id string) (map[string]string, string, error) {
	info, err := d.resolveInfo(ctx, id)
	if err != nil {
		return nil, "", err
	}
	return info.Examples, info.Source, nil
}

// Modules returns the live-first grouped-by-module view. On the live path each
// capability row carries Available + the current Vendors (Availability backfilled
// from the embedded manifest); on fallback every field comes from the embedded
// manifest and Available/Vendors are omitted (honestly unknown offline).
func (d *Discoverer) Modules(ctx context.Context) (ModulesLiveResult, error) {
	var idx liveIndex
	status, err := d.liveGet(ctx, "/v1/discovery", &idx)
	if err != nil || status == http.StatusNotFound || len(idx.Capabilities) == 0 {
		// Unreachable / empty / (the index has no 404 semantics) → static fallback.
		return ModulesLiveResult{
			Source:  SourceStaticFallback,
			Note:    fallbackNote,
			Modules: staticModuleSummaries(),
		}, nil
	}
	return ModulesLiveResult{
		Source:  SourceLive,
		Modules: mergeLiveModules(idx.Capabilities),
	}, nil
}

// ---------------------------------------------------------------------------
// resolution — live-first single-capability merge
// ---------------------------------------------------------------------------

// resolve fetches the live detail (or falls back to static) and returns a
// liveDetail-shaped struct plus the Source. It returns an *UnknownCapabilityError
// on a live 404, or on an unknown id when the edge is unreachable.
func (d *Discoverer) resolve(ctx context.Context, id string) (liveDetail, string, error) {
	var lv liveDetail
	status, err := d.liveGet(ctx, "/v1/discovery/"+id, &lv)
	if status == http.StatusNotFound {
		// LIVE surface definitively reported the capability unknown.
		return liveDetail{}, "", &UnknownCapabilityError{ID: id, Suggestions: Suggest(id, 3)}
	}
	if err == nil && lv.ID != "" {
		return mergeStaticIntoLive(lv), SourceLive, nil
	}
	// Unreachable / non-JSON / empty body → static fallback.
	c, gerr := Get(id) // *UnknownCapabilityError when truly unknown offline too
	if gerr != nil {
		return liveDetail{}, "", gerr
	}
	return staticToLive(c), SourceStaticFallback, nil
}

// resolveInfo wraps resolve into the public CapabilityInfo (Source/Note set).
func (d *Discoverer) resolveInfo(ctx context.Context, id string) (CapabilityInfo, error) {
	lv, source, err := d.resolve(ctx, id)
	if err != nil {
		return CapabilityInfo{}, err
	}
	params := lv.Params
	if len(params) == 0 {
		params = json.RawMessage("{}")
	}
	info := CapabilityInfo{
		Source:     source,
		ID:         lv.ID,
		Module:     lv.Module,
		Namespace:  lv.Namespace,
		Action:     lv.Action,
		Method:     lv.Method,
		Path:       lv.Path,
		Idempotent: lv.Idempotent,
		Available:  lv.Available,
		Vendors:    lv.Vendors,
		Regions:    lv.Regions,
		Params:     params,
		Errors:     lv.Errors,
		Examples:   lv.Examples,
		ParamsNote: lv.ParamsNote,
	}
	// Availability is a stable field the live detail never returns; backfill it.
	if c, gerr := Get(id); gerr == nil {
		info.Availability = c.Availability
		info.Summary = c.Summary
		if info.Namespace == "" {
			info.Namespace = c.Namespace
		}
		if info.Action == "" {
			info.Action = c.Action
		}
		if info.Module == "" {
			info.Module = c.Module
		}
	}
	if info.Availability == "" {
		info.Availability = "ga"
	}
	if source == SourceStaticFallback {
		info.Note = fallbackNote
	}
	return info, nil
}

// ---------------------------------------------------------------------------
// merge helpers — overlay live vendors / backfill stable shape from the manifest
// ---------------------------------------------------------------------------

// mergeStaticIntoLive backfills the stable fields the live detail omits
// (examples / errors / params) from the embedded manifest, leaving the dynamic
// live facts (available / vendors / regions / params-with-vendor-enum) intact.
func mergeStaticIntoLive(lv liveDetail) liveDetail {
	c, err := Get(lv.ID)
	if err != nil {
		return lv
	}
	if lv.Namespace == "" {
		lv.Namespace = c.Namespace
	}
	if lv.Action == "" {
		lv.Action = c.Action
	}
	if lv.Module == "" {
		lv.Module = c.Module
	}
	if lv.Method == "" {
		lv.Method = c.Method
	}
	if lv.Path == "" {
		lv.Path = c.Path
	}
	// params: prefer the live (vendor-enum-overlaid) schema; backfill from static
	// only when the live payload omitted it entirely.
	if len(lv.Params) == 0 || strings.TrimSpace(string(lv.Params)) == "{}" {
		if len(c.Params) > 0 {
			lv.Params = c.Params
		}
	}
	if len(lv.Examples) == 0 {
		lv.Examples = c.Examples
	}
	if len(lv.Errors) == 0 {
		lv.Errors = c.Errors
	}
	if len(lv.Regions) == 0 {
		lv.Regions = c.Regions
	}
	return lv
}

// staticToLive projects an embedded static Capability into the liveDetail shape
// for the fallback path. Available defaults true (unknown offline — not asserted
// as down); Vendors stays empty (no current vendor info offline).
func staticToLive(c Capability) liveDetail {
	return liveDetail{
		ID:         c.ID,
		Module:     c.Module,
		Namespace:  c.Namespace,
		Action:     c.Action,
		Method:     c.Method,
		Path:       c.Path,
		Idempotent: c.Idempotent,
		Available:  true,
		Vendors:    nil,
		Regions:    append([]string(nil), c.Regions...),
		Params:     c.Params,
		Errors:     append([]string(nil), c.Errors...),
		Examples:   copyExamples(c.Examples),
	}
}

// staticModuleSummaries builds the fallback ModulesLiveResult rows from the
// embedded manifest (reusing the static Modules() roll-up). Available/Vendors are
// left nil — honestly unknown offline.
func staticModuleSummaries() []LiveModuleSummary {
	mods := Modules()
	byID := map[string]Capability{}
	for _, c := range Capabilities() {
		byID[c.ID] = c
	}
	out := make([]LiveModuleSummary, 0, len(mods))
	for _, m := range mods {
		rows := make([]ModuleCapRow, 0, len(m.Capabilities))
		for _, id := range m.Capabilities {
			c := byID[id]
			rows = append(rows, ModuleCapRow{
				ID:           c.ID,
				Namespace:    c.Namespace,
				Action:       c.Action,
				Method:       c.Method,
				Path:         c.Path,
				Idempotent:   c.Idempotent,
				Availability: availOrGA(c.Availability),
				Regions:      append([]string(nil), c.Regions...),
				Summary:      c.Summary,
			})
		}
		out = append(out, LiveModuleSummary{
			Module:       m.Module,
			Availability: m.Availability,
			Regions:      m.Regions,
			Capabilities: rows,
		})
	}
	return out
}

// mergeLiveModules groups the live index rows by module, backfilling the stable
// availability/action/summary fields the live index omits from the embedded
// manifest, and rolling up the region + availability union per module.
func mergeLiveModules(caps []LiveCapability) []LiveModuleSummary {
	byID := map[string]Capability{}
	for _, c := range Capabilities() {
		byID[c.ID] = c
	}
	type acc struct {
		rows  []ModuleCapRow
		avail map[string]struct{}
		regs  map[string]struct{}
	}
	grouped := map[string]*acc{}
	for _, lc := range caps {
		mod := lc.Module
		if mod == "" {
			mod = "(unknown)"
		}
		s := byID[lc.ID]
		g := grouped[mod]
		if g == nil {
			g = &acc{avail: map[string]struct{}{}, regs: map[string]struct{}{}}
			grouped[mod] = g
		}
		av := availOrGA(s.Availability)
		g.avail[av] = struct{}{}
		regs := lc.Regions
		if len(regs) == 0 {
			regs = s.Regions
		}
		for _, r := range regs {
			g.regs[r] = struct{}{}
		}
		available := lc.Available
		ns := lc.Namespace
		if ns == "" {
			ns = s.Namespace
		}
		method := lc.Method
		if method == "" {
			method = s.Method
		}
		path := lc.Path
		if path == "" {
			path = s.Path
		}
		g.rows = append(g.rows, ModuleCapRow{
			ID:           lc.ID,
			Namespace:    ns,
			Action:       s.Action,
			Method:       method,
			Path:         path,
			Idempotent:   s.Idempotent,
			Availability: av,
			Regions:      append([]string(nil), regs...),
			Summary:      s.Summary,
			Available:    &available,
			Vendors:      append([]string(nil), lc.Vendors...),
		})
	}
	out := make([]LiveModuleSummary, 0, len(grouped))
	for mod, g := range grouped {
		sort.Slice(g.rows, func(i, j int) bool { return g.rows[i].ID < g.rows[j].ID })
		out = append(out, LiveModuleSummary{
			Module:       mod,
			Availability: keysSorted(g.avail),
			Regions:      keysSorted(g.regs),
			Capabilities: g.rows,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Module < out[j].Module })
	return out
}

func availOrGA(s string) string {
	if s == "" {
		return "ga"
	}
	return s
}
