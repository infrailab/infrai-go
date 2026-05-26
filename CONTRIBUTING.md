# Contributing

Thanks for taking the time to look. The Infrai SDK packages share a strict
SSOT (single source of truth) covenant — read it before opening a PR.

## Ground rules (the anti-drift five)

1. **SSOT** — enums and error codes are emitted from `infrai-spec/` via
   `codegen/emit_go.py`. Hand-editing `enums/enums.go` or `errors/codes.go`
   is rejected at PR review.
2. **Contracts are code** — module method signatures, request / response
   structs and JSON tags must match `Infrai_SDK_API.md`. Drift triggers the
   reconciliation audit.
3. **Three-pillar hot-swap** — module / vendor / key. Don't bake vendor IDs
   into Go enums; route through the registry helpers.
4. **Module-local tests** — every module gains a `module_test.go` next to its
   source. The cross-package `tests/` directory is for integration only.
5. **Idempotency-first** — POST / PUT / PATCH always carry an
   `Idempotency-Key` derived from `canonical.Marshal(body)`. Don't bypass it.

## Repo layout

```
go/
├── infrai.go                  // Client + 18 module accessors
├── webhook.go                 // VerifyWebhook / SignWebhook
├── canonical/                 // deterministic JSON serialiser
├── enums/                     // codegen-emitted; do not edit by hand
├── errors/                    // codegen-emitted Registry; do not edit by hand
├── transport/                 // auth, retry, rate-limit, idem key
├── streaming/                 // SSE parser → channel
├── byok/                      // bring-your-own-key
├── internal/idempotency/      // sha256 formula
├── modules/<mod>/<mod>.go     // 18 module surfaces
├── middleware/{stdlib,echo,fiber,gin}/
├── examples/<example>/main.go // 10 runnable examples
├── tests/                     // cross-package integration tests
├── README.md
├── INSTALL.md
├── CHANGELOG.md
└── go.mod
```

## Local development

```bash
git clone https://github.com/infrailab/infrai-sdk-packages
cd infrai-sdk-packages/go
go mod tidy
go vet ./...
go test ./...
```

Smoke a single example:

```bash
INFRAI_API_KEY=sk_test_… go run ./examples/basic_chat
```

## Adding a new module

1. Confirm the capability surface in `infrai-spec/contracts/<module>.yaml`.
2. Create `modules/<module>/<module>.go` exposing a `Module` struct + `New(rt
   *transport.Transport)` constructor.
3. Register the accessor in `infrai.go` (`Client.<Module>()`).
4. Write `modules/<module>/<module>_test.go` with ≥ 3 tests covering happy
   path, error mapping, and an edge case.
5. Add an `examples/<example>/main.go` if the module is end-user-facing.
6. Update `README.md`'s module surface table.
7. Bump `CHANGELOG.md` under the in-progress version.

## Adding a new error code

`errors/codes.go` is generated. Edit `infrai-spec/errors/registry.yaml`, then:

```bash
python3 infrai-spec/codegen/emit_go.py > go/errors/codes.go
```

Never remove a code (registry append-only) and never change the HTTP status
of an existing code (clients depend on it).

## Style

- `gofmt -s` clean.
- No vendored dependencies, no cgo, no generated protobufs.
- Add the `Co-Authored-By: …` trailer if your patch was AI-assisted.

## Reporting bugs / requests

Open an issue with:

- SDK version (`infrai.Version`)
- Go version (`go version`)
- Minimal repro using `httptest.Server` so we can run it locally
- The full error including `*InfraiError` request_id if available

## License

Apache-2.0. See `LICENSE` at the repo root.
