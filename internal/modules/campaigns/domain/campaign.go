// Package domain holds the rules of campaigns (spec 0059): their states, how a template's
// variables are filled from a contact, why a recipient is left out, and the opt-out and
// opt-in keywords. It knows no database or HTTP.
package domain

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
)

// Status is where a campaign stands.
type Status string

// The states of spec 0059 §5.4.
const (
	StatusDraft     Status = "draft"
	StatusScheduled Status = "scheduled"
	StatusRunning   Status = "running"
	StatusPaused    Status = "paused"
	StatusCompleted Status = "completed"
	StatusCancelled Status = "cancelled"
)

// Done reports whether the campaign can no longer send.
func (s Status) Done() bool { return s == StatusCompleted || s == StatusCancelled }

// ConsentMode says who of the audience receives it.
type ConsentMode string

// The consent modes: only those who accepted, or every one who did not unsubscribe.
const (
	ConsentGranted    ConsentMode = "granted"
	ConsentNotRevoked ConsentMode = "not_revoked"
)

// Channel is how a campaign reaches its contacts (spec 0059): an approved WhatsApp template,
// or a mail with a subject and a Markdown body (PR 2).
type Channel string

// The channels.
const (
	ChannelWhatsApp Channel = "whatsapp"
	ChannelEmail    Channel = "email"
)

// The states of a recipient.
const (
	RecipientPending = "pending"
	RecipientSending = "sending"
	RecipientSent    = "sent"
	RecipientFailed  = "failed"
	RecipientSkipped = "skipped"
)

// Why a recipient was left out or failed. Fixed values: the report names them.
const (
	ReasonNoConsent       = "no_consent"
	ReasonRevoked         = "revoked"
	ReasonNoPhone         = "no_phone"
	ReasonNoEmail         = "no_email"
	ReasonBlocked         = "blocked"
	ReasonGone            = "contact_gone"
	ReasonMissingVariable = "missing_variable"
	ReasonCancelled       = "cancelled"
	ReasonSendError       = "send_error"
)

// Why a campaign paused by itself.
const (
	PauseTooManyFailures = "too_many_failures"
	PauseInboxGone       = "inbox_gone"
)

// Limits of spec 0059.
const (
	MaxName         = 120
	MinRate         = 1
	MaxRate         = 600
	DefaultRate     = 60
	MaxVariables    = 10
	MaxVariableText = 1024
	MaxEmailSubject = 255
	MaxEmailBody    = 20000
	// FailuresToPause in a row pause a campaign.
	FailuresToPause = 10
	// ReplyWindow is how long after the send a message of the customer counts as a reply.
	ReplyWindow = 7 * 24 * time.Hour
	// SendingTimeout is how long a recipient may stay "sending" before it is marked failed:
	// its send job gave up.
	SendingTimeout = 15 * time.Minute
)

// The contact fields a variable can take.
const (
	FieldName      = "name"
	FieldFirstName = "first_name"
	FieldEmail     = "email"
	FieldPhone     = "phone"
	// FieldAttrPrefix names a custom attribute: "attr.<key>".
	FieldAttrPrefix = "attr."
)

// Variable fills one variable of the template: a fixed text or a field of the contact.
type Variable struct {
	Text  string `json:"text,omitempty"`
	Field string `json:"field,omitempty"`
}

// Campaign is a campaign as stored.
type Campaign struct {
	ID, TenantID   uuid.UUID
	Name           string
	InboxID        uuid.UUID
	Channel        Channel
	TemplateName   string
	TemplateLang   string
	EmailSubject   string
	EmailBody      string
	Variables      map[string]Variable
	AudienceFilter string
	AudienceViewID *uuid.UUID
	ConsentMode    ConsentMode
	RatePerMinute  int
	Status         Status
	ScheduledAt    *time.Time
	StartedAt      *time.Time
	FinishedAt     *time.Time
	NextBatchAt    *time.Time
	PauseReason    *string
	FailuresInRow  int
	CreatedBy      *uuid.UUID
	Version        int
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Errors of the domain.
var (
	ErrNotFound          = errors.New("campaigns: not found")
	ErrNotEditable       = errors.New("campaigns: only a draft can be changed")
	ErrInvalidTransition = errors.New("campaigns: not possible in this state")
	ErrVersionConflict   = errors.New("campaigns: version conflict")
	ErrJobTenantMismatch = errors.New("campaigns: job of another company")
)

// FieldError names a field and why it is wrong.
type FieldError struct{ Field, Code string }

// ValidationError lists the wrong fields.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string { return "campaigns: invalid campaign" }

var (
	templateNameRe = regexp.MustCompile(`^[a-z0-9_]{1,512}$`)
	templateLangRe = regexp.MustCompile(`^[a-z]{2,3}(_[A-Z]{2})?$`)
	variableKeyRe  = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)
	attrKeyRe      = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
)

