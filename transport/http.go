// Package transport is the HTTP wire layer of the SDK. It owns request
// construction (auth header, idempotency key, retries, rate-limit handling)
// and is the single point of contact between every module package and the
// outside world.
package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/infrailab/infrai-go/canonical"
	infraerr "github.com/infrailab/infrai-go/errors"
	"github.com/infrailab/infrai-go/internal/idempotency"
	"github.com/infrailab/infrai-go/routes"
)

// Doer is the minimal HTTP interface satisfied by *http.Client. Inject one
// via WithTransport to mock or replay calls.
type Doer interface {
	Do(req *http.Request) (*http.Response, error)
}

// Config configures a Transport.
type Config struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
	Timeout    time.Duration
	Retry      RetryPolicy
	UserAgent  string
	SDKVersion string
	Doer       Doer
	RateLimit  *RateLimiter
}

// Transport is the request engine. Safe for concurrent use.
type Transport struct {
	cfg Config
	cli Doer
	rl  *RateLimiter
}

// New builds a Transport from cfg. If cfg.Doer is nil, cfg.HTTPClient is
// used (or a fresh http.Client if both are nil).
func New(cfg Config) *Transport {
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: cfg.Timeout}
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = "infrai-go/" + cfg.SDKVersion
	}
	if cfg.Retry.MaxAttempts == 0 {
		cfg.Retry = DefaultRetry()
	}
	t := &Transport{cfg: cfg}
	if cfg.Doer != nil {
		t.cli = cfg.Doer
	} else {
		t.cli = cfg.HTTPClient
	}
	t.rl = cfg.RateLimit
	return t
}

// Request describes an outgoing call.
type Request struct {
	Method     string
	Path       string         // e.g. "/v1/ai/chat"
	Query      url.Values     // optional
	Body       any            // marshalled with encoding/json
	Headers    http.Header    // extra headers
	Capability string         // e.g. "ai.chat" — resolves the canonical path + idem key
	PathParams map[string]string // {id}-style canonical path params (optional)
	AccountID  string         // if known (else "")
	NoRetry    bool           // skip retry loop (streaming)
	NoIdemKey  bool           // for GETs
	Stream     bool           // expect text/event-stream
	OnResponse func(r *http.Response) error // when Stream=true, caller drains body
}

// Response is the parsed result of a non-streaming call.
type Response struct {
	Status    int
	Body      []byte
	Header    http.Header
	RequestID string
}

// Do executes req with retries and decodes the JSON body into out (if non-nil).
func (t *Transport) Do(ctx context.Context, req *Request, out any) (*Response, error) {
	resp, err := t.doWithRetry(ctx, req)
	if err != nil {
		return nil, err
	}
	if out != nil && len(resp.Body) > 0 {
		if err := json.Unmarshal(resp.Body, out); err != nil {
			return resp, fmt.Errorf("infrai: decode response: %w", err)
		}
	}
	return resp, nil
}

