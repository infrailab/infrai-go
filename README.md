# infrai-go

Official Go SDK for the [Infrai](https://infrailab.com) unified online-infrastructure
platform. One typed `Client`, 15 module surfaces (14 GA business modules + account),
byte-identical canonical serialisation across Python / TypeScript / Rust / Go.

```
import "github.com/infrailab/infrai-go"

c := infrai.New(infrai.WithAPIKey("sk_live_…"))
res, _ := c.AI().Chat(ctx, &ai.ChatRequest{Messages: "hi"})
fmt.Println(res.Data.Content)
```

- **Version:** 0.2.0  (matches Infrai_SDK_API.md v5.3)
- **Codegen hash:** auto-emitted from `infrai-spec/`; exposed as `infrai.CodegenHash`
- **Go version:** 1.22+
- **License:** Apache-2.0

---

## Module surface (15: 14 GA business modules + account)

> `deploy` / `db` / `auth` are not part of the current GA surface and have no
> accessors in this SDK.

| Accessor          | Package import path                                  | Capabilities                                |
| ----------------- | ---------------------------------------------------- | ------------------------------------------- |
| `c.AI()`          | `modules/ai`         | `chat`, `chat_stream`, `embed`, `image`, `tts`, `asr`, `vision` |
| `c.Email()`       | `modules/email`      | `send`, `status`, `suppress`                |
| `c.SMS()`         | `modules/sms`        | `send`, `otp`, `verify`                     |
| `c.Captcha()`     | `modules/captcha`    | `issue`, `verify`                           |
| `c.PDF()`         | `modules/pdf`        | `generate`, `merge`                         |
| `c.Image()`       | `modules/image`      | `process`, `resize`                         |
| `c.Storage()`     | `modules/storage`    | `sign`, `upload`, `delete`                  |
| `c.Video()`       | `modules/video`      | `transcode`, `status`                       |
| `c.Billing()`     | `modules/billing`    | `balance`, `invoices`                       |
| `c.Analytics()`   | `modules/analytics`  | `track`, `identify`, `query`                |
| `c.Account()`     | `modules/account`    | `me`, `topup`, `keys`                       |
| `c.Realtime()`    | `modules/realtime`   | `publish`, `presence`                       |
| `c.PublicURL()`   | `modules/publicurl`  | `open_tunnel`, `close_tunnel`               |
| `c.Scheduling()`  | `modules/scheduling` | `cron_create`, `queue_publish`              |
| `c.Observability()` | `modules/observability` | `log_batch`, `metric_batch`, `capture_error` |

Plus the cross-cutting helpers:

| Package                       | Use                                          |
| ----------------------------- | -------------------------------------------- |
| `canonical`                   | deterministic JSON for idempotency_key       |
| `errors`                      | 267-code `Registry` mirroring `registry.yaml` (catalog may embed archived codes per the "errors never deleted" axiom; active SSOT = 267) |
| `transport`                   | retry, rate-limit, custom HTTP injection     |
| `streaming`                   | SSE → `<-chan Event` decoder                 |
| `byok`                        | bring-your-own-key registry                  |
| `middleware/{stdlib,echo,fiber,gin}` | net/http middlewares (signature, request-id, panic-recover) |

---

## Install

```
go get github.com/infrailab/infrai-go@latest
```

The SDK has **no third-party runtime dependencies** beyond the Go standard
library.

---

## Quick start

### Synchronous chat

```go
package main

import (
    "context"
    "fmt"
    "log"
    "os"

    "github.com/infrailab/infrai-go"
    "github.com/infrailab/infrai-go/modules/ai"
)

func main() {
    c := infrai.New(infrai.WithAPIKey(os.Getenv("INFRAI_API_KEY")))
    res, err := c.AI().Chat(context.Background(), &ai.ChatRequest{
        Messages: "Why is the sky blue? Reply in one sentence.",
        Quality:  "balanced",
    })
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(res.Data.Content)
}
```

### Streaming chat

```go
chunks, errs := c.AI().ChatStream(ctx, &ai.ChatRequest{Messages: "tell a joke"})
for ch := range chunks {
    fmt.Print(ch.Delta)
}
if err := <-errs; err != nil {
    log.Fatal(err)
}
```

The channels are closed when the upstream stream finishes naturally; the error
channel is single-shot.

### Send an email

```go
import "github.com/infrailab/infrai-go/modules/email"

_, err := c.Email().Send(ctx, &email.SendRequest{
    To: []string{"alice@example.com"},
    Subject: "Welcome",
    HTML: "<p>Hello from Infrai</p>",
})
```

### Send an OTP SMS

```go
res, _ := c.SMS().OTP(ctx, &sms.OTPRequest{To: "+15551234567", Length: 6})
ok, _  := c.SMS().Verify(ctx, res.Data.VerificationID, userCode)
```

---

## BYOK (bring your own key)

```go
import "github.com/infrailab/infrai-go/byok"

err := byok.ServerRegister(ctx, c.Transport(), byok.Key{
    Provider: byok.ProviderOpenAI,
    Secret:   os.Getenv("OPENAI_API_KEY"),
})
```

After this, OpenAI-routed `ai.chat` / `ai.embed` calls bill against your own
quota instead of the platform pool. The platform still handles retries,
observability, idempotency and BYOK trial → primary state transitions.

---

## Echo / Fiber / Gin middleware

All three framework adapters re-export the same `net/http` middlewares from
`middleware/stdlib`. We deliberately do NOT pull in `echo` / `fiber` / `gin` as
direct dependencies so the SDK stays lean.

```go
// Echo
import (
    "github.com/labstack/echo/v4"
    inframw "github.com/infrailab/infrai-go/middleware/echo"
)

e := echo.New()
e.POST("/hook", echo.WrapHandler(
    inframw.VerifyWebhook("whsec_xxx", 5*time.Minute)(echo.WrapH(myHandler))))
```

```go
// Fiber
import (
    "github.com/gofiber/fiber/v2"
    "github.com/gofiber/fiber/v2/middleware/adaptor"
    inframw "github.com/infrailab/infrai-go/middleware/fiber"
)

app := fiber.New()
app.Post("/hook", adaptor.HTTPHandler(
    inframw.VerifyWebhook("whsec_xxx", 5*time.Minute)(myHandler)))
```

```go
// Gin
import (
    "github.com/gin-gonic/gin"
    inframw "github.com/infrailab/infrai-go/middleware/gin"
)

r := gin.Default()
r.POST("/hook", gin.WrapH(
    inframw.VerifyWebhook("whsec_xxx", 5*time.Minute)(myHandler)))
```

The stdlib version drops in anywhere `http.Handler` is expected:

```go
import mw "github.com/infrailab/infrai-go/middleware/stdlib"

mux := http.NewServeMux()
mux.Handle("/hook", mw.VerifyWebhook(secret, 5*time.Minute)(handler))
http.ListenAndServe(":8080", mw.RequestID()(mux))
```

---

## Error handling

Every server-side failure surfaces as `*errors.InfraiError` (wrapped with
`%w` where applicable). The 267-code closed-set registry is mirrored from
`infrai-spec/errors/registry.yaml` and exposes per-code HTTP status, retryable
flag and backoff policy. (Per the "errors never deleted" axiom the generated
catalog may still embed archived code strings; the active SSOT count is 267.)

```go
res, err := c.AI().Chat(ctx, &ai.ChatRequest{Messages: "hi"})
if err != nil {
    if ie, ok := infrai.AsInfraiError(err); ok {
        switch ie.Code() {
        case "INSUFFICIENT_CREDIT":
            // ask user to top up
        case "RATE_LIMIT_USER":
            // back off and retry — see ie.Spec().BaseMs
        }
    }
    if infrai.IsRetryable(err) {
        // SDK already retried per policy; this is the final failure
    }
}
```

---

## Cross-language byte parity

`canonical.Marshal` produces byte-identical output to:

- Python `infrai.canonical.serialize` (in `python/infrai/`)
- TypeScript `@infrai/canonical` (in `typescript/src/canonical/serialize.ts`)
- Rust `infrai::canonical` (in `rust/src/canonical.rs`)

The same hash → same `idempotency_key` on every platform. Tests in
`tests/canonical_test.go` pin the wire format with fixed expected strings.

Rules (mirroring `Infrai_SDK_Conventions.md §5`):

1. Object keys sorted lexicographically (UTF-8 code-point order).
2. No whitespace between tokens.
3. ASCII-safe: non-ASCII chars stay literal (no `\uXXXX` escapes).
4. Numbers: integers as integers, floats with shortest round-trippable form.
5. NaN / ±Inf → error.

---

## Idempotency

Every POST/PUT/PATCH carries an auto-generated `Idempotency-Key`:

```
key = sha256(account_id + "|" + request_id + "|" + capability + "|" + content_hash)
content_hash = sha256(canonical.Marshal(body))
```

`request_id` is a UUID v7 (time-ordered) so the platform can deduplicate
retries within a 24-hour window. To override, set `req.NoIdemKey = true` on
the underlying `transport.Request` (rare).

---

## Configuration options

```go
c := infrai.New(
    infrai.WithAPIKey("sk_live_..."),
    infrai.WithBaseURL("https://api.infrailab.com"),
    infrai.WithUserAgent("my-service/1.4"),
    infrai.WithTimeout(30*time.Second),
    infrai.WithRetry(transport.RetryPolicy{
        MaxAttempts:    3,
        InitialDelayMs: 100,
        MaxDelayMs:     5000,
        Jitter:         true,
    }),
    // inject your own httpcli for mTLS, custom proxies, etc.
    infrai.WithHTTPClient(myHTTPClient),
    // or a fully custom Doer (tests, replays):
    infrai.WithTransport(myMockTransport),
)
```

All `Option`s are pure functions; the `Client` is safe for concurrent use.

---

## Webhooks

```go
ev, err := infrai.VerifyWebhook(req.Header, body, secret, 5*time.Minute)
if err != nil {
    if errors.Is(err, infrai.ErrWebhookSignature) { /* 401 */ }
    if errors.Is(err, infrai.ErrWebhookExpired)   { /* 401 */ }
    return
}
switch ev.Type {
case "ai.chat.done":      // ev.Data carries model, tokens, cost
case "billing.topup.succeeded":
case "scheduling.job.done":
}
```

For generating webhook signatures in tests:

```go
ts, sig := infrai.SignWebhook(body, secret, time.Now())
```

---

## Running the examples

```
cd examples
INFRAI_API_KEY=sk_live_... go run ./basic_chat
INFRAI_API_KEY=sk_live_... go run ./stream_chat
INFRAI_WEBHOOK_SECRET=whsec_... go run ./webhook_handler
go run ./topup 25
go run ./sms_otp +15551234567
go run ./pdf_generate
go run ./upload_image ./photo.png
INFRAI_API_KEY=... OPENAI_API_KEY=... go run ./byok_setup
INFRAI_WEBHOOK_SECRET=... go run ./echo_app
INFRAI_WEBHOOK_SECRET=... go run ./fiber_app
```

---

## Running the tests

```
go test ./...
go test -race ./...
go test -v -run TestCanonical ./tests
```

The test suite uses only `net/http/httptest` + the standard library — no
network, no Docker, no flakes.

---

## Contributing

See [CONTRIBUTING.md](./CONTRIBUTING.md). TL;DR: never hand-edit
`enums/enums.go` or `errors/codes.go` — they're generated from
`infrai-spec/codegen/emit_go.py`. Module surfaces are normal Go code and may be
hand-edited as long as `go vet ./...` and `go test ./...` stay green.

---

## Versioning

Semver from `0.2.0` onward. Breaking changes are forbidden inside a major
version per the Infrai anti-drift covenant (SSOT axiom #1). See
[CHANGELOG.md](./CHANGELOG.md).
