package domain

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits of spec 0012.
const (
	MaxBodyLen            = 20000
	MaxClientMessageIDLen = 100
	MaxPageSize           = 100
)

// Direction of a message.
type Direction string

// The directions.
const (
	DirectionIncoming Direction = "incoming"
	DirectionOutgoing Direction = "outgoing"
)

// MessageKind says whether it is a message the contact sees or an internal note only agents see.
type MessageKind string

// The kinds.
const (
	KindMessage MessageKind = "message"
	KindNote    MessageKind = "note"
)

// Delivery is the state of an outgoing message at the provider.
type Delivery string

// The delivery states. None: notes and incoming messages. Unknown: the provider never
// confirmed (reserved for the reconciliation of later specs).
const (
	DeliveryNone      Delivery = "none"
	DeliveryPending   Delivery = "pending"
	DeliverySent      Delivery = "sent"
	DeliveryDelivered Delivery = "delivered"
	DeliveryRead      Delivery = "read"
	DeliveryFailed    Delivery = "failed"
	DeliveryUnknown   Delivery = "unknown"
)

// Rank orders the confirmed states; a state only moves to a higher rank (monotonic).
// Failed shares the rank of sent; CanAdvance says when it applies.
func (d Delivery) Rank() int {
	switch d {
	case DeliverySent, DeliveryFailed:
		return 1
	case DeliveryDelivered:
		return 2
	case DeliveryRead:
		return 3
	}
	return 0
}

// CanAdvance reports whether a message in state d may be moved to next by a provider report.
func (d Delivery) CanAdvance(next Delivery) bool {
	if next == DeliveryFailed {
		// A provider may report a failure after accepting the message (spec 0020 §5.4),
		// never after it was delivered or read.
		return d == DeliveryPending || d == DeliveryUnknown || d == DeliverySent
	}
	return d.Rank() < next.Rank()
}

// BodyFormat is how the body of a message is written (spec 0039, ADR-0048).
type BodyFormat string

// The body formats.
const (
	// FormatText is plain text: contacts, automations, the API and every older message.
	FormatText BodyFormat = "text"
	// FormatMarkdown is the limited Markdown of the composer, converted per channel on send.
	FormatMarkdown BodyFormat = "markdown"
)

// Valid reports whether f is a known format.
func (f BodyFormat) Valid() bool { return f == FormatText || f == FormatMarkdown }

// OrText is f, or FormatText when it is empty.
func (f BodyFormat) OrText() BodyFormat {
	if f == "" {
		return FormatText
	}
	return f
}

