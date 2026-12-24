// Package domain holds the rules of satisfaction surveys (spec 0042): when an inbox sends one,
// the token of its link, ratings and the report's figures. It is pure: no I/O.
package domain

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Errors of the module.
var (
	ErrNotFound          = errors.New("csat: not found")
	ErrClosed            = errors.New("csat: survey closed")
	ErrVersionConflict   = errors.New("csat: version conflict")
	ErrJobTenantMismatch = errors.New("csat: job tenant mismatch")
)

// FieldError is a field that did not pass validation, with its code.
type FieldError struct{ Field, Code string }

// ValidationError lists the fields that did not pass.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string { return "csat: validation failed" }

// Limits of spec 0042 §5.
const (
	MaxMessage    = 500
	MaxComment    = 1000
	MinWindowDays = 1
	MaxWindowDays = 90
	DefaultWindow = 7
	MaxTags       = 20
	MaxTag        = 50
	// MinGap: no second survey in a conversation within this time (§5.1).
	MinGap = 24 * time.Hour
	// PurgeAfter: surveys never answered are deleted after this (§8).
	PurgeAfter = 180 * 24 * time.Hour
)

// TagRule says which conversations of the inbox get a survey by their tags.
type TagRule string

// The tag rules.
const (
	TagsIgnored TagRule = "none"    // every conversation
	TagsAny     TagRule = "any"     // only with at least one of the tags
	TagsNoneOf  TagRule = "none_of" // only without any of the tags
)

// Settings is the survey of an inbox. Version is 0 for an inbox that never saved one.
type Settings struct {
	InboxID    uuid.UUID
	Enabled    bool
	Message    string
	WindowDays int
	TagRule    TagRule
	Tags       []string
	Version    int32
	UpdatedAt  time.Time
}

// DefaultSettings is the survey of an inbox that has none: off, with the default window.
func DefaultSettings(inbox uuid.UUID) Settings {
	return Settings{InboxID: inbox, WindowDays: DefaultWindow, TagRule: TagsIgnored, Tags: []string{}}
}

// Normalize trims the settings and checks them.
func (s Settings) Normalize() (Settings, error) {
	out := s
	out.Message = strings.TrimSpace(s.Message)
	var bad []FieldError
	if utf8.RuneCountInString(out.Message) > MaxMessage || hasControl(out.Message) {
		bad = append(bad, FieldError{"message", "too_long"})
	}
	if out.WindowDays == 0 {
		out.WindowDays = DefaultWindow
	}
	if out.WindowDays < MinWindowDays || out.WindowDays > MaxWindowDays {
		bad = append(bad, FieldError{"window_days", "out_of_range"})
	}
	if out.TagRule == "" {
		out.TagRule = TagsIgnored
	}
	switch out.TagRule {
	case TagsIgnored:
		out.Tags = []string{}
	case TagsAny, TagsNoneOf:
		tags := make([]string, 0, len(s.Tags))
		for _, t := range s.Tags {
			t = strings.ToLower(strings.TrimSpace(t))
			if t == "" || slices.Contains(tags, t) {
				continue
			}
			if utf8.RuneCountInString(t) > MaxTag {
				bad = append(bad, FieldError{"tags", "too_long"})
				break
			}
			tags = append(tags, t)
		}
		if len(tags) == 0 {
			bad = append(bad, FieldError{"tags", "required"})
		}
		if len(tags) > MaxTags {
			bad = append(bad, FieldError{"tags", "too_many"})
		}
		out.Tags = tags
	default:
		bad = append(bad, FieldError{"tag_rule", "invalid"})
	}
	if len(bad) > 0 {
		return Settings{}, &ValidationError{Fields: bad}
	}
	return out, nil
}

func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 && r != '\n' && r != '\t' })
}

// Resolution is what deciding a survey reads of the conversation that was resolved.
type Resolution struct {
	ConversationID uuid.UUID
	InboxID        uuid.UUID
	TeamID         *uuid.UUID
	AssigneeID     *uuid.UUID
	Resolved       bool
	CycleStartedAt *time.Time
	// CycleRepliedAt is the first reply of a person of the team in the cycle (spec 0033).
	CycleRepliedAt *time.Time
	Tags           []string
	// LastSurveyAt is when the conversation last got a survey, nil when never.
	LastSurveyAt *time.Time
}

// Reasons a resolved conversation gets no survey (the skipped metric).
const (
	SkipOff       = "off"
	SkipReopened  = "reopened"
	SkipNoReply   = "no_reply"
	SkipTags      = "tags"
	SkipRecent    = "recent"
	SkipNoCycle   = "no_cycle"
	SkipWindow    = "window_closed"
	SkipUndeliver = "undeliverable"
)

