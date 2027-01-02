// Package domain holds the rules of outgoing webhooks (spec 0043, part 2). Pure: no I/O.
package domain

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// The events a webhook can hear (spec 0043 §5.5).
const (
	EventConversationCreated       = "conversation.created"
	EventConversationStatusChanged = "conversation.status_changed"
	EventConversationAssigned      = "conversation.assigned"
	EventMessageCreated            = "message.created"
	EventMessageUpdated            = "message.updated" // spec 0055: edited by the team or the contact
	EventMessageDeleted            = "message.deleted" // spec 0055: taken back by the team or the contact
	EventContactCreated            = "contact.created"
	EventContactUpdated            = "contact.updated"
	EventCSATReceived              = "csat.received"
	// Spec 0067: an order of a conversation was sent, paid or cancelled.
	EventOrderSent      = "order.sent"
	EventOrderPaid      = "order.paid"
	EventOrderCancelled = "order.cancelled"
	// Spec 0078: an order whose payment link expired unpaid.
	EventOrderExpired = "order.expired"
	// Spec 0077: a deal of the sales pipeline was created, changed, moved, closed, reopened or
	// deleted. Deals are of no inbox.
	EventDealCreated      = "deal.created"
	EventDealUpdated      = "deal.updated"
	EventDealStageChanged = "deal.stage_changed"
	EventDealWon          = "deal.won"
	EventDealLost         = "deal.lost"
	EventDealReopened     = "deal.reopened"
	EventDealDeleted      = "deal.deleted"
	// EventTest is the event of the Probar button; no webhook subscribes to it.
	EventTest = "webhook.test"
)

// Events are the events a webhook can subscribe to, in the order the panel shows them.
var Events = []string{
	EventConversationCreated, EventConversationStatusChanged, EventConversationAssigned, EventMessageCreated,
	EventMessageUpdated, EventMessageDeleted, EventContactCreated, EventContactUpdated, EventCSATReceived,
	EventOrderSent, EventOrderPaid, EventOrderCancelled, EventOrderExpired,
	EventDealCreated, EventDealUpdated, EventDealStageChanged, EventDealWon, EventDealLost, EventDealReopened, EventDealDeleted,
}

// Version is the version of the body (spec 0043 §5.7).
const Version = "omni.v1"

// Limits of spec 0043 §5.2.
const (
	MaxWebhooks = 20
	MaxName     = 80
	MaxURL      = 2048
	MaxInboxes  = 50
	// Timeout bounds one try.
	Timeout = 10 * time.Second
	// PrevSecretFor is how long the previous secret keeps signing after a rotation (§5.8).
	PrevSecretFor = 24 * time.Hour
	// PauseAfter is how long deliveries may fail without a success before the webhook pauses.
	PauseAfter = 72 * time.Hour
	// Retention is how long deliveries are kept.
	Retention = 7 * 24 * time.Hour
	// MaxErrorLen bounds the short error of a try.
	MaxErrorLen = 200
)

// Retries are the waits before each retry (spec 0043 §4): six retries over about 21 hours.
var Retries = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour, 12 * time.Hour}

// NextAttempt is when the try after the n-th failed one (1-based) of a round goes, and false
// when none is left. A test delivery gets one try.
func NextAttempt(failed int, at time.Time, test bool) (time.Time, bool) {
	if test || failed < 1 || failed > len(Retries) {
		return time.Time{}, false
	}
	return at.Add(Retries[failed-1]), true
}

// Status of a webhook.
const (
	StatusActive = "active"
	StatusPaused = "paused"
)

// Status of a delivery.
const (
	DeliveryPending   = "pending"
	DeliveryDelivered = "delivered"
	DeliveryFailed    = "failed"
)

// Errors of the module.
var (
	ErrNotFound          = errors.New("webhooks: not found")
	ErrVersionConflict   = errors.New("webhooks: version conflict")
	ErrLimitReached      = errors.New("webhooks: limit reached")
	ErrPending           = errors.New("webhooks: delivery still pending")
	ErrJobTenantMismatch = errors.New("webhooks: job of another company")
)

// FieldError is a field of a webhook the backend refuses.
type FieldError struct {
	Field string
	Code  string
}

// ValidationError lists the refused fields.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string { return "webhooks: invalid webhook" }

// Webhook is a destination of a company.
type Webhook struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	Name         string
	URL          string
	Events       []string
	InboxIDs     []uuid.UUID
	Status       string
	PausedAt     *time.Time
	FailingSince *time.Time
	// RotatedUntil: the previous secret still signs until then.
	RotatedUntil *time.Time
	Version      int32
	CreatedBy    *uuid.UUID
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Hears says whether the webhook gets an event of inbox (uuid.Nil: an event of no inbox,
// like a contact's, which every webhook of the event gets).
func (w Webhook) Hears(event string, inbox uuid.UUID) bool {
	if w.Status != StatusActive || !slices.Contains(w.Events, event) {
		return false
	}
	return len(w.InboxIDs) == 0 || inbox == uuid.Nil || slices.Contains(w.InboxIDs, inbox)
}

// Delivery is one event sent to one webhook.
type Delivery struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	WebhookID      uuid.UUID
	Event          string
	Body           string
	Status         string
	Round          int32
	Attempts       int32
	LastStatusCode *int32
	LastDurationMs *int32
	LastError      *string
	NextAttemptAt  *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	DeliveredAt    *time.Time
}

