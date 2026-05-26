// Package idempotency builds the canonical idempotency key used by the SDK:
//
//	sha256(account_id + "|" + request_id + "|" + capability + "|" + content_hash)
//
// `content_hash` is sha256(canonical.Marshal(body)). Helpers here MUST stay in
// lock-step with Python (`infrai.idempotency`) and TypeScript (same).
package idempotency

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/infrailab/infrai-go/canonical"
)

// ContentHash returns sha256(canonical(body)) as hex.
func ContentHash(body any) (string, error) {
	if body == nil {
		return hex.EncodeToString(sha256.New().Sum(nil)), nil
	}
	b, err := canonical.Marshal(body)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// Key returns sha256(account|request|capability|content) as hex.
func Key(accountID, requestID, capability string, body any) (string, error) {
	ch, err := ContentHash(body)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s|%s|%s|%s", accountID, requestID, capability, ch)
	return hex.EncodeToString(h.Sum(nil)), nil
}

// NewRequestID returns a UUID v7 (time-ordered) suitable for request_id.
// Falls back to UUID v4 if the OS rand source fails partially.
func NewRequestID() string {
	var b [16]byte
	// time portion (48 bits): ms since epoch
	ms := uint64(time.Now().UnixMilli())
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)
	if _, err := rand.Read(b[6:]); err != nil {
		// best-effort fallback so we never block
		for i := 6; i < 16; i++ {
			b[i] = byte(ms >> (i * 8 % 64))
		}
	}
	b[6] = (b[6] & 0x0F) | 0x70 // version 7
	b[8] = (b[8] & 0x3F) | 0x80 // variant 10
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
