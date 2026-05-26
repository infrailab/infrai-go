// Package byok ("bring your own key") wires a customer-owned vendor key into
// the SDK so subsequent calls bypass the platform pool for billing while
// still flowing through the platform for routing, retries, and observability.
//
// Keys are registered server-side via /v1/byok/register. Locally the SDK
// keeps a tiny in-process registry so callers can opt in per-call via
// `transport.WithBYOK`.
package byok

import (
	"context"
	"net/http"
	"sync"

	"github.com/infrailab/infrai-go/transport"
)

// Provider is one BYOK vendor (openai / anthropic / aws-ses / twilio / ...).
type Provider string

// Provider constants — keep aligned with infrai-spec/enums/byok_provider.yaml.
const (
	ProviderOpenAI    Provider = "openai"
	ProviderAnthropic Provider = "anthropic"
	ProviderGoogle    Provider = "google"
	ProviderCohere    Provider = "cohere"
	ProviderStability Provider = "stability"
	ProviderAWS       Provider = "aws"
	ProviderTwilio    Provider = "twilio"
	ProviderSendgrid  Provider = "sendgrid"
)

// Key is one BYOK credential.
type Key struct {
	Provider Provider
	Secret   string
	Region   string
	Project  string
}

// Registry is an in-process BYOK key store. Safe for concurrent use.
type Registry struct {
	mu   sync.RWMutex
	keys map[Provider]Key
}

// NewRegistry constructs an empty registry.
func NewRegistry() *Registry { return &Registry{keys: map[Provider]Key{}} }

// Register stores a key for the given provider (last write wins).
func (r *Registry) Register(k Key) { r.mu.Lock(); defer r.mu.Unlock(); r.keys[k.Provider] = k }

// Get returns the registered key for the provider (ok=false if absent).
func (r *Registry) Get(p Provider) (Key, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	k, ok := r.keys[p]
	return k, ok
}

// All returns a snapshot of every registered key.
func (r *Registry) All() []Key {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Key, 0, len(r.keys))
	for _, k := range r.keys {
		out = append(out, k)
	}
	return out
}

// ServerRegister tells the platform about a BYOK key so it can route calls
// through it on behalf of the account.
func ServerRegister(ctx context.Context, rt *transport.Transport, k Key) error {
	_, err := rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/byok/register",
		Body: map[string]string{
			"provider": string(k.Provider),
			"secret":   k.Secret,
			"region":   k.Region,
			"project":  k.Project,
		},
		Capability: "byok.register",
	}, nil)
	return err
}
