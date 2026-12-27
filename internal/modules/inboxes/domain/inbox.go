// Package domain holds the rules of inboxes that need no infrastructure: settings and
// their validation, the states and the errors (spec 0008).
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

// Limits of spec 0008 §5.
const (
	MaxNameLen           = 100
	MaxBusinessNameLen   = 100
	MaxReopenWindowDays  = 365
	DefaultReopenDays    = 7
	MaxInboxesPerTenant  = 100
	MaxMembersPerRequest = 100
)

// ReplyPolicy says who may answer a conversation of the inbox (ADR-0030).
type ReplyPolicy string

// The reply policies.
const (
	ReplyOpen         ReplyPolicy = "open"
	ReplyAssigneeOnly ReplyPolicy = "assignee_only"
)

// SenderNameStyle is how the agent's name shows in outgoing email (spec 0022).
type SenderNameStyle string

// The sender name styles.
const (
	StyleFriendly     SenderNameStyle = "friendly"
	StyleProfessional SenderNameStyle = "professional"
)

// Settings are the columns of an inbox that people edit.
type Settings struct {
	Name             string
	ReplyPolicy      ReplyPolicy
	ReopenWindowDays int // 0 = a message after resolving always opens a new conversation (ADR-0029)
	SenderNameStyle  SenderNameStyle
	BusinessName     *string
	// SilenceAlertHours: warn when no message arrives for this many hours (spec 0023);
	// nil means no silence alert.
	SilenceAlertHours *int
	// AutoAssign gives new conversations to the members automatically (spec 0027);
	// AutoAssignMax is how many active conversations of the inbox one person may get that
	// way (nil = no limit).
	AutoAssign    bool
	AutoAssignMax *int
	// IncomingFileKinds are the kinds of file the inbox takes from its customers (spec 0029
	// P9), in FileKinds order. Others are not downloaded.
	IncomingFileKinds []string
	// HumanAgentTag lets people answer a Messenger or Instagram customer up to 7 days after
	// their last message, with Meta's HUMAN_AGENT tag (spec 0051 §5.2).
	HumanAgentTag bool
	// CommentsEnabled brings the public comments of the posts into the conversations (spec 0061).
	CommentsEnabled bool
}

// FileKinds are the kinds of file an inbox can accept, in display order (spec 0029 §5.14).
var FileKinds = []string{"image", "audio", "video", "document", "archive"}

// DefaultIncomingFileKinds is what a new inbox accepts: all but archives.
func DefaultIncomingFileKinds() []string { return []string{"image", "audio", "video", "document"} }

// NormalizeFileKinds validates a list of kinds and returns it in FileKinds order without
// repeats; false when a value is not a kind.
func NormalizeFileKinds(in []string) ([]string, bool) {
	seen := map[string]bool{}
	for _, k := range in {
		if !slices.Contains(FileKinds, k) {
			return nil, false
		}
		seen[k] = true
	}
	out := make([]string, 0, len(seen))
	for _, k := range FileKinds {
		if seen[k] {
			out = append(out, k)
		}
	}
	return out, true
}

// MaxAutoAssignPerAgent is the highest limit per person of automatic assignment (spec 0027).
const MaxAutoAssignPerAgent = 100

// MaxSilenceAlertHours is the longest silence an inbox can be told to watch (7 days).
const MaxSilenceAlertHours = 168

// Inbox is an inbox of a company. The connection it listens on is in integrations.
type Inbox struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	ConnectionID uuid.UUID
	Settings
	Version     int32
	ArchivedAt  *time.Time
	MemberCount int
	CreatedAt   time.Time
}

// Archived reports whether the inbox was archived.
func (i Inbox) Archived() bool { return i.ArchivedAt != nil }

// Policy is what other modules need to know about an inbox when handling a conversation.
type Policy struct {
	ReplyPolicy      ReplyPolicy
	ReopenWindowDays int
}

// FieldError is one invalid field with a short code.
type FieldError struct{ Field, Code string }

// ValidationError lists invalid fields. It never carries the values.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Field + ": " + f.Code
	}
	return "inboxes: invalid fields (" + strings.Join(parts, ", ") + ")"
}

// NewSettings validates the settings of a new inbox. nil means "the default".
func NewSettings(name string, policy *ReplyPolicy, days *int, style *SenderNameStyle, business *string) (Settings, error) {
	// New inboxes assign automatically (spec 0027 §13); existing ones were left off.
	return Settings{ReplyPolicy: ReplyOpen, ReopenWindowDays: DefaultReopenDays, SenderNameStyle: StyleFriendly, AutoAssign: true,
		IncomingFileKinds: DefaultIncomingFileKinds()}.
		withValues(&name, policy, days, style, business)
}

