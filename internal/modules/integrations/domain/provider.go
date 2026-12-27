// Package domain holds the rules of channel connections that need no infrastructure:
// the provider contract, field validation, webhook tokens and the connection states.
package domain

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Kind says where the value of a Field goes: Config is stored as is and may be shown;
// Secret is stored encrypted and never returned by the API (ADR-0040).
type Kind string

// The kinds of provider field.
const (
	KindConfig Kind = "config"
	KindSecret Kind = "secret"
)

// MaxFieldLen bounds every value a person sends for a provider field.
const MaxFieldLen = 4096

// Field describes one value a provider needs to connect an account.
type Field struct {
	Key      string
	Kind     Kind
	Required bool
	// Generated values are made by omni, never typed: the screens do not ask for them.
	Generated bool
}

// Account is what a provider understands of the data a person sent: the stable id of the
// account at the provider and the values to store.
type Account struct {
	ExternalID  string
	Config      map[string]string
	Credentials map[string]string
	// ConnectionID is the stored connection, for a health check (zero for an account
	// being connected): a provider that renews its credentials needs it (spec 0044).
	ConnectionID uuid.UUID
}

// Provider is implemented by every channel (spec 0009 onward). Verify is the only method
// that uses the network, and it is never called inside a database transaction.
type Provider interface {
	Key() string
	Fields() []Field
	// Normalize turns the raw values into an Account (canonical external id, trimmed
	// values) or returns a *ValidationError. It is pure: no network, no database.
	Normalize(config, credentials map[string]string) (Account, error)
	// Verify asks the provider whether the credentials are valid for the account. It
	// returns ErrRejected, ErrUnavailable or another error.
	Verify(ctx context.Context, a Account) error
}

// Errors of the provider contract.
var (
	// ErrRejected: the provider says the credentials are not valid.
	ErrRejected = errors.New("integrations: the provider rejected the credentials")
	// ErrUnavailable: the provider could not be reached or answered with a failure.
	ErrUnavailable = errors.New("integrations: the provider is unavailable")
	// ErrDuplicateProvider: a provider with that key is already registered.
	ErrDuplicateProvider = errors.New("integrations: provider already registered")
	// ErrRegistryFrozen: providers can only be registered while the application starts.
	ErrRegistryFrozen = errors.New("integrations: the provider registry is frozen")
)

var (
	providerKey = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)
	fieldKey    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
)

// ValidProviderKey reports whether key can name a provider. It matches the CHECK of
// channel_connections.provider.
func ValidProviderKey(key string) bool { return providerKey.MatchString(key) }

// ValidateDefinition checks what a provider declares, so a typo fails at startup and not
// when the first person connects an account.
func ValidateDefinition(key string, fields []Field) error {
	if !ValidProviderKey(key) {
		return fmt.Errorf("integrations: invalid provider key %q", key)
	}
	if len(fields) == 0 {
		return fmt.Errorf("integrations: provider %q declares no fields", key)
	}
	seen := make(map[string]bool, len(fields))
	for _, f := range fields {
		switch {
		case !fieldKey.MatchString(f.Key):
			return fmt.Errorf("integrations: provider %q has an invalid field key %q", key, f.Key)
		case f.Kind != KindConfig && f.Kind != KindSecret:
			return fmt.Errorf("integrations: provider %q field %q has an invalid kind", key, f.Key)
		case seen[f.Key]:
			return fmt.Errorf("integrations: provider %q declares field %q twice", key, f.Key)
		}
		seen[f.Key] = true
	}
	return nil
}

// FieldError is one problem of one field. Field is "config.<key>" or "credentials.<key>".
// It never contains a value.
type FieldError struct {
	Field string
	Code  string
}

// ValidationError lists the invalid fields. Its text names fields and codes only.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Field + ": " + f.Code
	}
	return "integrations: invalid fields (" + strings.Join(parts, ", ") + ")"
}

// ValidateFields checks the values a person sent against what the provider declares:
// required ones present, no unknown ones, secrets only in credentials and the rest only
// in config, and a size limit. It reports every problem at once. The name of an unknown
// field is echoed only if it looks like a field name, because a person may paste a
// secret into the wrong place and errors end up in logs.
func ValidateFields(fields []Field, config, credentials map[string]string) error {
	byKey := make(map[string]Field, len(fields))
	for _, f := range fields {
		byKey[f.Key] = f
	}
	var bad []FieldError
	check := func(prefix string, kind Kind, values map[string]string) {
		for k, v := range values {
			f, known := byKey[k]
			switch {
			case !known || f.Kind != kind:
				name := k
				if !fieldKey.MatchString(k) {
					name = "(invalid)"
				}
				bad = append(bad, FieldError{Field: prefix + "." + name, Code: "unknown_field"})
			case len(v) > MaxFieldLen:
				bad = append(bad, FieldError{Field: prefix + "." + k, Code: "too_long"})
			}
		}
	}
	check("config", KindConfig, config)
	check("credentials", KindSecret, credentials)
	for _, f := range fields {
		if !f.Required {
			continue
		}
		values, prefix := config, "config"
		if f.Kind == KindSecret {
			values, prefix = credentials, "credentials"
		}
		if strings.TrimSpace(values[f.Key]) == "" {
			bad = append(bad, FieldError{Field: prefix + "." + f.Key, Code: "required"})
		}
	}
	if len(bad) == 0 {
		return nil
	}
	sort.Slice(bad, func(i, j int) bool {
		if bad[i].Field != bad[j].Field {
			return bad[i].Field < bad[j].Field
		}
		return bad[i].Code < bad[j].Code
	})
	return &ValidationError{Fields: bad}
}