func (t *Transport) doWithRetry(ctx context.Context, req *Request) (*Response, error) {
	policy := t.cfg.Retry
	if req.NoRetry {
		policy.MaxAttempts = 1
	}
	var lastErr error
	for attempt := 1; attempt <= policy.MaxAttempts; attempt++ {
		if t.rl != nil {
			if err := t.rl.Wait(ctx); err != nil {
				return nil, err
			}
		}
		resp, err := t.doOnce(ctx, req)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if !shouldRetry(err, policy) || attempt == policy.MaxAttempts {
			return nil, err
		}
		delay := policy.delay(attempt)
		// Server-directed pacing wins (contract.yaml §5): if the error carries a
		// Retry-After-derived window, honour it instead of pure exponential backoff.
		if ie, ok := infraerr.As(err); ok && ie.RetryAfterMs > 0 {
			delay = time.Duration(ie.RetryAfterMs) * time.Millisecond
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
	}
	return nil, lastErr
}

func (t *Transport) doOnce(ctx context.Context, req *Request) (*Response, error) {
	u := strings.TrimRight(t.cfg.BaseURL, "/") + canonicalPath(req)
	if len(req.Query) > 0 {
		u += "?" + req.Query.Encode()
	}
	var body io.Reader
	if req.Body != nil {
		// Wire body is CANONICAL JSON (contract.yaml §2): sorted keys, compact,
		// trailing \n — so the wire bytes == the content_hash input, byte-identical
		// across all SDKs. (Was encoding/json default order — SDK_E2E_GO Finding A.)
		b, err := canonical.Marshal(req.Body)
		if err != nil {
			return nil, fmt.Errorf("infrai: marshal request body: %w", err)
		}
		body = bytes.NewReader(b)
	}
	hreq, err := http.NewRequestWithContext(ctx, req.Method, u, body)
	if err != nil {
		return nil, err
	}
	hreq.Header.Set("User-Agent", t.cfg.UserAgent)
	hreq.Header.Set("Accept", "application/json")
	if req.Stream {
		hreq.Header.Set("Accept", "text/event-stream")
	}
	if t.cfg.APIKey != "" {
		hreq.Header.Set("Authorization", "Bearer "+t.cfg.APIKey)
	}
	if req.Body != nil {
		hreq.Header.Set("Content-Type", "application/json")
	}
	if !req.NoIdemKey && (req.Method == "POST" || req.Method == "PUT" || req.Method == "PATCH") {
		rid := idempotency.NewRequestID()
		hreq.Header.Set("X-Request-Id", rid)
		key, _ := idempotency.Key(req.AccountID, rid, req.Capability, req.Body)
		hreq.Header.Set("Idempotency-Key", key)
	}
	hreq.Header.Set("X-Infrai-SDK", "go/"+t.cfg.SDKVersion)
	for k, vs := range req.Headers {
		for _, v := range vs {
			hreq.Header.Add(k, v)
		}
	}

	hresp, err := t.cli.Do(hreq)
	if err != nil {
		return nil, fmt.Errorf("infrai: %w", err)
	}
	defer hresp.Body.Close()

	if req.Stream && req.OnResponse != nil && hresp.StatusCode < 400 {
		if err := req.OnResponse(hresp); err != nil {
			return nil, err
		}
		return &Response{Status: hresp.StatusCode, Header: hresp.Header}, nil
	}

	buf, _ := io.ReadAll(hresp.Body)
	// request_id is authoritative in metadata.request_id / error.request_id
	// (contract.yaml §6); the X-Request-Id header is a fallback only.
	requestID := requestIDFromEnvelope(buf)
	if requestID == "" {
		requestID = hresp.Header.Get("X-Request-Id")
	}
	resp := &Response{
		Status:    hresp.StatusCode,
		Body:      buf,
		Header:    hresp.Header,
		RequestID: requestID,
	}
	if hresp.StatusCode >= 400 {
		if ie := infraerr.FromJSON(buf, hresp.StatusCode); ie != nil {
			if ie.RequestID == "" {
				ie.RequestID = resp.RequestID
			}
			// Retry-After: header wins over the body field (contract.yaml §5).
			if ms, ok := parseRetryAfter(hresp.Header.Get("Retry-After")); ok {
				ie.RetryAfterMs = ms
			}
			return resp, ie
		}
		return resp, infraerr.NewModule("transport", infraerr.CodeInternalError,
			fmt.Sprintf("HTTP %d: %s", hresp.StatusCode, truncate(buf, 200)))
	}
	return resp, nil
}

// requestIDFromEnvelope extracts request_id from a parsed Result/Error envelope
// per contract.yaml §6: metadata.request_id (success) or error.request_id
// (error). Returns "" so the caller falls back to the X-Request-Id header.
func requestIDFromEnvelope(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	var env struct {
		Metadata struct {
			RequestID string `json:"request_id"`
		} `json:"metadata"`
		Error struct {
			RequestID string `json:"request_id"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return ""
	}
	if env.Metadata.RequestID != "" {
		return env.Metadata.RequestID
	}
	return env.Error.RequestID
}

// parseRetryAfter parses an HTTP Retry-After header into milliseconds. Supports
// both RFC 7231 forms: delta-seconds ("120") and an HTTP-date. Returns ok=false
// for missing / unparseable values so the caller falls back to backoff.
func parseRetryAfter(v string) (int64, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	if secs, err := strconv.ParseInt(v, 10, 64); err == nil {
		return secs * 1000, true
	}
	if when, err := http.ParseTime(v); err == nil {
		ms := time.Until(when).Milliseconds()
		if ms < 0 {
			ms = 0
		}
		return ms, true
	}
	return 0, false
}

// canonicalPath resolves the on-wire path from the SSOT route table
// (infrai-spec/gateway/routes.json) by capability — so the Go SDK's paths are
// byte-identical to the other clients (SDK_E2E_GO path drifts, e.g.
// /v1/account/me vs canonical /v1/account). For routes that carry {id}-style
// path params, the module already builds the path with the ID inline, so we
// keep req.Path; only fixed canonical paths are overridden here.
func canonicalPath(req *Request) string {
	if req.Capability == "" {
		return req.Path
	}
	r, ok := routes.Get(req.Capability)
	if !ok {
		return req.Path // capability not in the GA route table (module-specific surface)
	}
	if len(r.PathParams) > 0 {
		// Build the canonical path only when the module supplied the params;
		// otherwise keep the module-built path (ID already inline).
		if req.PathParams != nil {
			_, p := routes.Resolve(req.Capability, req.PathParams)
			return p
		}
		return req.Path
	}
	return r.Path
}

func shouldRetry(err error, p RetryPolicy) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if ie, ok := infraerr.As(err); ok {
		return ie.Retryable() || ie.HTTPStatus >= 500 || ie.HTTPStatus == 429
	}
	// network error — retry once per policy
	return true
}

func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n]) + "..."
}
