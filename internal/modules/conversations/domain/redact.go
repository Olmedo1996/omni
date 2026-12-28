package domain

import (
	"errors"
	"slices"
	"unicode"
)

// KindManual is the hidden kind of what a person hid by hand (spec 0066 §4.5).
const KindManual = "manual"

// Limits of a hiding by hand.
const (
	MaxRedactRanges = 50
	// RedactedText is what a text hidden whole becomes.
	RedactedText = "********"
)

// ErrInvalidRange is a part of the text to hide that is outside it, or a hiding with nothing
// chosen.
var ErrInvalidRange = errors.New("conversations: the part to hide is outside the text")

// ErrFileNotInMessage is a file to hide that is not one of the message.
var ErrFileNotInMessage = errors.New("conversations: the file is not one of the message")

// ErrRedactNotAllowed is a person without messages.redact hiding data by hand.
var ErrRedactNotAllowed = errors.New("conversations: hiding data by hand needs messages.redact")

// TextRange is a part of a text in characters (Unicode code points) from 0; End is excluded.
type TextRange struct{ Start, End int }

// RedactText hides the parts of text, or all of it: every character of a part becomes '*'
// but spaces and line breaks, so the text keeps its shape. It reports whether the text
// changed. A range must be inside the text; ranges may overlap.
func RedactText(text string, ranges []TextRange, all bool) (string, bool, error) {
	if len(ranges) > MaxRedactRanges {
		return "", false, ErrInvalidRange
	}
	runes := []rune(text)
	for _, r := range ranges {
		if r.Start < 0 || r.End <= r.Start || r.End > len(runes) {
			return "", false, ErrInvalidRange
		}
	}
	if all {
		if text == "" || text == RedactedText {
			return text, false, nil
		}
		return RedactedText, true, nil
	}
	out := slices.Clone(runes)
	for _, r := range ranges {
		for i := r.Start; i < r.End; i++ {
			if !unicode.IsSpace(out[i]) {
				out[i] = '*'
			}
		}
	}
	s := string(out)
	return s, s != text, nil
}