// Describer is implemented by a provider that, while it verifies, also learns what to
// show of the account (a display number, a verified name). Describe does what Verify
// does and returns those values; they are stored as config, so they may be shown.
type Describer interface {
	Describe(ctx context.Context, a Account) (map[string]string, error)
}

// MaxRejectCode bounds the code of a RejectedError.
const MaxRejectCode = 64

var rejectCode = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// RejectedError is a rejection with a reason the caller can act on, such as a number that
// is not in the business account. It is ErrRejected for errors.Is. Code is a fixed word
// chosen by the provider, never text from the provider's answer.
type RejectedError struct{ Code string }

func (e *RejectedError) Error() string { return ErrRejected.Error() + " (" + e.Code + ")" }

// Is makes a RejectedError match ErrRejected.
func (e *RejectedError) Is(target error) bool { return target == ErrRejected }

// ValidRejectCode reports whether code may name a rejection.
func ValidRejectCode(code string) bool { return rejectCode.MatchString(code) }

// Describe adds what a Describer learned to the config of the account. A value never
// replaces a declared field, a key must be a valid field key, and values are bounded, so
// a provider cannot use it to smuggle a secret or a huge value into config.
func (a Account) Describe(fields []Field, extra map[string]string) Account {
	if len(extra) == 0 {
		return a
	}
	declared := make(map[string]bool, len(fields))
	for _, f := range fields {
		declared[f.Key] = true
	}
	cfg := make(map[string]string, len(a.Config)+len(extra))
	for k, v := range a.Config {
		cfg[k] = v
	}
	for k, v := range extra {
		if declared[k] || !fieldKey.MatchString(k) || v == "" || len(v) > MaxDescribeLen {
			continue
		}
		cfg[k] = v
	}
	a.Config = cfg
	return a
}

// MaxDescribeLen bounds a value a Describer adds.
const MaxDescribeLen = 256

// Capabilities are what a channel supports beyond receiving and sending text (spec 0020).
// The core decides with them, never with the provider key (ADR-0007). The zero value is a
// channel with none of them.
type Capabilities struct {
	// ReplyWindow is how long after the contact's last message free text can be sent; 0
	// means the channel has no window.
	ReplyWindow time.Duration
	// Templates: the channel sends templates approved at the provider.
	Templates bool
	// WebhookVerification: the provider checks the webhook URL with a verify token.
	WebhookVerification bool
	// MaxTextLength is the most characters of a text message; 0 means no limit of its own.
	MaxTextLength int
	// WebhookRegistration: omni registers the webhook at the provider itself (spec 0021).
	// The provider is then a WebhookRegistrar.
	WebhookRegistration bool
	// Typing: the contact sees when an agent writes, and the inbox hears the contact
	// writing and whether it is connected (spec 0028).
	Typing bool
	// FileFits reports whether the channel can send a file of this type and size (spec
	// 0029 §5.4); nil means any file the general limit allows.
	FileFits func(mimeType string, size int64) bool
	// MaxDownloadBytes is the largest file omni can fetch from the provider; 0 means only
	// the general limit.
	MaxDownloadBytes int64
	// Email: messages are mails, with a subject, CC, BCC and thread headers (spec 0035).
	Email bool
	// Reactions: the contact sees the company's reactions and can react (spec 0045).
	Reactions bool
	// ReactionsLocal: the contact reads reactions from omni itself (the web widget), so
	// there is nothing to send to a provider.
	ReactionsLocal bool
	// ReactionMaxAge is how old a message can be to take a reaction; 0 means no limit.
	ReactionMaxAge time.Duration
	// HumanAgentWindow is how long after the contact's last message a person may still
	// answer when the inbox turns the human agent tag on (Meta's HUMAN_AGENT, spec 0051
	// §5.2); 0 means the channel has none.
	HumanAgentWindow time.Duration
	// Quote: the contact sees which message a reply answers (spec 0055). Without it a quote
	// stays in omni and the contact gets the text alone.
	Quote bool
	// Edit and Delete: the company may change or take back a message it sent (spec 0055),
	// within EditWindow of sending it (0: no limit). ChangesLocal: the contact reads
	// messages from omni itself (the web widget), so nothing goes to a provider.
	Edit, Delete bool
	EditWindow   time.Duration
	ChangesLocal bool
	// Comments: the channel can bring in the public comments of the account's posts and
	// answer them (spec 0061), when the inbox turns them on.
	Comments bool
	// Options: the contact sees the options of a message as buttons (spec 0062).
	Options bool
}

// WebhookRegistrar is implemented by a provider whose webhook omni registers through the
// provider's API (Telegram's setWebhook). It uses the network and is never called inside a
// database transaction. It returns nil, ErrRejected (the credentials no longer work), a
// *RejectedError with code WebhookURLRejected (the provider refuses the URL) or
// ErrUnavailable.
type WebhookRegistrar interface {
	RegisterWebhook(ctx context.Context, a Account, url string) error
}

// Capable is implemented by a provider with capabilities. A provider without it has none.
type Capable interface {
	Capabilities() Capabilities
}

// CapabilitiesOf returns the capabilities of p.
func CapabilitiesOf(p Provider) Capabilities {
	if c, ok := p.(Capable); ok {
		return c.Capabilities()
	}
	return Capabilities{}
}
