package infrastructure

import (
	"errors"
	"strconv"
	"testing"
	"time"
)

func TestVerifyWebhookSignature(t *testing.T) {
	secret := "test-webhook-secret"
	body := []byte(`{"event_id":"evt_1","subject":"Help","body":"Broken","customer_email":"a@b.com"}`)
	now := time.Unix(1700000000, 0)
	ts := strconv.FormatInt(now.Unix(), 10)
	validSig := ComputeWebhookSignature(secret, ts, body)

	tests := []struct {
		name    string
		secret  string
		ts      string
		sig     string
		body    []byte
		wantErr error
	}{
		{
			name:   "valid signature",
			secret: secret,
			ts:     ts,
			sig:    validSig,
			body:   body,
		},
		{
			name:    "missing timestamp",
			secret:  secret,
			ts:      "",
			sig:     validSig,
			body:    body,
			wantErr: ErrMissingWebhookHeaders,
		},
		{
			name:    "missing signature",
			secret:  secret,
			ts:      ts,
			sig:     "",
			body:    body,
			wantErr: ErrMissingWebhookHeaders,
		},
		{
			name:    "non-numeric timestamp",
			secret:  secret,
			ts:      "not-a-number",
			sig:     validSig,
			body:    body,
			wantErr: ErrInvalidTimestamp,
		},
		{
			name:    "stale timestamp older than 5 minutes",
			secret:  secret,
			ts:      strconv.FormatInt(now.Add(-6*time.Minute).Unix(), 10),
			sig:     ComputeWebhookSignature(secret, strconv.FormatInt(now.Add(-6*time.Minute).Unix(), 10), body),
			body:    body,
			wantErr: ErrStaleTimestamp,
		},
		{
			name:    "stale timestamp further than 5 minutes in future",
			secret:  secret,
			ts:      strconv.FormatInt(now.Add(6*time.Minute).Unix(), 10),
			sig:     ComputeWebhookSignature(secret, strconv.FormatInt(now.Add(6*time.Minute).Unix(), 10), body),
			body:    body,
			wantErr: ErrStaleTimestamp,
		},
		{
			name:    "bad signature",
			secret:  secret,
			ts:      ts,
			sig:     "deadbeef",
			body:    body,
			wantErr: ErrInvalidSignature,
		},
		{
			name:    "tampered body",
			secret:  secret,
			ts:      ts,
			sig:     validSig,
			body:    []byte(`{"event_id":"evt_1","subject":"Tampered","body":"Broken","customer_email":"a@b.com"}`),
			wantErr: ErrInvalidSignature,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := VerifyWebhookSignature(tc.secret, tc.ts, tc.sig, tc.body, now, DefaultWebhookMaxSkew)
			if tc.wantErr == nil {
				if err != nil {
					t.Fatalf("expected nil error, got %v", err)
				}
				return
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected error %v, got %v", tc.wantErr, err)
			}
		})
	}
}

