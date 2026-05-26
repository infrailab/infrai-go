# Changelog

All notable changes to `infrai-go` are recorded here. Format inspired by
[Keep a Changelog](https://keepachangelog.com/) and the project follows
semantic versioning from `0.2.0` onward.

## [Unreleased] — 2026-05-24 (R9 archival)

### Removed
- `c.Deploy()` / `c.DB()` / `c.Auth()` accessors and their `modules/{deploy,db,auth}`
  packages — `deploy` / `db` / `auth` were archived to `archive/phase3-candidates/`
  as **Phase 3 candidates**. Current surface = 15 (14 GA business modules + account).

### Changed
- Active SSOT error-code count is **267** (was advertised as 273); active enum
  count is **98** (was 110). Per the "errors never deleted" axiom the generated
  catalog may still embed archived code strings; the active registry count is 267.

> Note: the `[0.2.0]` entry below is a point-in-time snapshot (2026-05-23) kept
> verbatim for audit. The counts/modules above supersede it.

## [0.2.0] — 2026-05-23

First public release of the Go SDK with the full 14+4 module surface.

### Added

- `Client` constructor with `Option` functional configuration: `WithAPIKey`,
  `WithBaseURL`, `WithHTTPClient`, `WithTimeout`, `WithRetry`, `WithUserAgent`,
  `WithTransport`.
- 18 module accessors on `*Client`:
  - 14 service modules: AI, Email, SMS, Captcha, PDF, Image, Storage, Video,
    Billing, Deploy, DB, Auth, Analytics, Account
  - 4 platform modules: Realtime, PublicURL, Scheduling, Observability
- `canonical` package — deterministic, byte-identical JSON serialiser matching
  Python / TypeScript / Rust outputs.
- `errors` package — 273-code closed-set registry mirroring
  `infrai-spec/errors/registry.yaml`, with `IsRetryable`, `As`, `New`,
  `NewModule`, `FromJSON`, `Known` helpers.
- `transport` package — auth, idempotency-key generation, retry with jitter,
  rate-limiting (token bucket), pluggable `Doer` for tests and mocks.
- `streaming` package — SSE parser delivering events on a buffered channel.
- `byok` package — in-process key registry plus server-side `ServerRegister`.
- `internal/idempotency` package — `sha256(account|request|capability|content_hash)`
  formula with UUID v7 request id generator.
- `middleware/{stdlib,echo,fiber,gin}` — net/http middlewares for inbound
  webhook verification, request-id propagation, and panic recovery. Adapters
  re-export the stdlib version so the SDK avoids a hard dependency on each
  framework.
- `infrai.VerifyWebhook` / `infrai.SignWebhook` — HMAC-SHA256 signing helpers
  with timestamp tolerance.
- 10 end-to-end examples covering basic chat, streaming, BYOK, SMS OTP, PDF,
  storage, top-up, webhook handler, echo and fiber integration.
- 148 tests across all packages using only `net/http/httptest` (no network).

### SSOT alignment

- Generated source files (`enums/enums.go`, `enums/version.go`,
  `errors/codes.go`) emitted via `infrai-spec/codegen/emit_go.py`.
- `CodegenHash` exposed for `metadata.client_codegen_hash` and parity checks.
- `SDKAPIVersion` constant pinned at `"5.3"` (matches `Infrai_SDK_API.md`).

### Notes

- No third-party runtime dependencies beyond the Go standard library.
- Go 1.22+ required.
