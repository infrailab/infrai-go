// Package infrai is the Go SDK for the Infrai unified online-infrastructure
// platform. It exposes 14 service modules (ai, email, sms, captcha, pdf,
// image, storage, billing, analytics, account, etc.)
// behind a single typed Client that talks to api.infrailab.com (or any
// compatible endpoint) over net/http.
//
// Quick start:
//
//	c := infrai.New(
//	    infrai.WithAPIKey("sk_live_..."),
//	    infrai.WithBaseURL("https://api.infrailab.com"),
//	)
//	res, err := c.AI().Chat(ctx, &ai.ChatRequest{Messages: "hi"})
//
// Streaming uses a channel: every chunk is delivered on `<-chan ai.Chunk`
// and the channel is closed when the upstream stream completes.
//
// Every API method takes a context.Context as its first argument.
package infrai

import (
	"net/http"
	"sync"
	"time"

	"github.com/infrailab/infrai-go/discovery"
	"github.com/infrailab/infrai-go/enums"
	infraerr "github.com/infrailab/infrai-go/errors"
	"github.com/infrailab/infrai-go/modules/account"
	"github.com/infrailab/infrai-go/modules/ai"
	"github.com/infrailab/infrai-go/modules/analytics"
	// auth / db / deploy modules archived 2026-05-24 (R9 — Phase 3 candidates).
	"github.com/infrailab/infrai-go/modules/captcha"
	"github.com/infrailab/infrai-go/modules/email"
	imagemod "github.com/infrailab/infrai-go/modules/image"
	"github.com/infrailab/infrai-go/modules/observability"
	"github.com/infrailab/infrai-go/modules/pdf"
	"github.com/infrailab/infrai-go/modules/publicurl"
	"github.com/infrailab/infrai-go/modules/realtime"
	"github.com/infrailab/infrai-go/modules/video"
	"github.com/infrailab/infrai-go/modules/scheduling"
	"github.com/infrailab/infrai-go/modules/sms"
	"github.com/infrailab/infrai-go/transport"
)

// Version is the published SDK version. Bump via release pipeline only.
const Version = "1.0.0"

// SDKAPIVersion is the wire-protocol version (Infrai_SDK_API.md).
const SDKAPIVersion = "5.3"

// CodegenHash is the SSOT-derived hash exposed for metadata.client_codegen_hash.
var CodegenHash = enums.CodegenHash

// Option configures the Client.
type Option func(*Client)

// WithAPIKey sets the bearer token used as Authorization: Bearer <key>.
func WithAPIKey(k string) Option { return func(c *Client) { c.apiKey = k } }

// WithBaseURL overrides the default https://api.infrailab.com endpoint.
func WithBaseURL(u string) Option { return func(c *Client) { c.baseURL = u } }

// WithHTTPClient injects a custom *http.Client (for proxies, mTLS, ...).
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.httpClient = h } }

// WithTimeout sets the default per-call timeout used when ctx has no deadline.
func WithTimeout(d time.Duration) Option { return func(c *Client) { c.timeout = d } }

// WithRetry overrides the retry policy (zero value = SSOT default).
func WithRetry(p transport.RetryPolicy) Option { return func(c *Client) { c.retry = p } }

// WithUserAgent overrides the default `infrai-go/<version>` UA string.
func WithUserAgent(ua string) Option { return func(c *Client) { c.userAgent = ua } }

// WithTransport injects a fully-custom transport.Doer (for mocks / replay).
func WithTransport(t transport.Doer) Option { return func(c *Client) { c.doer = t } }

// Client is the typed entry point of the SDK. It is safe for concurrent use
// by multiple goroutines.
type Client struct {
	apiKey     string
	baseURL    string
	timeout    time.Duration
	httpClient *http.Client
	retry      transport.RetryPolicy
	userAgent  string
	doer       transport.Doer

	once     sync.Once
	rt       *transport.Transport
	disc     *discovery.Discoverer
	mAi      *ai.Module
	mEmail   *email.Module
	mSched   *scheduling.Module
	mObs     *observability.Module
	mURL     *publicurl.Module
	mAcct    *account.Module
	mSMS     *sms.Module
	mCap     *captcha.Module
	mPDF     *pdf.Module
	mImg     *imagemod.Module
	mRT      *realtime.Module
	mVideo   *video.Module
	// mDeploy / mDB / mAuth archived 2026-05-24 (R9 — Phase 3 candidates).
	mAnalyt *analytics.Module
}

// New constructs a Client from the given options. APIKey is required for any
// remote call; without it the Client can still be used with WithTransport(mock).
func New(opts ...Option) *Client {
	c := &Client{
		baseURL:   "https://api.infrailab.com",
		timeout:   30 * time.Second,
		userAgent: "infrai-go/" + Version,
		retry:     transport.DefaultRetry(),
	}
	for _, o := range opts {
		o(c)
	}
	if c.httpClient == nil {
		c.httpClient = &http.Client{Timeout: c.timeout}
	}
	return c
}

