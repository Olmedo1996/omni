package domain

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// WindowState says whether free text can be sent now (spec 0020 §5.2).
type WindowState string

// The states of a reply window.
const (
	// WindowNone: the channel has no window; free text can always be sent.
	WindowNone WindowState = "none"
	// WindowOpen: the contact wrote recently; free text can be sent until ClosesAt.
	WindowOpen WindowState = "open"
	// WindowClosed: only an approved template can be sent.
	WindowClosed WindowState = "closed"
)

// ReplyWindow is the reply window of a conversation at a moment.
type ReplyWindow struct {
	State    WindowState
	ClosesAt *time.Time
	// HumanAgentClosesAt is set while a person (not a rule or the assistant) may still
	// answer with the human agent tag (spec 0051 §5.2); the window is then open for people.
	HumanAgentClosesAt *time.Time
}

// HumanAgentOnly reports whether only a person may answer now, with the human agent tag.
func (w ReplyWindow) HumanAgentOnly() bool {
	return w.State == WindowOpen && w.ClosesAt == nil && w.HumanAgentClosesAt != nil
}

// WithHumanAgent extends a window that the channel's own window closes with the human
// agent window, for people only. A window of none stays as it is.
func (w ReplyWindow) WithHumanAgent(window time.Duration, lastInbound *time.Time, now time.Time) ReplyWindow {
	if window <= 0 || w.State == WindowNone || lastInbound == nil {
		return w
	}
	closes := lastInbound.Add(window)
	if !now.Before(closes) {
		return w
	}
	w.HumanAgentClosesAt = &closes
	if w.State == WindowClosed {
		w.State = WindowOpen
	}
	return w
}

// WindowAt computes the reply window of a channel whose window lasts window, for a
// contact who last wrote at lastInbound (nil: never on this connection). The window is
// open while now is before lastInbound+window.
func WindowAt(window time.Duration, lastInbound *time.Time, now time.Time) ReplyWindow {
	if window <= 0 {
		return ReplyWindow{State: WindowNone}
	}
	if lastInbound == nil {
		return ReplyWindow{State: WindowClosed}
	}
	closes := lastInbound.Add(window)
	if !now.Before(closes) {
		return ReplyWindow{State: WindowClosed}
	}
	return ReplyWindow{State: WindowOpen, ClosesAt: &closes}
}

// Limits of a template sent from omni (spec 0020 §5.3). The provider checks the rest.
const (
	MaxTemplateVariables = 32
	MaxTemplateValueLen  = 1024
)

var (
	templateNameRe = regexp.MustCompile(`^[a-z0-9_]{1,512}$`)
	templateLangRe = regexp.MustCompile(`^[A-Za-z]{2,3}(_[A-Za-z0-9]{2,8})?$`)
	templateVarRe  = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)
)

// TemplateRequest is an approved template an agent wants to send.
type TemplateRequest struct {
	Name, Language string
	Variables      map[string]string
}

// Validate checks the shape before anybody asks the provider: a name or language no
// provider could have approved is ErrInvalidMessage; too many, unnamed, blank or too long
// values are ErrTemplateVariables.
func (t TemplateRequest) Validate() error {
	if !templateNameRe.MatchString(t.Name) || !templateLangRe.MatchString(t.Language) {
		return ErrInvalidMessage
	}
	if len(t.Variables) > MaxTemplateVariables {
		return ErrTemplateVariables
	}
	for k, v := range t.Variables {
		if !templateVarRe.MatchString(k) || strings.TrimSpace(v) == "" || utf8.RuneCountInString(v) > MaxTemplateValueLen {
			return ErrTemplateVariables
		}
	}
	return nil
}

// Errors of sending on a channel (spec 0020).
var (
	// ErrReplyWindowClosed: free text cannot be sent; only an approved template.
	ErrReplyWindowClosed = errors.New("conversations: the reply window is closed")
	// ErrTemplateNotFound: the account has no approved template with that name and language.
	ErrTemplateNotFound = errors.New("conversations: template not found")
	// ErrTemplateVariables: the values do not match the variables of the template.
	ErrTemplateVariables = errors.New("conversations: template variables do not match")
	// ErrCapabilityUnsupported: the channel of the conversation cannot do this.
	ErrCapabilityUnsupported = errors.New("conversations: the channel does not support this")
	// ErrProviderUnavailable: the provider could not be asked; try again.
	ErrProviderUnavailable = errors.New("conversations: the provider is unavailable")
	// ErrNotConnected: the inbox of the conversation is disconnected.
	ErrNotConnected = errors.New("conversations: the inbox is disconnected")
	// ErrCredentialsInvalid: the provider rejected the credentials of the channel.
	ErrCredentialsInvalid = errors.New("conversations: the channel credentials were rejected")
	// ErrEmailFieldsNotAllowed: CC, BCC or a subject were sent for a message that is not a
	// reply in an email inbox (spec 0035).
	ErrEmailFieldsNotAllowed = errors.New("conversations: email fields are only for replies in an email inbox")
)