// Message is one entry of the conversation, ordered by Seq.
type Message struct {
	ID, ConversationID uuid.UUID
	Seq                int64
	Direction          Direction
	Kind               MessageKind
	Body               string
	// Format is how Body is written (spec 0039): FormatText or FormatMarkdown.
	Format     BodyFormat
	SenderType string // contact | user | system | automation
	SenderID   *uuid.UUID
	// SenderLabel is the name of the rule that sent it (spec 0031), nil otherwise.
	SenderLabel       *string
	ClientMessageID   *string
	ConnectionID      *uuid.UUID
	ProviderMessageID *string
	Delivery          Delivery
	FailureCode       *string
	// ContentType is what the message holds (ContentText unless a provider says otherwise).
	ContentType string
	// Template* are set on a message sent with a provider template; Body is the text
	// already filled in, TemplateVariables the values the provider needs to send it.
	TemplateName      *string
	TemplateLanguage  *string
	TemplateVariables map[string]string
	// Location is the place a contact shared (spec 0029 §5.12), nil otherwise.
	Location *Location
	// Attachments are its files, in order (filled by the reads that show messages).
	Attachments []Attachment
	// MentionIDs are the people a note mentions (spec 0030), nil otherwise.
	MentionIDs []uuid.UUID
	// Email is what a message of an email inbox carries beyond its text (spec 0035), nil
	// otherwise. Its HTML is read apart (MessageEmailHTML), never with a list.
	Email *MessageEmail
	// Reactions shown on the message (spec 0045), oldest first; filled by the reads that
	// show messages.
	Reactions []Reaction
	// What the provider says an outgoing message costs (last report wins).
	PricingCategory *string
	Billable        *bool
	// ReplyToID is the message this one quotes (spec 0055), nil when it quotes none or omni
	// does not have the quoted one; ReplyToProviderID is then the provider's id of it.
	ReplyToID         *uuid.UUID
	ReplyToProviderID *string
	// Redactions are the kinds of data omni hid before storing the text (spec 0066), never
	// the data: card, secret, ar_tax_id, ar_bank_account, br_tax_id, custom:<rule>, manual.
	Redactions []string
	// Quote is what the quote shows, filled by the reads that show messages; nil when the
	// message quotes nothing.
	Quote *Quote
	// EditVersion counts the edits (1: never edited); an edit names the one it read (spec
	// 0055 §6). EditedAt is when the text last changed.
	EditVersion int32
	EditedAt    *time.Time
	// DeletedAt is when the message was taken back: by the team (DeletedBy, nil once the
	// person was removed) or by the contact (DeletedByContact). Its text and files are gone.
	DeletedAt        *time.Time
	DeletedBy        *uuid.UUID
	DeletedByContact bool
	// Comment is the post side of a public comment (spec 0061), nil for any other message;
	// CommentReply is "public" or "private" on omni's answer to one, nil otherwise.
	Comment      *Comment
	CommentReply *string
	// Options are the choices of an outgoing message with options (spec 0062), filled by
	// the reads that show messages; ChosenOption is what a message of the contact chose.
	Options      *Options
	ChosenOption *ChosenOption
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Quote is the message a message quotes, as the quote shows it (spec 0055 §9).
type Quote struct {
	// ID is the quoted message; nil when omni does not have it (Available is false).
	ID          *uuid.UUID
	Available   bool
	SenderType  string
	SenderID    *uuid.UUID
	SenderLabel *string
	Direction   Direction
	ContentType string
	// Excerpt is the start of its text, at most QuoteExcerptLen characters.
	Excerpt string
}

// MaxProviderIDLen bounds a provider's message id (the messages column).
const MaxProviderIDLen = 255

// QuoteExcerptLen is how many characters of the quoted text a quote shows.
const QuoteExcerptLen = 140

// Excerpt cuts a quoted text to QuoteExcerptLen characters, on one line.
func Excerpt(body string) string {
	body = strings.Join(strings.Fields(body), " ")
	r := []rune(body)
	if len(r) <= QuoteExcerptLen {
		return body
	}
	return strings.TrimRightFunc(string(r[:QuoteExcerptLen-1]), unicode.IsSpace) + "…"
}

// ErrReplyToNotFound means the quoted message is not a message of the conversation, or a message
// to the contact quotes an internal note (spec 0055 §7).
var ErrReplyToNotFound = errors.New("conversations: the quoted message is not in the conversation")

// CanQuote reports whether a message of kind k may quote q: a note quotes anything of its
// conversation, a message to the contact never quotes a note (the contact never saw it).
func CanQuote(k MessageKind, q Message, conversation uuid.UUID) bool {
	if q.ConversationID != conversation {
		return false
	}
	return k == KindNote || q.Kind != KindNote
}

// Content types of a message (spec 0020). Only text is fully supported; the rest are shown
// as a card with the caption until the attachments spec.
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
	ContentTemplate    = "template"
	// Messenger and Instagram content (spec 0051 §5.3): a shared post (the body holds its
	// link), a mention in a story, an answer to a story, and a message the contact deleted.
	ContentShare        = "share"
	ContentStoryMention = "story_mention"
	ContentStoryReply   = "story_reply"
	ContentDeleted      = "deleted"
)

// EchoPrefix starts the metadata omni sends with a message to Meta ("omni:<message id>"), so
// the echo of it is known as omni's own (spec 0051 §5.4).
const EchoPrefix = "omni:"

// ValidIncomingContent reports whether t is a content type a contact can send ("" is text).
func ValidIncomingContent(t string) bool {
	switch t {
	case "", ContentText, ContentImage, ContentAudio, ContentVideo, ContentDocument, ContentSticker,
		ContentLocation, ContentContacts, ContentUnsupported, ContentShare, ContentStoryMention, ContentStoryReply,
		ContentComment:
		return true
	}
	return false
}

// MaxFailureCodeLen bounds a provider failure code.
const MaxFailureCodeLen = 64

// PermanentError is a permanent delivery failure with the provider's code (such as Meta's
// 131047). It is ErrPermanentDelivery for errors.Is.
type PermanentError struct{ Code string }

func (e *PermanentError) Error() string { return ErrPermanentDelivery.Error() + " (" + e.Code + ")" }

// Is makes a PermanentError match ErrPermanentDelivery.
func (e *PermanentError) Is(target error) bool { return target == ErrPermanentDelivery }

// Errors of messaging.
var (
	// ErrInvalidMessage: empty or too long body, bad kind or client id. Never says why with the content.
	ErrInvalidMessage = errors.New("conversations: invalid message")
	// ErrInvalidMention: a note mentions someone who cannot see the conversation, too many
	// people, or a message that is not a note mentions anyone (spec 0030).
	ErrInvalidMention = errors.New("conversations: invalid mention")
	// ErrConversationResolved: agents answer active conversations; reopen first.
	ErrConversationResolved = errors.New("conversations: the conversation is resolved")
	// ErrPermanentDelivery: the provider will never accept this message; do not retry.
	ErrPermanentDelivery = errors.New("conversations: permanent delivery failure")
	// ErrDeliveryUnknown: the provider may have taken the message but did not say so (a
	// timeout after sending). The message becomes unknown and is not retried on its own.
	ErrDeliveryUnknown = errors.New("conversations: delivery outcome unknown")
	// ErrAttachmentNotAvailable: a file given to a message is not a ready upload of this
	// person for this conversation, or is already tied to a message (spec 0029).
	ErrAttachmentNotAvailable = errors.New("conversations: attachment not available")
	// ErrAttachmentNotSupported: the channel cannot send one of the files (type or size).
	ErrAttachmentNotSupported = errors.New("conversations: attachment not supported by the channel")
	// ErrUnknownProviderMessage: a provider reported the state of a message omni has not
	// stored as sent (yet).
	ErrUnknownProviderMessage = errors.New("conversations: no message with that provider id")
)

