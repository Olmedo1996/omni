package domain

import (
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Limits of a message with options (spec 0062 §5): what every channel can show.
const (
	MaxOptions           = 10
	MaxOptionTitle       = 20
	MaxOptionDescription = 72
	MaxListButton        = 20
	MaxOptionsBody       = 1024
	// MaxButtons is how many options without descriptions WhatsApp shows as buttons; more,
	// or one with a description, go as a list.
	MaxButtons = 3
	// TypedAnswerWindow is how long after sending the options a typed number or title
	// still counts as an answer.
	TypedAnswerWindow = 7 * 24 * time.Hour
)

var (
	// ErrOptionsWithFiles means options go with text alone, no files or quote (spec 0062 §5).
	ErrOptionsWithFiles = errors.New("conversations: options go with text alone")
	// ErrOptionsNotAllowed means a note, a template or an email reply cannot carry options.
	ErrOptionsNotAllowed = errors.New("conversations: this message cannot carry options")
)

// Option is one choice of a message with options; Key is its position ("1" to "10").
type Option struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}

// Options are the choices of an outgoing message and the one the contact chose last.
type Options struct {
	Items      []Option
	ListButton string
	ChosenKey  *string
	ChosenAt   *time.Time
}

// OptionInput is a choice as written, before it has a key.
type OptionInput struct {
	Title, Description string
}

// OptionsInput is what a person, a saved reply or a rule asks to send.
type OptionsInput struct {
	Items      []OptionInput
	ListButton string
}

// OptionsFieldError is one invalid field of the options, named like the API
// ("options.items", "options.items[2].title", "options.list_button").
type OptionsFieldError struct{ Field, Code string }

// OptionsValidationError lists what is wrong with the options.
type OptionsValidationError struct{ Fields []OptionsFieldError }

func (e *OptionsValidationError) Error() string { return "conversations: invalid options" }

// NewOptions validates and trims the options and gives each its key. Titles are unique
// regardless of case and accents, so a typed answer points at one.
func NewOptions(in OptionsInput) (Options, error) {
	var bad []OptionsFieldError
	if len(in.Items) == 0 || len(in.Items) > MaxOptions {
		return Options{}, &OptionsValidationError{Fields: []OptionsFieldError{{"options.items", "count"}}}
	}
	out := Options{Items: make([]Option, 0, len(in.Items)), ListButton: strings.TrimSpace(in.ListButton)}
	seen := map[string]bool{}
	for i, it := range in.Items {
		field := "options.items[" + strconv.Itoa(i) + "]"
		o := Option{Key: strconv.Itoa(i + 1), Title: strings.TrimSpace(it.Title), Description: strings.TrimSpace(it.Description)}
		if c := checkOptionLine(o.Title, MaxOptionTitle, true); c != "" {
			bad = append(bad, OptionsFieldError{field + ".title", c})
		} else if f := FoldOption(o.Title); seen[f] {
			bad = append(bad, OptionsFieldError{field + ".title", "duplicate"})
		} else {
			seen[f] = true
		}
		if c := checkOptionLine(o.Description, MaxOptionDescription, false); c != "" {
			bad = append(bad, OptionsFieldError{field + ".description", c})
		}
		out.Items = append(out.Items, o)
	}
	if c := checkOptionLine(out.ListButton, MaxListButton, false); c != "" {
		bad = append(bad, OptionsFieldError{"options.list_button", c})
	}
	if len(bad) > 0 {
		return Options{}, &OptionsValidationError{Fields: bad}
	}
	return out, nil
}

// ValidateOptionsBody checks the text that goes with options: 1 to MaxOptionsBody characters.
func ValidateOptionsBody(body string) error {
	if strings.TrimSpace(body) == "" || utf8.RuneCountInString(body) > MaxOptionsBody {
		return &OptionsValidationError{Fields: []OptionsFieldError{{"body", "too_long"}}}
	}
	return nil
}

func checkOptionLine(s string, limit int, required bool) string {
	switch {
	case s == "" && required:
		return "required"
	case utf8.RuneCountInString(s) > limit:
		return "too_long"
	case strings.IndexFunc(s, unicode.IsControl) >= 0:
		return "invalid"
	}
	return ""
}

// UseList reports whether WhatsApp shows the options as a list rather than buttons.
func (o Options) UseList() bool {
	if len(o.Items) > MaxButtons {
		return true
	}
	for _, it := range o.Items {
		if it.Description != "" {
			return true
		}
	}
	return false
}

// Get returns the option with the key.
func (o Options) Get(key string) (Option, bool) {
	for _, it := range o.Items {
		if it.Key == key {
			return it, true
		}
	}
	return Option{}, false
}

// Match finds the option a typed answer names: its number ("2", "2.", "2)") or its title,
// regardless of case and accents. ok is false for anything else.
func (o Options) Match(text string) (Option, bool) {
	t := strings.TrimSpace(text)
	if n := strings.TrimRight(t, ".)"); n != "" && len(n) <= 2 {
		if it, ok := o.Get(n); ok && strings.Trim(n, "0123456789") == "" {
			return it, true
		}
	}
	f := FoldOption(t)
	if f == "" {
		return Option{}, false
	}
	for _, it := range o.Items {
		if FoldOption(it.Title) == f {
			return it, true
		}
	}
	return Option{}, false
}

// Numbered is the text of the message with its options as a numbered list, for a channel
// without buttons (spec 0062 §4).
func (o Options) Numbered(body string) string {
	var b strings.Builder
	b.WriteString(strings.TrimRight(body, " \t\r\n"))
	b.WriteString("\n")
	for _, it := range o.Items {
		b.WriteString("\n")
		b.WriteString(it.Key)
		b.WriteString(". ")
		b.WriteString(it.Title)
		if it.Description != "" {
			b.WriteString(" (")
			b.WriteString(it.Description)
			b.WriteString(")")
		}
	}
	return b.String()
}

// FoldOption is a title as compared: lowercase, without accents and with single spaces.
func FoldOption(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, strings.ToLower(s))
	if err != nil {
		out = strings.ToLower(s)
	}
	return strings.Join(strings.Fields(out), " ")
}

// optionPayloadPrefix starts the data omni gives a provider for an option.
const optionPayloadPrefix = "o:"

// OptionPayload is the data a provider sends back when the contact picks the option: the
// message and the key, 41 bytes at most (Telegram takes 64).
func OptionPayload(message uuid.UUID, key string) string {
	return optionPayloadPrefix + message.String() + ":" + key
}

// ParseOptionPayload reads an OptionPayload. ok is false for anything else, such as the
// payload of a button omni did not send.
func ParseOptionPayload(s string) (message uuid.UUID, key string, ok bool) {
	rest, found := strings.CutPrefix(s, optionPayloadPrefix)
	if !found {
		return uuid.Nil, "", false
	}
	id, key, found := strings.Cut(rest, ":")
	if !found || key == "" || len(key) > 2 || strings.Trim(key, "0123456789") != "" {
		return uuid.Nil, "", false
	}
	message, err := uuid.Parse(id)
	if err != nil || len(id) != 36 {
		return uuid.Nil, "", false
	}
	return message, key, true
}

// ChosenOption is the option a message of the contact chose (spec 0062): its key and the
// title as it was sent.
type ChosenOption struct {
	Key, Title string
}
