package domain

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits of a contact's memories (spec 0064 §5.1).
const (
	MaxMemoryRunes = 300
	// MaxMemories is how many the AI keeps for a contact: past it, its oldest go. A person
	// may add more, and the AI never removes theirs.
	MaxMemories = 30
)

// Sources of a memory.
const (
	MemoryAI     = "ai"
	MemoryPerson = "person"
)

// Memory is a short fact about a contact that the AI remembers: saved by the AI when a
// conversation was resolved, or written or edited by a person.
type Memory struct {
	ID, ContactID uuid.UUID
	Text          string
	Source        string
	// UpdatedBy is the person who wrote or last edited it; nil for the AI's own.
	UpdatedBy *uuid.UUID
	// ConversationID is the conversation the AI learned it from, while it exists.
	ConversationID *uuid.UUID
	Version        int32
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// NormalizeMemoryText trims the text of a memory and joins its lines: one short sentence,
// 1 to 300 characters, without control characters.
func NormalizeMemoryText(raw string) (string, error) {
	s := strings.Join(strings.Fields(raw), " ")
	if s == "" {
		return "", FieldError{Field: "text", Code: CodeRequired}
	}
	if strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return "", FieldError{Field: "text", Code: CodeInvalidCharacters}
	}
	if utf8.RuneCountInString(s) > MaxMemoryRunes {
		return "", FieldError{Field: "text", Code: CodeTooLong}
	}
	return s, nil
}

// MemoryChange is what the AI changes in a contact's memories after a conversation: new
// ones, new texts for its own, and its own to remove, each at the version it read.
type MemoryChange struct {
	ConversationID uuid.UUID
	Add            []string
	Update         []MemoryEdit
	Remove         []MemoryEdit
}

// MemoryEdit is one of the AI's memories at the version it read, with its new text for an
// update.
type MemoryEdit struct {
	ID      uuid.UUID
	Version int32
	Text    string
}

// Empty reports whether the change does nothing.
func (c MemoryChange) Empty() bool { return len(c.Add)+len(c.Update)+len(c.Remove) == 0 }
