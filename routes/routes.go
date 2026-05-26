// Package routes is the canonical capability -> {method, path} table.
//
// GENERATED from infrai-spec/gateway/routes.json (the cross-language SSOT
// every Infrai client imports). DO NOT hand-edit paths in module files;
// resolve them via Resolve(). The guard test routes_test.go asserts this
// table stays aligned with infrai-spec/gateway/routes.json.
package routes

import (
	"fmt"
	"net/url"
	"strings"
)

// Route is one canonical capability binding.
type Route struct {
	Method     string
	Path       string
	Idempotent bool
	Module     string
	PathParams []string
}

// Table maps a capability key (e.g. "ai.chat") to its canonical Route.
var Table = map[string]Route{
	"account.activate": {Method: "POST", Path: "/v1/activate", Idempotent: true, Module: "account-billing"},
	"account.whoami": {Method: "GET", Path: "/v1/account", Idempotent: false, Module: "account-billing"},
	"account.balance": {Method: "GET", Path: "/v1/account/balance", Idempotent: false, Module: "account-billing"},
	"account.topup": {Method: "POST", Path: "/v1/account/topup", Idempotent: true, Module: "account-billing"},
	"account.keys.list": {Method: "GET", Path: "/v1/account/keys", Idempotent: false, Module: "account-billing"},
	"account.keys.create": {Method: "POST", Path: "/v1/account/keys", Idempotent: true, Module: "account-billing"},
	"account.keys.revoke": {Method: "DELETE", Path: "/v1/account/keys/{id}", Idempotent: true, Module: "account-billing", PathParams: []string{"id"}},
	"account.tier": {Method: "GET", Path: "/v1/account/tier", Idempotent: false, Module: "account-billing"},
	"account.tier.upgrade": {Method: "POST", Path: "/v1/account/tier/upgrade", Idempotent: true, Module: "account-billing"},
	"account.usage": {Method: "GET", Path: "/v1/account/usage", Idempotent: false, Module: "account-billing"},
	"ai.chat": {Method: "POST", Path: "/v1/ai/chat", Idempotent: true, Module: "ai-runtime"},
	"ai.embed": {Method: "POST", Path: "/v1/ai/embed", Idempotent: true, Module: "ai-runtime"},
	"ai.image": {Method: "POST", Path: "/v1/ai/image", Idempotent: true, Module: "ai-runtime"},
	"ai.vision": {Method: "POST", Path: "/v1/ai/vision", Idempotent: true, Module: "ai-runtime"},
	"ai.tts": {Method: "POST", Path: "/v1/ai/tts", Idempotent: true, Module: "ai-runtime"},
	"ai.asr": {Method: "POST", Path: "/v1/ai/asr", Idempotent: true, Module: "ai-runtime"},
	"ai.realtime.token": {Method: "POST", Path: "/v1/ai/realtime/token", Idempotent: true, Module: "ai-runtime"},
	"email.send": {Method: "POST", Path: "/v1/email/send", Idempotent: true, Module: "comm-email"},
	"email.get": {Method: "GET", Path: "/v1/email/{id}", Idempotent: false, Module: "comm-email", PathParams: []string{"id"}},
	"email.list": {Method: "GET", Path: "/v1/email", Idempotent: false, Module: "comm-email"},
	"email.update": {Method: "PATCH", Path: "/v1/email/{id}", Idempotent: true, Module: "comm-email", PathParams: []string{"id"}},
	"email.cancel": {Method: "POST", Path: "/v1/email/{id}/cancel", Idempotent: true, Module: "comm-email", PathParams: []string{"id"}},
	"email.suppress": {Method: "POST", Path: "/v1/email/suppress", Idempotent: true, Module: "comm-email"},
	"email.domain.verify": {Method: "POST", Path: "/v1/email/domains/verify", Idempotent: true, Module: "comm-email"},
	"sms.send": {Method: "POST", Path: "/v1/sms/send", Idempotent: true, Module: "sms"},
	"sms.otp": {Method: "POST", Path: "/v1/sms/otp", Idempotent: true, Module: "sms"},
	"sms.verify": {Method: "POST", Path: "/v1/sms/verify", Idempotent: true, Module: "sms"},
	"sms.status": {Method: "GET", Path: "/v1/sms/{id}", Idempotent: false, Module: "sms", PathParams: []string{"id"}},
	"sms.list": {Method: "GET", Path: "/v1/sms", Idempotent: false, Module: "sms"},
	"scheduling.cron.create": {Method: "POST", Path: "/v1/scheduling/cron", Idempotent: true, Module: "scheduling"},
	"scheduling.cron.get": {Method: "GET", Path: "/v1/scheduling/cron/{id}", Idempotent: false, Module: "scheduling", PathParams: []string{"id"}},
	"scheduling.cron.list": {Method: "GET", Path: "/v1/scheduling/cron", Idempotent: false, Module: "scheduling"},
	"scheduling.cron.delete": {Method: "DELETE", Path: "/v1/scheduling/cron/{id}", Idempotent: true, Module: "scheduling", PathParams: []string{"id"}},
	"scheduling.run.list": {Method: "GET", Path: "/v1/scheduling/runs", Idempotent: false, Module: "scheduling"},
	"scheduling.queue.publish": {Method: "POST", Path: "/v1/scheduling/queue/publish", Idempotent: true, Module: "scheduling"},
	"scheduling.queue.consume": {Method: "POST", Path: "/v1/scheduling/queue/consume", Idempotent: false, Module: "scheduling"},
	"scheduling.webhook.send": {Method: "POST", Path: "/v1/scheduling/webhook/send", Idempotent: true, Module: "scheduling"},
	"scheduling.webhook.subscribe": {Method: "POST", Path: "/v1/scheduling/webhook/subscribe", Idempotent: true, Module: "scheduling"},
	"scheduling.webhook.delivery": {Method: "GET", Path: "/v1/scheduling/webhook/deliveries/{id}", Idempotent: false, Module: "scheduling", PathParams: []string{"id"}},
	"observability.error.capture": {Method: "POST", Path: "/v1/observability/errors", Idempotent: true, Module: "observability"},
	"observability.error.groups": {Method: "GET", Path: "/v1/observability/errors/groups", Idempotent: false, Module: "observability"},
	"observability.event.track": {Method: "POST", Path: "/v1/observability/events", Idempotent: true, Module: "observability"},
	"observability.span.report": {Method: "POST", Path: "/v1/observability/spans", Idempotent: true, Module: "observability"},
	"observability.metric.report": {Method: "POST", Path: "/v1/observability/metrics", Idempotent: true, Module: "observability"},
	"observability.flag.is_enabled": {Method: "GET", Path: "/v1/observability/flags/{key}", Idempotent: false, Module: "observability", PathParams: []string{"key"}},
	"observability.flag.set": {Method: "POST", Path: "/v1/observability/flags", Idempotent: true, Module: "observability"},
	"public_url.create": {Method: "POST", Path: "/v1/public-url", Idempotent: true, Module: "public-url"},
	"public_url.get": {Method: "GET", Path: "/v1/public-url/{id}", Idempotent: false, Module: "public-url", PathParams: []string{"id"}},
	"public_url.claim": {Method: "POST", Path: "/v1/public-url/{id}/claim", Idempotent: true, Module: "public-url", PathParams: []string{"id"}},
	"public_url.delete": {Method: "DELETE", Path: "/v1/public-url/{id}", Idempotent: true, Module: "public-url", PathParams: []string{"id"}},
	"public_url.domain.create": {Method: "POST", Path: "/v1/public-url/domains", Idempotent: true, Module: "public-url"},
	"captcha.verify": {Method: "POST", Path: "/v1/captcha/verify", Idempotent: true, Module: "captcha"},
	"captcha.widget.create": {Method: "POST", Path: "/v1/captcha/widgets", Idempotent: true, Module: "captcha"},
	"pdf.generate": {Method: "POST", Path: "/v1/pdf/generate", Idempotent: true, Module: "pdf"},
	"pdf.merge": {Method: "POST", Path: "/v1/pdf/merge", Idempotent: true, Module: "pdf"},
	"pdf.split": {Method: "POST", Path: "/v1/pdf/split", Idempotent: true, Module: "pdf"},
	"pdf.ocr": {Method: "POST", Path: "/v1/pdf/ocr", Idempotent: true, Module: "pdf"},
	"pdf.watermark": {Method: "POST", Path: "/v1/pdf/watermark", Idempotent: true, Module: "pdf"},
	"image.process": {Method: "POST", Path: "/v1/image/process", Idempotent: true, Module: "image-process"},
	"image.metadata": {Method: "POST", Path: "/v1/image/metadata", Idempotent: true, Module: "image-process"},
	"realtime.token.issue": {Method: "POST", Path: "/v1/realtime/token", Idempotent: true, Module: "realtime"},
	"realtime.channel.create": {Method: "POST", Path: "/v1/realtime/channels", Idempotent: true, Module: "realtime"},
	"realtime.channel.delete": {Method: "DELETE", Path: "/v1/realtime/channels/{channel}", Idempotent: true, Module: "realtime", PathParams: []string{"channel"}},
	"realtime.publish": {Method: "POST", Path: "/v1/realtime/publish", Idempotent: true, Module: "realtime"},
	"realtime.presence.get": {Method: "GET", Path: "/v1/realtime/channels/{channel}/presence", Idempotent: false, Module: "realtime", PathParams: []string{"channel"}},
	"storage.bucket.create": {Method: "POST", Path: "/v1/storage/buckets", Idempotent: true, Module: "storage"},
	"storage.bucket.list": {Method: "GET", Path: "/v1/storage/buckets", Idempotent: false, Module: "storage"},
	"storage.object.presign": {Method: "POST", Path: "/v1/storage/buckets/{bucket}/objects/{key}/presign", Idempotent: true, Module: "storage", PathParams: []string{"bucket", "key"}},
	"storage.object.delete": {Method: "DELETE", Path: "/v1/storage/buckets/{bucket}/objects/{key}", Idempotent: true, Module: "storage", PathParams: []string{"bucket", "key"}},
	"analytics.track": {Method: "POST", Path: "/v1/analytics/track", Idempotent: true, Module: "analytics"},
	"analytics.identify": {Method: "POST", Path: "/v1/analytics/identify", Idempotent: true, Module: "analytics"},
	"analytics.funnel": {Method: "POST", Path: "/v1/analytics/funnel", Idempotent: false, Module: "analytics"},
	"analytics.cohort": {Method: "POST", Path: "/v1/analytics/cohort", Idempotent: false, Module: "analytics"},
	"video.generate": {Method: "POST", Path: "/v1/video/generate", Idempotent: true, Module: "ai-video"},
	"video.status": {Method: "GET", Path: "/v1/video/jobs/{id}", Idempotent: false, Module: "ai-video", PathParams: []string{"id"}},
	"video.cancel": {Method: "POST", Path: "/v1/video/jobs/{id}/cancel", Idempotent: true, Module: "ai-video", PathParams: []string{"id"}},
	"billing.charge.create": {Method: "POST", Path: "/v1/billing/charges", Idempotent: true, Module: "billing"},
	"billing.charge.get": {Method: "GET", Path: "/v1/billing/charges/{id}", Idempotent: false, Module: "billing", PathParams: []string{"id"}},
	"billing.refund.create": {Method: "POST", Path: "/v1/billing/refunds", Idempotent: true, Module: "billing"},
	"byok.register": {Method: "POST", Path: "/v1/byok", Idempotent: true, Module: "account-billing"},
	"byok.list": {Method: "GET", Path: "/v1/byok", Idempotent: false, Module: "account-billing"},
	"byok.test": {Method: "POST", Path: "/v1/byok/{id}/test", Idempotent: true, Module: "account-billing", PathParams: []string{"id"}},
	"byok.disable": {Method: "POST", Path: "/v1/byok/{id}/disable", Idempotent: true, Module: "account-billing", PathParams: []string{"id"}},
	"byok.revoke": {Method: "DELETE", Path: "/v1/byok/{id}", Idempotent: true, Module: "account-billing", PathParams: []string{"id"}},
}

// Get returns the Route for a capability and whether it exists.
func Get(capability string) (Route, bool) {
	r, ok := Table[capability]
	return r, ok
}

// Resolve returns the canonical method + path for a capability, substituting
// any {id}-style path params (URL-escaped). It panics if the capability is
// unknown or a required path param is missing — both are programmer errors
// (the capability set is closed and generated from the SSOT).
func Resolve(capability string, pathParams map[string]string) (method, path string) {
	r, ok := Table[capability]
	if !ok {
		panic(fmt.Sprintf("routes: unknown capability %q", capability))
	}
	path = r.Path
	for _, p := range r.PathParams {
		v, ok := pathParams[p]
		if !ok || v == "" {
			panic(fmt.Sprintf("routes: capability %q requires path param %q", capability, p))
		}
		path = strings.Replace(path, "{"+p+"}", url.PathEscape(v), 1)
	}
	return r.Method, path
}
