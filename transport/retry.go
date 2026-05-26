package transport

import (
	"math"
	"math/rand"
	"time"

	infraerr "github.com/infrailab/infrai-go/errors"
)

// RetryPolicy is the SDK retry policy. The zero value retries 3 times with
// exponential backoff + jitter, matching infrai-spec/errors/registry.yaml's
// retry_policy_default.
type RetryPolicy struct {
	MaxAttempts    int
	InitialDelayMs int
	MaxDelayMs     int
	Jitter         bool
}

// DefaultRetry returns the SSOT default policy.
func DefaultRetry() RetryPolicy {
	return RetryPolicy{
		MaxAttempts:    infraerr.RetryDefault.MaxAttempts,
		InitialDelayMs: infraerr.RetryDefault.InitialDelayMs,
		MaxDelayMs:     infraerr.RetryDefault.MaxDelayMs,
		Jitter:         infraerr.RetryDefault.Jitter,
	}
}

// delay computes the backoff for the n-th retry (n starts at 1).
func (p RetryPolicy) delay(attempt int) time.Duration {
	if attempt <= 0 {
		attempt = 1
	}
	base := float64(p.InitialDelayMs)
	if base <= 0 {
		base = 100
	}
	max := float64(p.MaxDelayMs)
	if max <= 0 {
		max = 5000
	}
	d := math.Min(max, base*math.Pow(2, float64(attempt-1)))
	if p.Jitter {
		// full-jitter: [0, d]
		d = rand.Float64() * d // #nosec G404 — jitter doesn't need crypto-grade entropy
	}
	if d < 1 {
		d = 1
	}
	return time.Duration(d) * time.Millisecond
}