// Draft is what a person writes of a campaign.
type Draft struct {
	Name           string
	InboxID        uuid.UUID
	Channel        Channel
	TemplateName   string
	TemplateLang   string
	EmailSubject   string
	EmailBody      string
	Variables      map[string]Variable
	AudienceFilter string
	AudienceViewID *uuid.UUID
	ConsentMode    ConsentMode
	RatePerMinute  int
}

// Normalize trims the draft and fills the defaults.
func (d Draft) Normalize() Draft {
	d.Name = strings.TrimSpace(d.Name)
	d.TemplateName = strings.TrimSpace(d.TemplateName)
	d.TemplateLang = strings.TrimSpace(d.TemplateLang)
	d.EmailSubject = strings.TrimSpace(d.EmailSubject)
	d.EmailBody = strings.TrimSpace(d.EmailBody)
	if d.Channel == "" {
		d.Channel = ChannelWhatsApp
	}
	if d.Channel == ChannelEmail {
		// A mail has no template, and its data goes in the text as {{field}} (spec 0059 PR 2).
		d.TemplateName, d.TemplateLang, d.Variables = "", "", nil
	} else {
		d.EmailSubject, d.EmailBody = "", ""
	}
	if d.ConsentMode == "" {
		d.ConsentMode = ConsentGranted
	}
	if d.RatePerMinute == 0 {
		d.RatePerMinute = DefaultRate
	}
	if strings.TrimSpace(d.AudienceFilter) == "" {
		d.AudienceFilter = `{"conditions":[]}`
	}
	if d.Variables == nil {
		d.Variables = map[string]Variable{}
	}
	return d
}

// Validate checks the shape of a draft; the audience filter is checked by its parser.
func (d Draft) Validate() error {
	var bad []FieldError
	if n := utf8.RuneCountInString(d.Name); n < 1 || n > MaxName {
		bad = append(bad, FieldError{"name", "invalid"})
	}
	if d.InboxID == uuid.Nil {
		bad = append(bad, FieldError{"inbox_id", "required"})
	}
	switch d.Channel {
	case ChannelWhatsApp:
		if !templateNameRe.MatchString(d.TemplateName) {
			bad = append(bad, FieldError{"template_name", "invalid"})
		}
		if !templateLangRe.MatchString(d.TemplateLang) {
			bad = append(bad, FieldError{"template_language", "invalid"})
		}
	case ChannelEmail:
		if n := utf8.RuneCountInString(d.EmailSubject); n < 1 || n > MaxEmailSubject || strings.ContainsAny(d.EmailSubject, "\r\n") {
			bad = append(bad, FieldError{"email_subject", "invalid"})
		} else if !placeholdersValid(d.EmailSubject) {
			bad = append(bad, FieldError{"email_subject", "unknown_field"})
		}
		if n := utf8.RuneCountInString(d.EmailBody); n < 1 || n > MaxEmailBody {
			bad = append(bad, FieldError{"email_body", "invalid"})
		} else if !placeholdersValid(d.EmailBody) {
			bad = append(bad, FieldError{"email_body", "unknown_field"})
		}
	default:
		bad = append(bad, FieldError{"channel", "invalid"})
	}
	if d.ConsentMode != ConsentGranted && d.ConsentMode != ConsentNotRevoked {
		bad = append(bad, FieldError{"consent_mode", "invalid"})
	}
	if d.RatePerMinute < MinRate || d.RatePerMinute > MaxRate {
		bad = append(bad, FieldError{"rate_per_minute", "invalid"})
	}
	if len(d.Variables) > MaxVariables {
		bad = append(bad, FieldError{"variables", "too_many"})
	}
	for k, v := range d.Variables {
		if !variableKeyRe.MatchString(k) || !v.valid() {
			bad = append(bad, FieldError{"variables." + k, "invalid"})
		}
	}
	if len(bad) > 0 {
		return &ValidationError{Fields: bad}
	}
	return nil
}

