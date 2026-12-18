// Package domain holds the rules of the web widget (spec 0028) that need no
// infrastructure: its settings, the sites it may run on, the verified identity of a visitor
// and the tokens a browser holds.
package domain

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// FieldMode says whether a field of the form before the chat is shown and required.
type FieldMode string

// Modes of a field of the form before the chat.
const (
	FieldOff      FieldMode = "off"
	FieldOptional FieldMode = "optional"
	FieldRequired FieldMode = "required"
)

// Values of the settings.
const (
	ReplyFewMinutes = "few_minutes"
	ReplyFewHours   = "few_hours"
	ReplyOneDay     = "one_day"
	PositionRight   = "right"
	PositionLeft    = "left"
	DefaultColor    = "#1f93ff"
	// MaxDomains bounds the list of sites (the CHECK of webchat_widgets).
	MaxDomains = 50
	// MaxText is the most characters a visitor may send in one message (spec 0028 §5).
	MaxText = 4000
)

// Settings are the look and rules of a widget (W1, W2, W3, W4, W6).
type Settings struct {
	Color           string
	WelcomeTitle    string
	WelcomeTagline  string
	ReplyTime       string
	Position        string
	Locale          string
	PrechatEnabled  bool
	PrechatMessage  string
	PrechatName     FieldMode
	PrechatEmail    FieldMode
	PrechatPhone    FieldMode
	EmailCollect    bool
	EndConversation bool
	AllowedDomains  []string
	HMACRequired    bool
	// AllowAttachments lets visitors attach files (spec 0029 §3).
	AllowAttachments bool
	// Version grows with every change (ADR-0022); 0 means the widget keeps the defaults.
	Version int
}

// DefaultSettings are the settings of a widget nobody changed yet (the defaults of the
// table, so a missing row and a new row look the same).
func DefaultSettings() Settings {
	return Settings{
		Color: DefaultColor, ReplyTime: ReplyFewMinutes, Position: PositionRight, Locale: "es",
		PrechatName: FieldOptional, PrechatEmail: FieldRequired, PrechatPhone: FieldOff,
		EmailCollect: true, EndConversation: true, AllowedDomains: []string{}, AllowAttachments: true,
	}
}

var color = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// Normalize trims and lower-cases what needs it and checks every field, returning all the
// invalid ones at once.
func (s Settings) Normalize() (Settings, error) {
	var bad []FieldError
	s.Color = strings.ToLower(strings.TrimSpace(s.Color))
	if !color.MatchString(s.Color) {
		bad = append(bad, FieldError{Field: "color", Code: CodeInvalid})
	}
	s.WelcomeTitle = strings.TrimSpace(s.WelcomeTitle)
	bad = appendText(bad, "welcome_title", s.WelcomeTitle, 80)
	s.WelcomeTagline = strings.TrimSpace(s.WelcomeTagline)
	bad = appendText(bad, "welcome_tagline", s.WelcomeTagline, 240)
	s.PrechatMessage = strings.TrimSpace(s.PrechatMessage)
	bad = appendText(bad, "prechat_message", s.PrechatMessage, 240)
	switch s.ReplyTime {
	case ReplyFewMinutes, ReplyFewHours, ReplyOneDay:
	default:
		bad = append(bad, FieldError{Field: "reply_time", Code: CodeInvalid})
	}
	switch s.Position {
	case PositionRight, PositionLeft:
	default:
		bad = append(bad, FieldError{Field: "position", Code: CodeInvalid})
	}
	switch s.Locale {
	case "es", "en":
	default:
		bad = append(bad, FieldError{Field: "locale", Code: CodeInvalid})
	}
	for _, f := range []struct {
		name string
		mode FieldMode
	}{{"prechat_name", s.PrechatName}, {"prechat_email", s.PrechatEmail}, {"prechat_phone", s.PrechatPhone}} {
		switch f.mode {
		case FieldOff, FieldOptional, FieldRequired:
		default:
			bad = append(bad, FieldError{Field: f.name, Code: CodeInvalid})
		}
	}
	domains, err := NormalizeDomains(s.AllowedDomains)
	if err != nil {
		bad = append(bad, FieldError{Field: "allowed_domains", Code: CodeInvalid})
	}
	s.AllowedDomains = domains
	if len(bad) > 0 {
		return Settings{}, &ValidationError{Fields: bad}
	}
	return s, nil
}

func appendText(bad []FieldError, field, v string, limit int) []FieldError {
	if utf8.RuneCountInString(v) > limit {
		return append(bad, FieldError{Field: field, Code: CodeTooLong})
	}
	if strings.ContainsFunc(v, isControl) {
		return append(bad, FieldError{Field: field, Code: CodeInvalid})
	}
	return bad
}

func isControl(r rune) bool { return r < 0x20 || r == 0x7f }
