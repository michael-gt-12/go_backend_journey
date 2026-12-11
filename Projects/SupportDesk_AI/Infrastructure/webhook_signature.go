package infrastructure

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	// HeaderWebhookTimestamp is the Unix seconds header required on webhook requests.
	HeaderWebhookTimestamp = "X-Webhook-Timestamp"
	// HeaderWebhookSignature is the hex-encoded HMAC-SHA256 signature header.
	HeaderWebhookSignature = "X-Webhook-Signature"
	// DefaultWebhookMaxSkew is the maximum allowed clock difference for webhook timestamps.
	DefaultWebhookMaxSkew = 5 * time.Minute
)

var (
	ErrMissingWebhookHeaders = errors.New("missing webhook signature or timestamp header")
	ErrInvalidTimestamp      = errors.New("invalid webhook timestamp")
	ErrStaleTimestamp        = errors.New("webhook timestamp outside allowed window")
	ErrInvalidSignature      = errors.New("invalid webhook signature")
)

// ComputeWebhookSignature returns hex(HMAC_SHA256(secret, timestamp + "." + rawBody)).
func ComputeWebhookSignature(secret, timestamp string, rawBody []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(rawBody)
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyWebhookSignature validates the timestamp window and constant-time HMAC-SHA256 signature.
func VerifyWebhookSignature(secret, timestamp, signature string, rawBody []byte, now time.Time, maxSkew time.Duration) error {
	tsRaw := strings.TrimSpace(timestamp)
	sigRaw := strings.TrimSpace(signature)
	if tsRaw == "" || sigRaw == "" {
		return ErrMissingWebhookHeaders
	}
	if secret == "" {
		return ErrInvalidSignature
	}

	unixSec, err := strconv.ParseInt(tsRaw, 10, 64)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidTimestamp, err)
	}

	if maxSkew <= 0 {
		maxSkew = DefaultWebhookMaxSkew
	}
	tsTime := time.Unix(unixSec, 0)
	diff := now.Sub(tsTime)
	if diff < 0 {
		diff = -diff
	}
	if diff > maxSkew {
		return ErrStaleTimestamp
	}

	providedMAC, err := hex.DecodeString(sigRaw)
	if err != nil {
		return ErrInvalidSignature
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(tsRaw))
	mac.Write([]byte("."))
	mac.Write(rawBody)
	expectedMAC := mac.Sum(nil)

	if !hmac.Equal(expectedMAC, providedMAC) {
		return ErrInvalidSignature
	}
	return nil
}