// Patch is a partial update of settings: nil leaves a field as it is. An empty
// BusinessName clears it.
type Patch struct {
	Name             *string
	ReplyPolicy      *ReplyPolicy
	ReopenWindowDays *int
	SenderNameStyle  *SenderNameStyle
	BusinessName     *string
	// SilenceAlertHours: 0 turns the silence alert off, 1-168 sets it.
	SilenceAlertHours *int
	// Spec 0027. AutoAssignMax: 0 removes the limit, 1-100 sets it.
	AutoAssign    *bool
	AutoAssignMax *int
	// Spec 0029: the full list of accepted kinds (it may be empty).
	IncomingFileKinds *[]string
	// Spec 0051: only for a channel with a human agent window.
	HumanAgentTag *bool
	// Spec 0061: only for a channel that brings comments.
	CommentsEnabled *bool
}

// Apply returns s with p applied and the names of the fields that actually changed (for
// the security log: names only, never values). The result is validated as a whole.
func (s Settings) Apply(p Patch) (Settings, []string, error) {
	out, err := s.withValues(p.Name, p.ReplyPolicy, p.ReopenWindowDays, p.SenderNameStyle, p.BusinessName)
	if err != nil {
		return Settings{}, nil, err
	}
	if h := p.SilenceAlertHours; h != nil {
		switch {
		case *h == 0:
			out.SilenceAlertHours = nil
		case *h < 0 || *h > MaxSilenceAlertHours:
			return Settings{}, nil, &ValidationError{Fields: []FieldError{{"silence_alert_hours", "out_of_range"}}}
		default:
			v := *h
			out.SilenceAlertHours = &v
		}
	}
	if p.AutoAssign != nil {
		out.AutoAssign = *p.AutoAssign
	}
	if p.HumanAgentTag != nil {
		out.HumanAgentTag = *p.HumanAgentTag
	}
	if p.CommentsEnabled != nil {
		out.CommentsEnabled = *p.CommentsEnabled
	}
	if m := p.AutoAssignMax; m != nil {
		switch {
		case *m == 0:
			out.AutoAssignMax = nil
		case *m < 0 || *m > MaxAutoAssignPerAgent:
			return Settings{}, nil, &ValidationError{Fields: []FieldError{{"auto_assign_max_per_agent", "out_of_range"}}}
		default:
			v := *m
			out.AutoAssignMax = &v
		}
	}
	if p.IncomingFileKinds != nil {
		kinds, ok := NormalizeFileKinds(*p.IncomingFileKinds)
		if !ok {
			return Settings{}, nil, &ValidationError{Fields: []FieldError{{"incoming_file_kinds", "invalid"}}}
		}
		out.IncomingFileKinds = kinds
	}
	var changed []string
	if !slices.Equal(out.IncomingFileKinds, s.IncomingFileKinds) {
		changed = append(changed, "incoming_file_kinds")
	}
	if out.AutoAssign != s.AutoAssign {
		changed = append(changed, "auto_assign")
	}
	if out.HumanAgentTag != s.HumanAgentTag {
		changed = append(changed, "human_agent_tag")
	}
	if out.CommentsEnabled != s.CommentsEnabled {
		changed = append(changed, "comments_enabled")
	}
	if !sameInt(out.AutoAssignMax, s.AutoAssignMax) {
		changed = append(changed, "auto_assign_max_per_agent")
	}
	if out.Name != s.Name {
		changed = append(changed, "name")
	}
	if out.ReplyPolicy != s.ReplyPolicy {
		changed = append(changed, "reply_policy")
	}
	if out.ReopenWindowDays != s.ReopenWindowDays {
		changed = append(changed, "reopen_window_days")
	}
	if out.SenderNameStyle != s.SenderNameStyle {
		changed = append(changed, "sender_name_style")
	}
	if (out.BusinessName == nil) != (s.BusinessName == nil) || (out.BusinessName != nil && *out.BusinessName != *s.BusinessName) {
		changed = append(changed, "business_name")
	}
	if (out.SilenceAlertHours == nil) != (s.SilenceAlertHours == nil) || (out.SilenceAlertHours != nil && *out.SilenceAlertHours != *s.SilenceAlertHours) {
		changed = append(changed, "silence_alert_hours")
	}
	return out, changed, nil
}