func (c *Client) ensure() {
	c.once.Do(func() {
		c.rt = transport.New(transport.Config{
			BaseURL:    c.baseURL,
			APIKey:     c.apiKey,
			HTTPClient: c.httpClient,
			Timeout:    c.timeout,
			Retry:      c.retry,
			UserAgent:  c.userAgent,
			SDKVersion: Version,
			Doer:       c.doer,
		})
	})
}

// Transport returns the underlying transport (useful for advanced wiring).
func (c *Client) Transport() *transport.Transport { c.ensure(); return c.rt }

// Discover returns the LIVE-FIRST §13.5 self-discovery surface bound to this
// client's transport (its baseURL + *http.Client + optional bearer key). Its
// methods — Modules / Help / Params / Examples / Get — GET the edge's
// /v1/discovery meta-endpoints first (CURRENT availability + active vendor enum)
// and fall back to the embedded static manifest when the edge is unreachable,
// labelling every result with a Source ("live" / "static-fallback"). For the
// pure offline/shape path use the package-level discovery.* functions directly.
//
//	res, _ := client.Discover().Params(ctx, "ai.chat")
//	// res.Source == "live" → res.Schema has the CURRENT vendor enum
func (c *Client) Discover() *discovery.Discoverer {
	c.ensure()
	if c.disc == nil {
		c.disc = discovery.NewDiscoverer(c.httpClient, c.baseURL,
			discovery.WithDiscoveryAPIKey(c.apiKey),
			discovery.WithDiscoveryUserAgent(c.userAgent),
		)
	}
	return c.disc
}

// AI returns the ai.Module (chat / embed / image / tts / asr / vision).
func (c *Client) AI() *ai.Module {
	c.ensure()
	if c.mAi == nil {
		c.mAi = ai.New(c.rt)
	}
	return c.mAi
}

// Email returns the email module.
func (c *Client) Email() *email.Module {
	c.ensure()
	if c.mEmail == nil {
		c.mEmail = email.New(c.rt)
	}
	return c.mEmail
}

// Scheduling returns the cron / queue module.
func (c *Client) Scheduling() *scheduling.Module {
	c.ensure()
	if c.mSched == nil {
		c.mSched = scheduling.New(c.rt)
	}
	return c.mSched
}

// Observability returns the logs / metrics / errors module.
func (c *Client) Observability() *observability.Module {
	c.ensure()
	if c.mObs == nil {
		c.mObs = observability.New(c.rt)
	}
	return c.mObs
}

// PublicURL returns the public-url (tunnel / share) module.
func (c *Client) PublicURL() *publicurl.Module {
	c.ensure()
	if c.mURL == nil {
		c.mURL = publicurl.New(c.rt)
	}
	return c.mURL
}

// Account returns the account / topup / byok module.
func (c *Client) Account() *account.Module {
	c.ensure()
	if c.mAcct == nil {
		c.mAcct = account.New(c.rt)
	}
	return c.mAcct
}

// SMS returns the SMS module.
func (c *Client) SMS() *sms.Module {
	c.ensure()
	if c.mSMS == nil {
		c.mSMS = sms.New(c.rt)
	}
	return c.mSMS
}

// Captcha returns the captcha module.
func (c *Client) Captcha() *captcha.Module {
	c.ensure()
	if c.mCap == nil {
		c.mCap = captcha.New(c.rt)
	}
	return c.mCap
}

// PDF returns the PDF module.
func (c *Client) PDF() *pdf.Module {
	c.ensure()
	if c.mPDF == nil {
		c.mPDF = pdf.New(c.rt)
	}
	return c.mPDF
}

// Image returns the image-processing module.
func (c *Client) Image() *imagemod.Module {
	c.ensure()
	if c.mImg == nil {
		c.mImg = imagemod.New(c.rt)
	}
	return c.mImg
}

// Realtime returns the realtime (websocket / channels) module.
func (c *Client) Realtime() *realtime.Module {
	c.ensure()
	if c.mRT == nil {
		c.mRT = realtime.New(c.rt)
	}
	return c.mRT
}

// Video returns the ai-video module (generate / status / cancel).
func (c *Client) Video() *video.Module {
	c.ensure()
	if c.mVideo == nil {
		c.mVideo = video.New(c.rt)
	}
	return c.mVideo
}

// Deploy / DB / Auth accessors archived 2026-05-24 (R9 — Phase 3 candidates).
// Module sources preserved under archive/phase3-candidates/sdk/go/modules/.

// Analytics returns the analytics module.
func (c *Client) Analytics() *analytics.Module {
	c.ensure()
	if c.mAnalyt == nil {
		c.mAnalyt = analytics.New(c.rt)
	}
	return c.mAnalyt
}

// IsRetryable reports whether the given error wraps a retryable infrai error.
func IsRetryable(err error) bool { return infraerr.IsRetryable(err) }

// AsInfraiError extracts the underlying *errors.InfraiError if present.
func AsInfraiError(err error) (*infraerr.InfraiError, bool) { return infraerr.As(err) }
