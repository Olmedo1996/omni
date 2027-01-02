// Package domain holds what channels needs no infrastructure for: the normalised inbound
// event and the webhook signature scheme (specs 0009 and 0010).
package domain

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"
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
	KindReaction Kind = "reaction" // the contact reacted to MessageID with Text (spec 0045; "" removes)
	KindEdit     Kind = "edit"     // the contact changed the text of MessageID to Text (spec 0055)
	KindCall     Kind = "call"     // a voice call started, changed or ended (spec 0069); Call says what
)

// Delivery states a provider can report. Monotonic order is decided in spec 0012.
const (
	StatusSent      = "sent"
	StatusDelivered = "delivered"
	StatusRead      = "read"
	StatusFailed    = "failed"
)

// MaxReactionBytes bounds the emoji of a reaction; conversations checks it is one.
const MaxReactionBytes = 32

// MaxIDLen bounds provider ids (they end up in unique indexes).
const MaxIDLen = 255

// InboundEvent is the provider-neutral form of one webhook event. EventID identifies the
// delivery (webhook_receipts, spec 0010); MessageID identifies the message at the provider
// (messages unique key). Both are chosen by the provider and are untrusted text.
type InboundEvent struct {
	EventID     string `json:"event_id"`
	Kind        Kind   `json:"kind"`
	ContactRef  string `json:"contact_ref"` // stable id of the contact at the provider (identity)
	ContactName string `json:"contact_name,omitempty"`
	// ContactPhone is the contact's phone when the provider gives it (E.164, "+" first). It
	// is a hint to find a contact created by hand and the phone of a new one, never the
	// identity: ContactRef is.
	ContactPhone string `json:"contact_phone,omitempty"`
	MessageID    string `json:"message_id,omitempty"`
	Text         string `json:"text,omitempty"`
	Status       string `json:"status,omitempty"` // KindStatus only
	// UpTo, with KindStatus and no MessageID, says the contact got or read everything the
	// account sent them up to OccurredAt (Messenger's watermark, spec 0081).
	UpTo       bool      `json:"up_to,omitempty"`
	OccurredAt time.Time `json:"occurred_at"`
	// AccountRef is the provider account the event was addressed to (a WhatsApp
	// phone_number_id). When set and different from the connection's external id, the
	// receiver drops the event: the tenant comes from the URL token, never from the body.
	AccountRef string `json:"account_ref,omitempty"`
	// ContentType is what the contact sent (ContentText when empty); Text then holds the
	// caption or a short description (file name, place) of the content.
	ContentType string `json:"content_type,omitempty"`
	// FailureCode is the provider's error code of a failed delivery (KindStatus only).
	FailureCode string `json:"failure_code,omitempty"`
	// Pricing of a delivery state as the provider reports it (KindStatus only).
	PricingCategory string `json:"pricing_category,omitempty"`
	Billable        *bool  `json:"billable,omitempty"`
	// Media are the files of the message, still at the provider (spec 0029); omni
	// downloads them later, outside the webhook.
	Media []InboundMedia `json:"media,omitempty"`
	// Location is the place of a ContentLocation message, when its coordinates are valid.
	Location *InboundLocation `json:"location,omitempty"`
	// Email is what a mail carries beyond its text (spec 0035), nil for other channels.
	Email *InboundEmail `json:"email,omitempty"`
	// EchoOf is the id of the omni message an echo says it is (KindEcho only), from the
	// metadata omni sent with it; untrusted text, only ever compared.
	EchoOf string `json:"echo_of,omitempty"`
	// ReplyTo is the provider's id of the message the contact quoted (spec 0055), untrusted
	// text: conversations looks it up within the connection.
	ReplyTo string `json:"reply_to,omitempty"`
	// Comment is the post a ContentComment message was written on (spec 0061), also set on
	// the edit or deletion of a comment so an inbox without comments ignores them; nil for a
	// direct message. A comment does not open the reply window of direct messages.
	Comment *InboundComment `json:"comment,omitempty"`
	// OptionRef is the data of the option the contact picked (spec 0062), as omni gave it
	// to the provider; untrusted text, conversations looks it up within the conversation.
	OptionRef string `json:"option_ref,omitempty"`
	// Redacted are the kinds of sensitive data omni hid in Text and Email before storing the
	// receipt (spec 0066), never the data.
	Redacted []string `json:"redacted,omitempty"`
	// Call is what a KindCall event says (spec 0069), nil for any other kind.
	Call *InboundCall `json:"call,omitempty"`
}

// The things that happen to a call (spec 0069).
const (
	CallConnect   = "connect"   // the call starts: an offer (inbound) or the answer to omni's offer (outbound)
	CallTerminate = "terminate" // the call ended
	CallStatus    = "status"    // the state of a call omni started changed (ringing, accepted, rejected)
	// CallPermission is the customer's answer to omni's request to call them (accept or
	// reject); CallID is the id of the answer's message.
	CallPermission = "permission"
)

// Who started a call.
const (
	CallInbound  = "inbound"
	CallOutbound = "outbound"
)

// MaxSDPLen bounds the session description of a call.
const MaxSDPLen = 32 << 10

