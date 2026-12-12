package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

const maxNoteRunes = 5000

// NormalizeNoteBody trims the text of a note. Line breaks and tabs are allowed; other
// control characters are not. 1 to 5000 characters.
func NormalizeNoteBody(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", FieldError{Field: "body", Code: CodeRequired}
	}
	if strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' }) >= 0 {
		return "", FieldError{Field: "body", Code: CodeInvalidCharacters}
	}
	if utf8.RuneCountInString(s) > maxNoteRunes {
		return "", FieldError{Field: "body", Code: CodeTooLong}
	}
	return s, nil
}

// CanEditNote reports whether actor may edit a note: only its author (spec 0007 §3).
func CanEditNote(author, actor uuid.UUID) bool { return author == actor }

// CanDeleteNote reports whether actor may delete a note: its author, or whoever may delete contacts (canDeleteAny).
func CanDeleteNote(author, actor uuid.UUID, canDeleteAny bool) bool {
	return author == actor || canDeleteAny
}
