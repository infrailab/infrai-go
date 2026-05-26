package transport

import (
	"context"
	"sync"
	"time"
)

// RateLimiter is a simple token-bucket suitable for the SDK's client-side
// guards (the server is the source of truth — this just smooths bursts).
//
// Zero-value RateLimiter is unusable; construct with NewRateLimiter.
type RateLimiter struct {
	mu       sync.Mutex
	tokens   float64
	capacity float64
	rate     float64 // tokens/sec
	last     time.Time
}

// NewRateLimiter creates a bucket of `capacity` tokens refilled at `rate`/sec.
func NewRateLimiter(capacity, ratePerSec float64) *RateLimiter {
	return &RateLimiter{
		tokens:   capacity,
		capacity: capacity,
		rate:     ratePerSec,
		last:     time.Now(),
	}
}

// Wait blocks until one token is available or ctx is cancelled.
func (r *RateLimiter) Wait(ctx context.Context) error {
	for {
		wait := r.reserve()
		if wait <= 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

func (r *RateLimiter) reserve() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	elapsed := now.Sub(r.last).Seconds()
	r.last = now
	r.tokens += elapsed * r.rate
	if r.tokens > r.capacity {
		r.tokens = r.capacity
	}
	if r.tokens >= 1 {
		r.tokens--
		return 0
	}
	deficit := 1 - r.tokens
	if r.rate <= 0 {
		return time.Hour // effectively blocked
	}
	return time.Duration(deficit/r.rate*float64(time.Second)) + time.Millisecond
}
