package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxSignatureLen is the longest signature, in characters (spec 0080 §5).
const MaxSignatureLen = 1000

// SignDefault says where the composer starts with the signature on (spec 0080 §5).
type SignDefault string

// The places a signature starts on.
const (
	SignEmail SignDefault = "email" // mail inboxes only (the default)
	SignAll   SignDefault = "all"   // every channel
	SignNone  SignDefault = "none"  // the person turns it on by hand
)

// Valid says whether d is one of the known places.
func (d SignDefault) Valid() bool { return d == SignEmail || d == SignAll || d == SignNone }

// Signature is a person's signature in one company. An empty Body means none.
type Signature struct {
	Body      string
	DefaultOn SignDefault
}

// NewSignature checks and cleans a signature: spaces at the ends go, lines keep their
// breaks, and no other control character is taken. An empty body is no signature.
func NewSignature(body string, on SignDefault) (Signature, error) {
	var bad []FieldError
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	switch {
	case !utf8.ValidString(body), strings.IndexFunc(body, func(r rune) bool { return r != '\n' && unicode.IsControl(r) }) >= 0:
		bad = append(bad, FieldError{"body", "invalid"})
	case utf8.RuneCountInString(body) > MaxSignatureLen:
		bad = append(bad, FieldError{"body", "too_long"})
	}
	if !on.Valid() {
		bad = append(bad, FieldError{"default_on", "invalid"})
	}
	if len(bad) > 0 {
		return Signature{}, &ValidationError{Fields: bad}
	}
	return Signature{Body: body, DefaultOn: on}, nil
}
