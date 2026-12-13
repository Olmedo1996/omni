// Package channels is the public API of the channels module (spec 0009): the normalised
// event every provider adapter produces, and the webhook signature scheme the simulator
// uses and the ingestion (spec 0010) verifies. Provider adapters live in sub-packages
// (channels/simulator) and only bootstrap imports them; the core never does (ADR-0007).
package channels

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// HTTP headers of a signed webhook.
const (
	HeaderTimestamp = "X-Omni-Timestamp"
	HeaderSignature = "X-Omni-Signature"
)

// Webhook verification errors. They never carry the secret, the body or the signature.
var (
	ErrBadSignature   = errors.New("channels: invalid webhook signature")
	ErrBadTimestamp   = errors.New("channels: invalid webhook timestamp")
	ErrStaleTimestamp = errors.New("channels: webhook timestamp outside the allowed window")
)

// Sign returns the value of HeaderSignature: "v1=" + hex(HMAC-SHA256(secret, ts "." body))
// where ts is the RFC 3339 time (UTC, seconds). The timestamp is part of the signed
// message, so a captured body cannot be replayed with a fresh header.
func Sign(secret []byte, at time.Time, body []byte) string {
	return "v1=" + hex.EncodeToString(mac(secret, at.UTC().Format(time.RFC3339), body))
}

// Verify checks signature against the timestamp header and body in constant time, and
// that the timestamp is within tolerance of now (past or future).
func Verify(secret []byte, signature, timestamp string, body []byte, now time.Time, tolerance time.Duration) error {
	at, err := time.Parse(time.RFC3339, timestamp)
	if err != nil {
		return ErrBadTimestamp
	}
	hexSig, ok := strings.CutPrefix(signature, "v1=")
	if !ok {
		return ErrBadSignature
	}
	got, err := hex.DecodeString(hexSig)
	if err != nil || !hmac.Equal(got, mac(secret, at.UTC().Format(time.RFC3339), body)) {
		return ErrBadSignature
	}
	if d := now.Sub(at); d > tolerance || d < -tolerance {
		return ErrStaleTimestamp
	}
	return nil
}

func mac(secret []byte, ts string, body []byte) []byte {
	h := hmac.New(sha256.New, secret)
	h.Write([]byte(ts))
	h.Write([]byte{'.'})
	h.Write(body)
	return h.Sum(nil)
}

// Kind is what happened at the provider.
type Kind string

// The kinds of inbound event.
const (
	KindMessage  Kind = "message"  // the contact wrote
	KindStatus   Kind = "status"   // delivery state of a message omni sent
	KindEcho     Kind = "echo"     // a message sent by the account outside omni
	KindReaction Kind = "reaction" // reserved for later specs
)

// Delivery states a provider can report. Monotonic order is decided in spec 0012.
const (
	StatusSent      = "sent"
	StatusDelivered = "delivered"
	StatusRead      = "read"
	StatusFailed    = "failed"
)

// MaxIDLen bounds provider ids (they end up in unique indexes).
const MaxIDLen = 255

// InboundEvent is the provider-neutral form of one webhook event. EventID identifies the
// delivery (webhook_receipts, spec 0010); MessageID identifies the message at the provider
// (messages unique key). Both are chosen by the provider and are untrusted text.
type InboundEvent struct {
	EventID     string    `json:"event_id"`
	Kind        Kind      `json:"kind"`
	ContactRef  string    `json:"contact_ref"` // stable id of the contact at the provider (identity)
	ContactName string    `json:"contact_name,omitempty"`
	MessageID   string    `json:"message_id,omitempty"`
	Text        string    `json:"text,omitempty"`
	Status      string    `json:"status,omitempty"` // KindStatus only
	OccurredAt  time.Time `json:"occurred_at"`
}

// Validate checks the shape of the event. It does not look at business rules.
func (e InboundEvent) Validate() error {
	bad := func(what string) error { return fmt.Errorf("channels: invalid event: %s", what) }
	switch {
	case e.EventID == "" || len(e.EventID) > MaxIDLen:
		return bad("event_id")
	case e.ContactRef == "" || len(e.ContactRef) > MaxIDLen:
		return bad("contact_ref")
	case e.OccurredAt.IsZero():
		return bad("occurred_at")
	case len(e.MessageID) > MaxIDLen:
		return bad("message_id")
	}
	switch e.Kind {
	case KindMessage, KindEcho:
		if e.MessageID == "" {
			return bad("message_id")
		}
	case KindStatus:
		if e.MessageID == "" {
			return bad("message_id")
		}
		switch e.Status {
		case StatusSent, StatusDelivered, StatusRead, StatusFailed:
		default:
			return bad("status")
		}
	case KindReaction:
		if e.MessageID == "" {
			return bad("message_id")
		}
	default:
		return bad("kind")
	}
	return nil
}
