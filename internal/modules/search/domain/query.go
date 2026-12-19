// Package domain holds the rules of search (spec 0032): how a text becomes a query, which
// filters are valid, and where a result shows the words that matched. Pure code, no I/O.
package domain

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits of §5.
const (
	MaxQueryRunes = 200
	MinQueryRunes = 2
	PageSize      = 20
	MaxPageSize   = 50
	PreviewSize   = 5
	minPhone      = 6
)

// Errors of the module.
var (
	ErrQueryTooShort = errors.New("search: query too short")
	ErrInvalidCursor = errors.New("search: invalid cursor")
	ErrInvalidFilter = errors.New("search: invalid filter")
	ErrTimeout       = errors.New("search: timeout")
	ErrForbidden     = errors.New("search: forbidden")
)

// RateLimitedError is returned when a person searches too fast (§6).
type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string { return "search: rate limited" }

// Kind is a kind of result.
type Kind string

// Kinds of results.
const (
	KindConversations Kind = "conversations"
	KindMessages      Kind = "messages"
	KindContacts      Kind = "contacts"
)

// Valid reports whether k is a known kind.
func (k Kind) Valid() bool {
	return k == KindConversations || k == KindMessages || k == KindContacts
}

// Sender filters messages by who wrote them.
type Sender string

// Senders of §5.4.
const (
	SenderContact    Sender = "contact"
	SenderAgent      Sender = "agent"
	SenderAutomation Sender = "automation"
	SenderNote       Sender = "note"
)

// Valid reports whether s is a known sender.
func (s Sender) Valid() bool {
	switch s {
	case SenderContact, SenderAgent, SenderAutomation, SenderNote:
		return true
	}
	return false
}

var statuses = map[string]bool{"open": true, "pending": true, "snoozed": true, "resolved": true}

// Filters narrow messages and conversations (§5.4). The zero value filters nothing.
type Filters struct {
	Since, Until *time.Time
	Inboxes      []uuid.UUID
	Sender       Sender
	AgentID      *uuid.UUID
	Statuses     []string
}

// Validate checks the filters.
func (f Filters) Validate() error {
	if f.Sender != "" && !f.Sender.Valid() {
		return ErrInvalidFilter
	}
	for _, s := range f.Statuses {
		if !statuses[s] {
			return ErrInvalidFilter
		}
	}
	if f.Since != nil && f.Until != nil && !f.Until.After(*f.Since) {
		return ErrInvalidFilter
	}
	return nil
}

// Query is a search text read once (§5.1).
type Query struct {
	// Text is the trimmed text, at most MaxQueryRunes runes.
	Text string
	// Number is the conversation number when the text is "#1532" or only digits.
	Number *int64
	// TSQuery is the text query for PostgreSQL, built from letters and digits only, with &
	// between terms, <-> inside a quoted phrase and :* on the last word. "" when the text
	// has no word.
	TSQuery string
	// Terms are the words to show in results, lower-case and without accents.
	Terms []string
	// Contains is the lower-case text escaped for LIKE (backslash), for names and emails.
	Contains string
	// Phone is the digits of the text without leading zeros, escaped for LIKE; "" when
	// fewer than six digits.
	Phone string
	// IDPrefix is the text escaped for LIKE, for channel identifiers.
	IDPrefix string
	// Email and E164 are the text when it is exactly an email or a phone number.
	Email, E164 string
}

var numberRe = regexp.MustCompile(`^#?([0-9]{1,12})$`)

// Parse reads q. It returns ErrQueryTooShort for fewer than two characters, unless the
// text is a number.
func Parse(q string) (Query, error) {
	q = strings.TrimSpace(q)
	if utf8.RuneCountInString(q) > MaxQueryRunes {
		q = strings.TrimSpace(string([]rune(q)[:MaxQueryRunes]))
	}
	out := Query{Text: q}
	if m := numberRe.FindStringSubmatch(q); m != nil {
		if n, err := strconv.ParseInt(m[1], 10, 64); err == nil && n > 0 {
			out.Number = &n
		}
	}
	if out.Number == nil && utf8.RuneCountInString(q) < MinQueryRunes {
		return Query{}, ErrQueryTooShort
	}
	out.TSQuery, out.Terms = tsquery(q)
	lower := strings.ToLower(q)
	out.Contains = "%" + escapeLike(lower) + "%"
	out.IDPrefix = escapeLike(q) + "%"
	if digits := strings.TrimLeft(onlyDigits(q), "0"); len(digits) >= minPhone {
		out.Phone = "%" + digits + "%"
	}
	if strings.Count(lower, "@") == 1 && !strings.ContainsAny(lower, " \t") {
		out.Email = lower
	}
	if strings.HasPrefix(q, "+") && len(onlyDigits(q)) >= minPhone && phoneChars(q) {
		out.E164 = "+" + onlyDigits(q)
	}
	return out, nil
}

// tsquery splits q into quoted phrases and words of letters and digits.
func tsquery(q string) (string, []string) {
	var parts, terms []string
	lastWord := -1 // index in parts of the last bare word
	segments := strings.Split(q, `"`)
	for i, seg := range segments {
		words := words(seg)
		if len(words) == 0 {
			continue
		}
		terms = append(terms, words...)
		// An odd index is inside quotes, unless the quote was never closed.
		if i%2 == 1 && i < len(segments)-1 {
			if len(words) == 1 {
				parts = append(parts, words[0])
			} else {
				parts = append(parts, "("+strings.Join(words, " <-> ")+")")
			}
			lastWord = -1
			continue
		}
		for _, w := range words {
			parts = append(parts, w)
			lastWord = len(parts) - 1
		}
	}
	// The last word is a prefix, the one still being typed: "factu" finds "factura". One
	// letter is too broad to expand.
	if lastWord == len(parts)-1 && lastWord >= 0 && utf8.RuneCountInString(parts[lastWord]) >= MinQueryRunes {
		parts[lastWord] += ":*"
	}
	return strings.Join(parts, " & "), fold(terms)
}

// words returns the runs of letters and digits of s.
func words(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func fold(terms []string) []string {
	out := make([]string, 0, len(terms))
	seen := map[string]bool{}
	for _, t := range terms {
		f := Fold(t)
		if f != "" && !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	return out
}

func onlyDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func phoneChars(s string) bool {
	for _, r := range s {
		if (r < '0' || r > '9') && !strings.ContainsRune("+ -().", r) {
			return false
		}
	}
	return true
}

// escapeLike escapes LIKE wildcards with a backslash (PostgreSQL's default escape).
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