func (s Settings) withValues(name *string, policy *ReplyPolicy, days *int, style *SenderNameStyle, business *string) (Settings, error) {
	var bad []FieldError
	if name != nil {
		n := strings.TrimSpace(*name)
		switch {
		case n == "":
			bad = append(bad, FieldError{"name", "required"})
		case utf8.RuneCountInString(n) > MaxNameLen:
			bad = append(bad, FieldError{"name", "too_long"})
		case strings.IndexFunc(n, unicode.IsControl) >= 0:
			bad = append(bad, FieldError{"name", "invalid"})
		default:
			s.Name = n
		}
	}
	if policy != nil {
		if *policy != ReplyOpen && *policy != ReplyAssigneeOnly {
			bad = append(bad, FieldError{"reply_policy", "invalid"})
		} else {
			s.ReplyPolicy = *policy
		}
	}
	if days != nil {
		if *days < 0 || *days > MaxReopenWindowDays {
			bad = append(bad, FieldError{"reopen_window_days", "out_of_range"})
		} else {
			s.ReopenWindowDays = *days
		}
	}
	if style != nil {
		if *style != StyleFriendly && *style != StyleProfessional {
			bad = append(bad, FieldError{"sender_name_style", "invalid"})
		} else {
			s.SenderNameStyle = *style
		}
	}
	if business != nil {
		b := strings.TrimSpace(*business)
		switch {
		case b == "":
			s.BusinessName = nil
		case utf8.RuneCountInString(b) > MaxBusinessNameLen:
			bad = append(bad, FieldError{"business_name", "too_long"})
		default:
			s.BusinessName = &b
		}
	}
	if len(bad) > 0 {
		return Settings{}, &ValidationError{Fields: bad}
	}
	return s, nil
}

// CheckMemberCount rejects a request that adds too many members at once.
func CheckMemberCount(n int) error {
	if n > MaxMembersPerRequest {
		return &ValidationError{Fields: []FieldError{{"user_ids", "too_many"}}}
	}
	return nil
}

// Errors of the inbox use cases. The HTTP adapter maps each to its code (spec 0008 §7).
var (
	ErrNotFound            = errors.New("inboxes: not found")
	ErrNameTaken           = errors.New("inboxes: the name is already used")
	ErrArchived            = errors.New("inboxes: the inbox is archived")
	ErrVersionConflict     = errors.New("inboxes: the inbox changed meanwhile")
	ErrInvalidMember       = errors.New("inboxes: a person is not a member of the company")
	ErrLimitReached        = errors.New("inboxes: the company has too many inboxes")
	ErrCredentialsRejected = errors.New("inboxes: the provider rejected the credentials")
	ErrProviderUnavailable = errors.New("inboxes: the provider is unavailable")
	// ErrPhoneNotInAccount: the number is not in the business account given (spec 0020).
	ErrPhoneNotInAccount = errors.New("inboxes: the phone number is not in the business account")
	// ErrMissingPermission: the token cannot do everything the channel needs (spec 0020).
	ErrMissingPermission = errors.New("inboxes: the credentials miss a permission")
	// Errors of a mailbox (spec 0035): which server refused, or could not be reached.
	ErrEmailIMAPLogin      = errors.New("inboxes: the IMAP server refused the login")
	ErrEmailSMTPLogin      = errors.New("inboxes: the SMTP server refused the login")
	ErrEmailUnreachable    = errors.New("inboxes: the mail server could not be reached")
	ErrEmailPrivateNetwork = errors.New("inboxes: the mail server is in a private network")
	ErrEmailInsecure       = errors.New("inboxes: the mail server needs an encrypted connection")
	ErrUnknownProvider     = errors.New("inboxes: unknown provider")
	ErrExternalIDInUse     = errors.New("inboxes: the account is already connected elsewhere")
	ErrAlreadyActive       = errors.New("inboxes: the connection is already active")
	ErrExternalIDMismatch  = errors.New("inboxes: the account is not the one of the inbox")
	// Spec 0020.
	ErrNotConnected          = errors.New("inboxes: the inbox is not connected")
	ErrCapabilityUnsupported = errors.New("inboxes: the channel does not support this")
	ErrCredentialsInvalid    = errors.New("inboxes: the provider rejected the credentials while sending")
	// Spec 0023.
	ErrStaleConnection = errors.New("inboxes: the connection changed meanwhile")
	// ErrNotOAuthInbox: reconnecting with a provider an inbox that is not a mailbox
	// connected with it (spec 0044).
	ErrNotOAuthInbox = errors.New("inboxes: the inbox is not a mailbox connected with that provider")
)

// CheckTooSoonError is a health check asked less than a minute after the previous one.
type CheckTooSoonError struct{ RetryAfter time.Duration }

func (e *CheckTooSoonError) Error() string { return "inboxes: health check asked too soon" }

// AlreadyConnectedError says the company already has the account in another inbox.
type AlreadyConnectedError struct{ InboxID uuid.UUID }

func (e *AlreadyConnectedError) Error() string { return "inboxes: the account is already connected" }

// RateLimitedError is returned when creating or reconnecting too often.
type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string { return "inboxes: rate limited" }

func sameInt(a, b *int) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
