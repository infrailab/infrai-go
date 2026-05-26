package infrai

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// WebhookEvent is the parsed body of an inbound webhook.
type WebhookEvent struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	CreatedAt int64          `json:"created_at"`
	Data      map[string]any `json:"data"`
}

// ErrWebhookSignature is returned by VerifyWebhook on signature mismatch.
var ErrWebhookSignature = errors.New("infrai: webhook signature mismatch")

// ErrWebhookExpired is returned when the X-Infrai-Timestamp is too old.
var ErrWebhookExpired = errors.New("infrai: webhook timestamp out of window")

// VerifyWebhook checks HMAC-SHA256 over the timestamp+body and decodes the JSON.
//
// `headers` is the inbound request headers (use req.Header). `body` is the raw
// request body bytes. `secret` is the webhook secret minted by the platform.
// `tolerance` rejects timestamps further apart than this many seconds (300
// recommended).
func VerifyWebhook(headers http.Header, body []byte, secret string, tolerance time.Duration) (*WebhookEvent, error) {
	sig := headers.Get("X-Infrai-Signature")
	tsStr := headers.Get("X-Infrai-Timestamp")
	if sig == "" || tsStr == "" {
		return nil, ErrWebhookSignature
	}
	ts, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil {
		return nil, ErrWebhookSignature
	}
	if tolerance > 0 {
		delta := time.Now().Unix() - ts
		if delta < 0 {
			delta = -delta
		}
		if time.Duration(delta)*time.Second > tolerance {
			return nil, ErrWebhookExpired
		}
	}
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.", ts)
	mac.Write(body)
	expect := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expect), []byte(sig)) {
		return nil, ErrWebhookSignature
	}
	var ev WebhookEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		return nil, err
	}
	return &ev, nil
}

// SignWebhook returns the (timestamp, signature) pair for outbound webhook
// emission. Useful for testing handlers.
func SignWebhook(body []byte, secret string, now time.Time) (timestamp string, signature string) {
	ts := now.Unix()
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.", ts)
	mac.Write(body)
	return strconv.FormatInt(ts, 10), hex.EncodeToString(mac.Sum(nil))
}