func (v Variable) valid() bool {
	switch {
	case v.Text != "" && v.Field != "":
		return false
	case v.Field != "":
		switch v.Field {
		case FieldName, FieldFirstName, FieldEmail, FieldPhone:
			return true
		}
		key, ok := strings.CutPrefix(v.Field, FieldAttrPrefix)
		return ok && attrKeyRe.MatchString(key)
	default:
		t := strings.TrimSpace(v.Text)
		return t != "" && utf8.RuneCountInString(t) <= MaxVariableText
	}
}

// Recipient is what filling a template needs of a contact.
type Recipient struct {
	Name, Email, Phone *string
	Attributes         map[string]any
}

// Fill returns the values of the template's variables for a contact, or the first field the
// contact lacks: a blank variable is never sent (Meta rejects it).
func Fill(vars map[string]Variable, r Recipient) (map[string]string, string) {
	out := make(map[string]string, len(vars))
	for k, v := range vars {
		if v.Field == "" {
			out[k] = strings.TrimSpace(v.Text)
			continue
		}
		val := field(v.Field, r)
		if val == "" {
			return nil, v.Field
		}
		out[k] = val
	}
	return out, ""
}

func field(f string, r Recipient) string {
	deref := func(s *string) string {
		if s == nil {
			return ""
		}
		return strings.TrimSpace(*s)
	}
	switch f {
	case FieldName:
		return deref(r.Name)
	case FieldFirstName:
		first, _, _ := strings.Cut(deref(r.Name), " ")
		return first
	case FieldEmail:
		return deref(r.Email)
	case FieldPhone:
		return deref(r.Phone)
	}
	key := strings.TrimPrefix(f, FieldAttrPrefix)
	switch v := r.Attributes[key].(type) {
	case string:
		return strings.TrimSpace(v)
	case nil:
		return ""
	case bool:
		if v {
			return "true"
		}
		return "false"
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

// LeftOut says why a contact of the audience does not receive the campaign; "" when it does.
// consent is the contact's: unknown, granted or revoked. reachable is whether the contact has
// a phone (WhatsApp) or an email address (email).
func LeftOut(ch Channel, mode ConsentMode, consent string, blocked, reachable bool) string {
	switch {
	case blocked:
		return ReasonBlocked
	case consent == "revoked":
		return ReasonRevoked
	case mode == ConsentGranted && consent != "granted":
		return ReasonNoConsent
	case !reachable && ch == ChannelEmail:
		return ReasonNoEmail
	case !reachable:
		return ReasonNoPhone
	}
	return ""
}

// placeholderRe is a field of the contact in the text of a mail: {{first_name}}, {{attr.plan}}.
var placeholderRe = regexp.MustCompile(`\{\{\s*([a-z][a-z0-9_.]*)\s*\}\}`)

func placeholdersValid(text string) bool {
	for _, m := range placeholderRe.FindAllStringSubmatch(text, -1) {
		if !(Variable{Field: m[1]}).valid() {
			return false
		}
	}
	return true
}

// Render puts the contact's data in the text of a mail, or returns the first field the contact
// lacks: like a template, a mail is never sent with a blank where a name should be.
func Render(text string, r Recipient) (string, string) {
	missing := ""
	out := placeholderRe.ReplaceAllStringFunc(text, func(m string) string {
		f := placeholderRe.FindStringSubmatch(m)[1]
		v := field(f, r)
		if v == "" && missing == "" {
			missing = f
		}
		return v
	})
	if missing != "" {
		return "", missing
	}
	return out, ""
}

// Reachable is whether the contact can receive the campaign by its channel.
func (c Campaign) Reachable(email, phone *string) bool {
	if c.Channel == ChannelEmail {
		return email != nil && strings.TrimSpace(*email) != ""
	}
	return phone != nil && strings.TrimSpace(*phone) != ""
}

// CanPause tells whether a campaign in this status can be paused (spec 0059 §5.4).
func (s Status) CanPause() bool { return s == StatusRunning || s == StatusScheduled }

// CanResume tells whether a campaign in this status can go on sending.
func (s Status) CanResume() bool { return s == StatusPaused }

// CanCancel tells whether a campaign in this status can be cancelled.
func (s Status) CanCancel() bool { return !s.Done() && s != StatusDraft }

// ClientID is the client message id of a campaign's message to a contact: a retry finds it.
func ClientID(campaign, contact uuid.UUID) string {
	return "campaign:" + campaign.String() + ":" + contact.String()
}

// Keywords are a company's opt-out and opt-in words and their replies.
type Keywords struct {
	OptOut, OptIn           []string
	OptOutReply, OptInReply string
	Version                 int
}

// Limits of the keywords.
const (
	MaxKeywords   = 20
	MaxKeywordLen = 32
	MaxReply      = 500
)

// DefaultKeywords are those of a company that never saved its own.
func DefaultKeywords() Keywords {
	return Keywords{OptOut: []string{"BAJA", "STOP", "CANCELAR", "UNSUBSCRIBE"}, OptIn: []string{"ALTA", "START"}}
}

// Normalize trims, upper-cases and drops repeated and empty words.
func (k Keywords) Normalize() Keywords {
	clean := func(ws []string) []string {
		seen := map[string]bool{}
		out := []string{}
		for _, w := range ws {
			n := NormalizeWord(w)
			if n == "" || seen[n] {
				continue
			}
			seen[n] = true
			out = append(out, n)
		}
		return out
	}
	k.OptOut, k.OptIn = clean(k.OptOut), clean(k.OptIn)
	k.OptOutReply, k.OptInReply = strings.TrimSpace(k.OptOutReply), strings.TrimSpace(k.OptInReply)
	return k
}

// Validate checks the limits; a word cannot be both an opt-out and an opt-in one.
func (k Keywords) Validate() error {
	var bad []FieldError
	check := func(name string, ws []string) {
		if len(ws) > MaxKeywords {
			bad = append(bad, FieldError{name, "too_many"})
		}
		for _, w := range ws {
			if utf8.RuneCountInString(w) > MaxKeywordLen {
				bad = append(bad, FieldError{name, "too_long"})
				return
			}
		}
	}
	check("opt_out_words", k.OptOut)
	check("opt_in_words", k.OptIn)
	for _, w := range k.OptOut {
		for _, x := range k.OptIn {
			if w == x {
				bad = append(bad, FieldError{"opt_in_words", "duplicate"})
			}
		}
	}
	if utf8.RuneCountInString(k.OptOutReply) > MaxReply {
		bad = append(bad, FieldError{"opt_out_reply", "too_long"})
	}
	if utf8.RuneCountInString(k.OptInReply) > MaxReply {
		bad = append(bad, FieldError{"opt_in_reply", "too_long"})
	}
	if len(bad) > 0 {
		return &ValidationError{Fields: bad}
	}
	return nil
}

// NormalizeWord upper-cases a word and drops accents, spaces at the ends and the
// punctuation around it: "¡Baja!" and "baja." are "BAJA".
func NormalizeWord(s string) string {
	d := norm.NFD.String(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range d {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(unicode.ToUpper(r))
	}
	return strings.TrimFunc(b.String(), func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSpace(r) })
}

// Match says what a whole message of the customer asks: "revoked" for an opt-out word,
// "granted" for an opt-in one, "" otherwise. Only the whole message counts, so "no quiero
// que me den de baja" unsubscribes nobody.
func (k Keywords) Match(body string) string {
	if utf8.RuneCountInString(body) > MaxKeywordLen+8 {
		return ""
	}
	w := NormalizeWord(body)
	if w == "" {
		return ""
	}
	for _, x := range k.OptOut {
		if x == w {
			return "revoked"
		}
	}
	for _, x := range k.OptIn {
		if x == w {
			return "granted"
		}
	}
	return ""
}

// Report are the numbers of a campaign (spec 0059 §5.7).
type Report struct {
	Total, Pending, Sending, Sent, Failed, Skipped int
	Delivered, Read, Replied                       int
	// Reasons counts the recipients left out or failed by reason.
	Reasons map[string]int
}

// UnsubscribeTokenLen is the length of an unsubscribe token: the company and 32 random bytes,
// base64url without padding.
const UnsubscribeTokenLen = 64

// ErrBadToken is a malformed unsubscribe token.
var ErrBadToken = errors.New("campaigns: malformed unsubscribe token")

// NewUnsubscribeToken makes the token of one recipient's unsubscribe link. It carries the
// company, so the link opens the right company's transaction before anything is read.
func NewUnsubscribeToken(r io.Reader, tenant uuid.UUID) (string, error) {
	b := make([]byte, 16+32)
	copy(b, tenant[:])
	if _, err := io.ReadFull(r, b[16:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// TokenTenant reads the company of an unsubscribe token without touching the database.
func TokenTenant(raw string) (uuid.UUID, error) {
	if len(raw) != UnsubscribeTokenLen {
		return uuid.Nil, ErrBadToken
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(b) != 48 {
		return uuid.Nil, ErrBadToken
	}
	t, err := uuid.FromBytes(b[:16])
	if err != nil || t == uuid.Nil {
		return uuid.Nil, ErrBadToken
	}
	return t, nil
}