// Decide says whether the resolution gets a survey (§5.1), or why not.
func Decide(s Settings, r Resolution, now time.Time) (send bool, reason string) {
	switch {
	case !s.Enabled:
		return false, SkipOff
	case !r.Resolved:
		return false, SkipReopened
	case r.CycleStartedAt == nil:
		return false, SkipNoCycle
	case r.CycleRepliedAt == nil:
		return false, SkipNoReply
	case r.LastSurveyAt != nil && now.Sub(*r.LastSurveyAt) < MinGap:
		return false, SkipRecent
	}
	has := func() bool {
		for _, t := range r.Tags {
			if slices.Contains(s.Tags, strings.ToLower(t)) {
				return true
			}
		}
		return false
	}
	switch s.TagRule {
	case TagsAny:
		if !has() {
			return false, SkipTags
		}
	case TagsNoneOf:
		if has() {
			return false, SkipTags
		}
	}
	return true, ""
}

// tokenRandom is the random part of a survey token, after the company's 16 bytes.
const tokenRandom = 32

// Token is the parsed link token of a survey: its company and the hash kept in the database.
type Token struct {
	Tenant uuid.UUID
	Hash   []byte
}

// NewToken returns a new link token for a survey of tenant (§5.6): the company and 32 random
// bytes, base64url; only its SHA-256 is stored.
func NewToken(r io.Reader, tenant uuid.UUID) (string, Token, error) {
	b := make([]byte, 16+tokenRandom)
	copy(b, tenant[:])
	if _, err := io.ReadFull(r, b[16:]); err != nil {
		return "", Token{}, err
	}
	raw := base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(raw))
	return raw, Token{Tenant: tenant, Hash: h[:]}, nil
}

var errToken = errors.New("csat: malformed token")

// ParseToken reads the company and hash of a token without touching the database.
func ParseToken(raw string) (Token, error) {
	if len(raw) != 64 {
		return Token{}, errToken
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(b) != 16+tokenRandom {
		return Token{}, errToken
	}
	tenant, err := uuid.FromBytes(b[:16])
	if err != nil || tenant == uuid.Nil {
		return Token{}, errToken
	}
	h := sha256.Sum256([]byte(raw))
	return Token{Tenant: tenant, Hash: h[:]}, nil
}

// Survey is a survey sent for one cycle of a conversation.
type Survey struct {
	ID             uuid.UUID
	ConversationID uuid.UUID
	InboxID        uuid.UUID
	TeamID         *uuid.UUID
	AssigneeID     *uuid.UUID
	MessageID      *uuid.UUID
	SentAt         time.Time
	ExpiresAt      time.Time
	Response       *Response
}

// Open reports whether the survey still takes answers at now.
func (s Survey) Open(now time.Time) bool { return now.Before(s.ExpiresAt) }

// Response is the customer's answer.
type Response struct {
	Rating    int
	Comment   string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Answer is what a customer sends.
type Answer struct {
	Rating  int
	Comment string
}

// Normalize checks an answer (§5.4): a rating 1 to 5 and a comment of plain text.
func (a Answer) Normalize() (Answer, error) {
	out := Answer{Rating: a.Rating, Comment: strings.TrimSpace(a.Comment)}
	var bad []FieldError
	if out.Rating < 1 || out.Rating > 5 {
		bad = append(bad, FieldError{"rating", "out_of_range"})
	}
	if utf8.RuneCountInString(out.Comment) > MaxComment || hasControl(out.Comment) {
		bad = append(bad, FieldError{"comment", "too_long"})
	}
	if len(bad) > 0 {
		return Answer{}, &ValidationError{Fields: bad}
	}
	return out, nil
}

// Satisfied tells whether a rating counts as satisfied: 4 or 5 (§5.4).
func Satisfied(rating int) bool { return rating >= 4 }

// Figures are the report's numbers for a range (§9): surveys sent in it and their answers.
type Figures struct {
	Sent      int64
	Responses int64
	Satisfied int64
	// ByRating counts the responses of each rating: index 0 is rating 1.
	ByRating [5]int64
}

// Score is the share of satisfied responses, 0 to 100; nil without responses.
func (f Figures) Score() *float64 {
	if f.Responses == 0 {
		return nil
	}
	v := float64(f.Satisfied) * 100 / float64(f.Responses)
	return &v
}

// ResponseRate is the share of sent surveys that got an answer, 0 to 100; nil without surveys.
func (f Figures) ResponseRate() *float64 {
	if f.Sent == 0 {
		return nil
	}
	v := float64(f.Responses) * 100 / float64(f.Sent)
	return &v
}

// DefaultMessage is the text of a survey whose inbox set none, in the company's language.
func DefaultMessage(locale string) string {
	if strings.HasPrefix(locale, "en") {
		return "How did we do? Rate this conversation in a few seconds:"
	}
	return "¿Cómo te atendimos? Califica esta conversación en unos segundos:"
}
