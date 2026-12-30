// Package channels is the public API of the channels module (specs 0009, 0010): the
// normalised event every provider adapter produces, the webhook signature scheme, the
// receiver of webhooks (idempotent, durable) and the job that processes each event.
// Provider adapters live in sub-packages (channels/simulator) and only bootstrap imports
// them; the core never does (ADR-0007).
package channels

import "github.com/Olmedo1996/omni/internal/modules/channels/domain"

// Webhook signature scheme and its errors.
const (
	HeaderTimestamp = domain.HeaderTimestamp
	HeaderSignature = domain.HeaderSignature
)

// Errors of webhook verification.
var (
	ErrBadSignature   = domain.ErrBadSignature
	ErrBadTimestamp   = domain.ErrBadTimestamp
	ErrStaleTimestamp = domain.ErrStaleTimestamp
)

// Sign returns the value of HeaderSignature. See domain.Sign.
var Sign = domain.Sign

// Verify checks a signature, a timestamp and a body. See domain.Verify.
var Verify = domain.Verify

// NewLocation returns the place if its coordinates are in range, nil otherwise.
var NewLocation = domain.NewLocation

// OptionRef keeps the data of a picked option when it can be omni's (spec 0062).
var OptionRef = domain.OptionRef

// Files of customers (spec 0029).
type (
	// Download is a customer's file being read from a provider.
	Download = domain.Download
	// MediaTooLargeError means the provider says the file is over its limit.
	MediaTooLargeError = domain.MediaTooLargeError
	// OutboundFile is a file to send to a customer.
	OutboundFile = domain.OutboundFile
)

// Normalised inbound events.
type (
	// InboundEvent is the provider-neutral form of one webhook event.
	InboundEvent = domain.InboundEvent
	// InboundMedia is a file of an inbound message, still at the provider.
	InboundMedia = domain.InboundMedia
	// InboundLocation is a place a contact shared.
	InboundLocation = domain.InboundLocation
	// InboundComment is where a public comment was written (spec 0061).
	InboundComment = domain.InboundComment
	// InboundCall is a call event (spec 0069).
	InboundCall = domain.InboundCall
	// Kind is what happened at the provider.
	Kind = domain.Kind
)

// Kinds and delivery states.
const (
	KindMessage  = domain.KindMessage
	KindStatus   = domain.KindStatus
	KindEcho     = domain.KindEcho
	KindReaction = domain.KindReaction
	KindEdit     = domain.KindEdit
	KindCall     = domain.KindCall

	CallConnect   = domain.CallConnect
	CallTerminate = domain.CallTerminate
	CallStatus    = domain.CallStatus
	// CallPermission is the customer's answer to a request to call them.
	CallPermission = domain.CallPermission
	CallInbound    = domain.CallInbound
	CallOutbound   = domain.CallOutbound

	StatusSent      = domain.StatusSent
	StatusDelivered = domain.StatusDelivered
	StatusRead      = domain.StatusRead
	StatusFailed    = domain.StatusFailed

	MaxIDLen   = domain.MaxIDLen
	MaxCodeLen = domain.MaxCodeLen
	MaxMedia   = domain.MaxMedia

	MaxLocationField = domain.MaxLocationField
	MaxMediaRefLen   = domain.MaxMediaRefLen
	MaxPostURLLen    = domain.MaxPostURLLen

	ContentText        = domain.ContentText
	ContentImage       = domain.ContentImage
	ContentAudio       = domain.ContentAudio
	ContentVideo       = domain.ContentVideo
	ContentDocument    = domain.ContentDocument
	ContentSticker     = domain.ContentSticker
	ContentLocation    = domain.ContentLocation
	ContentContacts    = domain.ContentContacts
	ContentUnsupported = domain.ContentUnsupported

	ContentShare        = domain.ContentShare
	ContentStoryMention = domain.ContentStoryMention
	ContentStoryReply   = domain.ContentStoryReply
	ContentComment      = domain.ContentComment
	ContentDeleted      = domain.ContentDeleted
)

// ErrUnauthorized and ErrMalformed are what an Adapter returns for a webhook it refuses.
var (
	ErrUnauthorized = domain.ErrUnauthorized
	// ErrMediaGone means the provider has no such file.
	ErrMediaGone = domain.ErrMediaGone
	ErrMalformed = domain.ErrMalformed
)