// InboundCall is a call event (spec 0069). Every value comes from the provider's signed
// webhook and is untrusted text. CallID is the provider's id of the call.
type InboundCall struct {
	CallID    string `json:"call_id"`
	Event     string `json:"event"`
	Direction string `json:"direction"`
	// SDP is the offer of an inbound connect, or the answer of an outbound one.
	SDP string `json:"sdp,omitempty"`
	// Status is the provider's state: COMPLETED or FAILED at terminate, RINGING, ACCEPTED or
	// REJECTED for a status.
	Status string `json:"status,omitempty"`
	// Duration, StartedAt and EndedAt come at terminate when the call was answered.
	Duration  int        `json:"duration,omitempty"`
	StartedAt *time.Time `json:"started_at,omitempty"`
	EndedAt   *time.Time `json:"ended_at,omitempty"`
	// ErrorCode is the provider's code of a failed call.
	ErrorCode string `json:"error_code,omitempty"`
	// Permanent and ExpiresAt come with a permission the customer gave: for good, or until when.
	Permanent bool       `json:"permanent,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

func (c *InboundCall) validate() error {
	switch {
	case c.CallID == "" || len(c.CallID) > MaxIDLen:
		return fmt.Errorf("channels: invalid event: call_id")
	case c.Event != CallConnect && c.Event != CallTerminate && c.Event != CallStatus && c.Event != CallPermission:
		return fmt.Errorf("channels: invalid event: call event")
	case c.Direction != CallInbound && c.Direction != CallOutbound:
		return fmt.Errorf("channels: invalid event: call direction")
	case len(c.SDP) > MaxSDPLen || len(c.Status) > MaxCodeLen || len(c.ErrorCode) > MaxCodeLen || c.Duration < 0 || c.Duration > 86400:
		return fmt.Errorf("channels: invalid event: call details")
	case c.Event == CallConnect && c.SDP == "":
		return fmt.Errorf("channels: invalid event: call sdp")
	case c.Event == CallPermission && c.Status != "accept" && c.Status != "reject":
		return fmt.Errorf("channels: invalid event: call permission")
	}
	return nil
}

// MaxOptionRefLen is the longest option data an InboundEvent keeps (omni's take 41 bytes).
const MaxOptionRefLen = 64

// OptionRef keeps s as the data of a picked option when it can be omni's; "" otherwise.
func OptionRef(s string) string {
	if len(s) > MaxOptionRefLen {
		return ""
	}
	return s
}

// InboundComment is where a public comment was written (spec 0061). Every value comes
// from the provider's signed webhook and is untrusted text.
type InboundComment struct {
	// PostRef is the provider's id of the post or media.
	PostRef string `json:"post_ref"`
	// PostURL is the link to the post, when the provider gives one (https only).
	PostURL string `json:"post_url,omitempty"`
	// ParentRef is the comment this one answers, empty for a comment on the post itself.
	ParentRef string `json:"parent_ref,omitempty"`
}

// MaxPostURLLen is the longest post link an InboundComment keeps.
const MaxPostURLLen = 1024

// InboundEmail is the part of an email omni keeps besides its text and files. Every value
// comes from the sender and is untrusted; HTML is already sanitized.
type InboundEmail struct {
	Subject         string     `json:"subject,omitempty"`
	From            string     `json:"from"`
	FromName        string     `json:"from_name,omitempty"`
	To              []string   `json:"to,omitempty"`
	Cc              []string   `json:"cc,omitempty"`
	HeaderMessageID string     `json:"header_message_id,omitempty"`
	InReplyTo       string     `json:"in_reply_to,omitempty"`
	References      []string   `json:"references,omitempty"`
	SentAt          *time.Time `json:"sent_at,omitempty"`
	AutoReply       bool       `json:"auto_reply,omitempty"`
	Bounce          bool       `json:"bounce,omitempty"`
	HTML            string     `json:"html,omitempty"`
	HasRemoteImages bool       `json:"has_remote_images,omitempty"`
}

// Limits of an InboundEmail (they match message_emails).
const (
	MaxEmailHeader     = 998
	MaxEmailRecipients = 50
	MaxEmailReferences = 100
	MaxEmailHTML       = 1 << 20
)

func (e *InboundEmail) validate() error {
	switch {
	case len([]rune(e.Subject)) > MaxEmailHeader || len(e.From) > 320 || len([]rune(e.FromName)) > 255:
		return fmt.Errorf("channels: invalid event: email header")
	case len(e.To) > MaxEmailRecipients || len(e.Cc) > MaxEmailRecipients || len(e.References) > MaxEmailReferences:
		return fmt.Errorf("channels: invalid event: email recipients")
	case len(e.HeaderMessageID) > MaxEmailHeader || len(e.InReplyTo) > MaxEmailHeader || len(e.HTML) > MaxEmailHTML:
		return fmt.Errorf("channels: invalid event: email size")
	}
	return nil
}

// InboundMedia is a file of an inbound message, as the provider describes it.
type InboundMedia struct {
	// Ref is the provider's id of the file (Meta media id, Telegram file_id).
	Ref      string `json:"ref"`
	Filename string `json:"filename,omitempty"`
	MimeType string `json:"mime_type,omitempty"`
	Size     int64  `json:"size,omitempty"`
	// Class is the provider's own class: image, audio, voice, video, document, sticker or
	// animation.
	Class string `json:"class,omitempty"`
}

// InboundLocation is a place a contact shared.
type InboundLocation struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Name      string  `json:"name,omitempty"`
	Address   string  `json:"address,omitempty"`
}

// Limits of the media and location of an event.
const (
	MaxMedia         = 10
	MaxMediaRefLen   = 1024
	MaxMediaNameLen  = 1024
	MaxLocationField = 255
)

// NewLocation returns the place if its coordinates are in range (spec 0029 §4); name and
// address are trimmed and cut to MaxLocationField characters. Out of range is nil: the
// message keeps its text without a map.
func NewLocation(lat, lng float64, name, address string) *InboundLocation {
	if math.IsNaN(lat) || math.IsNaN(lng) || lat < -90 || lat > 90 || lng < -180 || lng > 180 {
		return nil
	}
	return &InboundLocation{Latitude: lat, Longitude: lng, Name: cut(name, MaxLocationField), Address: cut(address, MaxLocationField)}
}

func cut(s string, n int) string {
	s = strings.TrimSpace(strings.ToValidUTF8(s, ""))
	if utf8.RuneCountInString(s) > n {
		s = strings.TrimSpace(string([]rune(s)[:n]))
	}
	return s
}

// Content types of an inbound message. Only text is fully supported; the rest are shown as
// a card with the caption until the attachments spec downloads them.
const (
	ContentText        = "text"
	ContentImage       = "image"
	ContentAudio       = "audio"
	ContentVideo       = "video"
	ContentDocument    = "document"
	ContentSticker     = "sticker"
	ContentLocation    = "location"
	ContentContacts    = "contacts"
	ContentUnsupported = "unsupported"
	// Messenger and Instagram (spec 0051): a shared post, a mention or an answer to a story,
	// and a message the contact deleted (MessageID is the deleted one).
	ContentShare        = "share"
	ContentStoryMention = "story_mention"
	ContentStoryReply   = "story_reply"
	ContentDeleted      = "deleted"
	// ContentComment is a public comment on a post (spec 0061): Comment says which.
	ContentComment = "comment"
)

// ValidContentType reports whether t is a content type of an inbound message ("" is text).
func ValidContentType(t string) bool {
	switch t {
	case "", ContentText, ContentImage, ContentAudio, ContentVideo, ContentDocument, ContentSticker,
		ContentLocation, ContentContacts, ContentUnsupported, ContentShare, ContentStoryMention, ContentStoryReply, ContentDeleted, ContentComment:
		return true
	}
	return false
}

// MaxCodeLen bounds provider codes and pricing categories.
const MaxCodeLen = 64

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
	case len(e.AccountRef) > MaxIDLen || len(e.ContactPhone) > 32:
		return bad("account_ref")
	case !ValidContentType(e.ContentType):
		return bad("content_type")
	case len(e.FailureCode) > MaxCodeLen || len(e.PricingCategory) > MaxCodeLen:
		return bad("status details")
	case len(e.EchoOf) > MaxIDLen:
		return bad("echo_of")
	case len(e.ReplyTo) > MaxIDLen:
		return bad("reply_to")
	case len(e.OptionRef) > MaxOptionRefLen:
		return bad("option_ref")
	case len(e.Media) > MaxMedia:
		return bad("media")
	case e.Location != nil && NewLocation(e.Location.Latitude, e.Location.Longitude, "", "") == nil:
		return bad("location")
	}
	if e.Email != nil {
		if err := e.Email.validate(); err != nil {
			return err
		}
	}
	if c := e.Comment; c != nil {
		if c.PostRef == "" || len(c.PostRef) > MaxIDLen || len(c.ParentRef) > MaxIDLen || len(c.PostURL) > MaxPostURLLen ||
			(c.PostURL != "" && !strings.HasPrefix(c.PostURL, "https://")) {
			return bad("comment")
		}
	} else if e.ContentType == ContentComment {
		return bad("comment")
	}
	for _, m := range e.Media {
		if m.Ref == "" || len(m.Ref) > MaxMediaRefLen || len(m.Filename) > MaxMediaNameLen || len(m.MimeType) > MaxCodeLen ||
			len(m.Class) > MaxCodeLen || m.Size < 0 {
			return bad("media")
		}
	}
	switch e.Kind {
	case KindMessage, KindEcho, KindEdit:
		if e.MessageID == "" {
			return bad("message_id")
		}
	case KindStatus:
		if e.UpTo {
			if e.MessageID != "" || (e.Status != StatusDelivered && e.Status != StatusRead) {
				return bad("up_to")
			}
			return nil
		}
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
		if len(e.Text) > MaxReactionBytes {
			return bad("text")
		}
	case KindCall:
		if e.Call == nil {
			return bad("call")
		}
		return e.Call.validate()
	default:
		return bad("kind")
	}
	return nil
}