// Input is what an administrator writes in the form.
type Input struct {
	Name     string
	URL      string
	Events   []string
	InboxIDs []uuid.UUID
}

// Normalize trims and orders the input and returns the fields the backend refuses.
// allowPrivate accepts addresses of a private network (local runs).
func (in Input) Normalize(allowPrivate bool) (Input, *ValidationError) {
	out := Input{Name: strings.TrimSpace(in.Name), URL: strings.TrimSpace(in.URL)}
	var errs []FieldError
	switch n := utf8.RuneCountInString(out.Name); {
	case n == 0:
		errs = append(errs, FieldError{"name", "required"})
	case n > MaxName:
		errs = append(errs, FieldError{"name", "too_long"})
	}
	if code := CheckURL(out.URL, allowPrivate); code != "" {
		errs = append(errs, FieldError{"url", code})
	}
	for _, e := range Events {
		if slices.Contains(in.Events, e) {
			out.Events = append(out.Events, e)
		}
	}
	for _, e := range in.Events {
		if !slices.Contains(Events, e) {
			errs = append(errs, FieldError{"events", "unknown"})
			break
		}
	}
	if len(out.Events) == 0 && len(in.Events) == 0 {
		errs = append(errs, FieldError{"events", "required"})
	}
	for _, id := range in.InboxIDs {
		if id != uuid.Nil && !slices.Contains(out.InboxIDs, id) {
			out.InboxIDs = append(out.InboxIDs, id)
		}
	}
	if len(out.InboxIDs) > MaxInboxes {
		errs = append(errs, FieldError{"inbox_ids", "too_many"})
	}
	if out.InboxIDs == nil {
		out.InboxIDs = []uuid.UUID{}
	}
	if len(errs) > 0 {
		return out, &ValidationError{Fields: errs}
	}
	return out, nil
}

// CheckURL returns why a destination is refused, or "": http or https with a host, no user
// or password, and no address of a private network unless allowPrivate. Names are checked
// again when sending, by the address they resolve to.
func CheckURL(raw string, allowPrivate bool) string {
	if raw == "" {
		return "required"
	}
	if len(raw) > MaxURL {
		return "too_long"
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Hostname() == "" {
		return "invalid"
	}
	if u.User != nil {
		return "invalid"
	}
	if allowPrivate {
		return ""
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".internal") ||
		strings.HasSuffix(host, ".local") {
		return "private_network"
	}
	if ip := net.ParseIP(host); ip != nil && Private(ip) {
		return "private_network"
	}
	return ""
}

// Private says whether ip is of a private, local or special network.
func Private(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
}

// SecretPurpose binds a sealed signing secret to its webhook (credcrypt.AAD).
const SecretPurpose = "webhook_secret"

// SecretPrefix starts every signing secret, so it is recognisable.
const SecretPrefix = "whsec_"

// NewSecret returns a new signing secret: the prefix and 32 random bytes in base64url.
func NewSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return SecretPrefix + base64.RawURLEncoding.EncodeToString(b), nil
}

// Sign returns the hex HMAC-SHA256 of "t.body" with secret.
func Sign(secret string, t int64, body string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(strconv.FormatInt(t, 10)))
	m.Write([]byte("."))
	m.Write([]byte(body))
	return hex.EncodeToString(m.Sum(nil))
}

// SignatureHeader is X-Omni-Signature: t=<unix>,v1=<sig> with one v1 per secret (the current
// first, then the previous one during a rotation).
func SignatureHeader(t time.Time, body string, secrets ...string) string {
	ts := t.Unix()
	parts := []string{"t=" + strconv.FormatInt(ts, 10)}
	for _, s := range secrets {
		if s != "" {
			parts = append(parts, "v1="+Sign(s, ts, body))
		}
	}
	return strings.Join(parts, ",")
}

// Verify checks a signature header against secret and a tolerance, as a receiver would.
func Verify(header, body, secret string, now time.Time, tolerance time.Duration) bool {
	var ts int64
	var sigs []string
	for _, p := range strings.Split(header, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(p), "=")
		if !ok {
			continue
		}
		switch k {
		case "t":
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return false
			}
			ts = n
		case "v1":
			sigs = append(sigs, v)
		}
	}
	if ts == 0 {
		return false
	}
	if d := now.Sub(time.Unix(ts, 0)); d > tolerance || d < -tolerance {
		return false
	}
	want := Sign(secret, ts, body)
	for _, s := range sigs {
		if hmac.Equal([]byte(s), []byte(want)) {
			return true
		}
	}
	return false
}

// ShortError cuts an error text to MaxErrorLen characters on one line.
func ShortError(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= MaxErrorLen {
		return s
	}
	r := []rune(s)
	return string(r[:MaxErrorLen])
}

// Delivered says whether an HTTP status counts as delivered (2xx).
func Delivered(code int) bool { return code >= 200 && code < 300 }