// AttachmentNotSupportedError names the file the channel cannot send, so the composer can mark
// it. It matches ErrAttachmentNotSupported with errors.Is.
type AttachmentNotSupportedError struct{ ID uuid.UUID }

func (e *AttachmentNotSupportedError) Error() string { return ErrAttachmentNotSupported.Error() }

// Is lets errors.Is(err, ErrAttachmentNotSupported) match it.
func (e *AttachmentNotSupportedError) Is(target error) bool {
	return target == ErrAttachmentNotSupported
}

// Attachment is a file of a message as the API shows it (spec 0029).
type Attachment struct {
	ID                          uuid.UUID
	Kind, Filename, ContentType string
	Size                        int64
	Status, FailureReason       string
}

// Location is a shared place: coordinates in range, name and address optional (at most
// MaxLocationField characters each, empty when unknown).
type Location struct {
	Latitude, Longitude float64
	Name, Address       string
}

// MaxLocationField bounds the name and the address of a location (as the database does).
const MaxLocationField = 255

// MaxFiles is how many files one message may carry (spec 0029 §5.2).
const MaxFiles = 10

// HasMedia reports whether a message of the content type holds a file or a picture (spec 0031).
func HasMedia(contentType string) bool {
	switch contentType {
	case ContentImage, ContentAudio, ContentVideo, ContentDocument, ContentSticker:
		return true
	}
	return false
}

// FileContent is the content type a message takes from its first file: an archive is a document.
func FileContent(kind string) string {
	switch kind {
	case ContentImage, ContentAudio, ContentVideo:
		return kind
	}
	return ContentDocument
}

// MessagePreview is the line a conversation list shows for a message: its text, or what
// it holds when it carries only files or a place.
func MessagePreview(body, contentType string) string {
	if strings.TrimSpace(body) != "" || contentType == "" {
		return Preview(body)
	}
	return contentType
}

// ValidateContent checks the text of a message that may carry files: with files the text
// may be empty, never too long.
func ValidateContent(body string, files int) error {
	if files > MaxFiles {
		return ErrInvalidMessage
	}
	if files > 0 && strings.TrimSpace(body) == "" {
		if utf8.RuneCountInString(body) > MaxBodyLen {
			return ErrInvalidMessage
		}
		return nil
	}
	return ValidateBody(body)
}

// ValidateBody checks the text of a message or note.
func ValidateBody(body string) error {
	if strings.TrimSpace(body) == "" || utf8.RuneCountInString(body) > MaxBodyLen {
		return ErrInvalidMessage
	}
	return nil
}

// ValidateClientID checks the idempotency key chosen by the composer.
func ValidateClientID(s string) error {
	if s == "" || len(s) > MaxClientMessageIDLen {
		return ErrInvalidMessage
	}
	return nil
}

// MaxMentions is how many people one note may mention (spec 0030 §5.12).
const MaxMentions = 10

// Mentions returns the people of ids once each, without the author and without empty ids,
// in their order; nil when nobody is left.
func Mentions(ids []uuid.UUID, author uuid.UUID) []uuid.UUID {
	var out []uuid.UUID
	for _, id := range ids {
		if id == uuid.Nil || id == author || slices.Contains(out, id) {
			continue
		}
		out = append(out, id)
	}
	return out
}

// MessageEmail is the mail side of a message of an email inbox (spec 0035). For an incoming
// mail every value comes from the sender; for a reply it is what the agent chose.
type MessageEmail struct {
	Subject         string
	FromAddress     string
	FromName        string
	To, Cc, Bcc     []string
	HeaderMessageID string
	InReplyTo       string
	References      []string
	SentAt          *time.Time
	AutoReply       bool
	Bounce          bool
	QuotePrevious   bool
	// ListUnsubscribe and UnsubscribePage are the unsubscribe addresses of a campaign mail
	// (spec 0059 PR 2): the one-click one sent in List-Unsubscribe, and the page of its foot.
	ListUnsubscribe string
	UnsubscribePage string
	// HTML is the sanitized body, set only when stored or read on its own.
	HTML            string
	HasHTML         bool
	HasRemoteImages bool
}

// Limits of the mail side of a message (they match message_emails).
const (
	MaxEmailSubject    = 998
	MaxEmailRecipients = 50
	MaxEmailAddress    = 254
)

// ValidEmailAddress reports whether s looks like a single bare address (spec 0035 §7: CC
// and BCC an agent types).
func ValidEmailAddress(s string) bool {
	if s == "" || len(s) > MaxEmailAddress || strings.ContainsAny(s, " \t\r\n<>,;\"()") {
		return false
	}
	local, domainPart, ok := strings.Cut(s, "@")
	return ok && local != "" && strings.Contains(domainPart, ".") && !strings.HasPrefix(domainPart, ".") &&
		!strings.HasSuffix(domainPart, ".") && !strings.Contains(domainPart, "@")
}
