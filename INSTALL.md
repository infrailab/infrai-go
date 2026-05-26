# Install

## Prerequisites

- Go 1.22 or newer
- (Optional, but common) `direnv` or another environment manager so your
  `INFRAI_API_KEY` doesn't end up in shell history.

## Add to your project

```
go get github.com/infrailab/infrai-go@latest
```

## Pin a specific version

```
go get github.com/infrailab/infrai-go@v0.2.0
```

## Verify it's wired

```go
// main.go
package main

import (
    "fmt"

    "github.com/infrailab/infrai-go"
)

func main() {
    fmt.Println("SDK:", infrai.Version)
    fmt.Println("API:", infrai.SDKAPIVersion)
    fmt.Println("Codegen hash:", infrai.CodegenHash)
}
```

```
go run .
# SDK: 0.2.0
# API: 5.3
# Codegen hash: b35ce73d2f7868e4
```

## No third-party dependencies

The SDK uses only the Go standard library at runtime. There is no cgo, no
generated protobufs, no transitive supply-chain liability. Inspect `go.mod` to
confirm:

```
$ cat go.mod
module github.com/infrailab/infrai-go
go 1.22
```

## Behind a corporate proxy / mTLS

Inject your own `*http.Client`:

```go
import (
    "crypto/tls"
    "net/http"

    "github.com/infrailab/infrai-go"
)

mTLS := &http.Client{
    Transport: &http.Transport{TLSClientConfig: &tls.Config{ /* … */ }},
}
c := infrai.New(
    infrai.WithAPIKey("sk_live_…"),
    infrai.WithHTTPClient(mTLS),
)
```

## Air-gapped / on-prem deployments

```go
c := infrai.New(
    infrai.WithBaseURL("https://infrai.internal.acme.example"),
    infrai.WithAPIKey("sk_live_…"),
)
```

The SDK never phones home; the only outbound traffic is to whatever `BaseURL`
points at.

## Troubleshooting

| Symptom | Likely cause | Fix |
| --- | --- | --- |
| `infrai: marshal request body: …` | non-JSON-serialisable type in request | replace with `json.RawMessage` or a typed struct |
| `infrai[transport/INTERNAL_ERROR]: HTTP 502: …` | upstream blip; the SDK already retried per policy | inspect `infrai.IsRetryable(err)` and back off further |
| `infrai: webhook signature mismatch` | clock drift between sender and receiver | widen the `tolerance` argument (max 600s recommended) |
| Build error `undefined: ai.Module` | stale `go.sum` | `go mod tidy && go mod verify` |
