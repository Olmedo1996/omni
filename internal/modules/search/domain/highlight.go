package domain

import (
	"strings"
	"unicode"
	"unicode/utf16"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Snippet sizes, in runes.
const (
	snippetBefore = 60
	snippetLength = 180
)

// Fold lower-cases s and removes its accents, the same way the search compares text
// (omni_unaccent(lower(...)) in PostgreSQL), so "Facturación" and "facturacion" are equal.
func Fold(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, strings.ToLower(s))
	if err != nil {
		return strings.ToLower(s)
	}
	return out
}

// Range is a part of a text to highlight, [Start, End) in UTF-16 code units, the unit of
// JavaScript strings, so the browser can slice the text as it is.
type Range struct{ Start, End int }

// Snippet is the part of a message shown in a result.
type Snippet struct {
	Text string
	// CutStart and CutEnd say that text was left out before or after.
	CutStart, CutEnd bool
	Ranges           []Range
}

// MakeSnippet returns up to snippetLength runes of body around the first word that starts
// with one of terms (already folded), with every such word marked. Without a match (the
// message matched by a file name) it is the start of body.
func MakeSnippet(body string, terms []string) Snippet {
	text := []rune(strings.Join(strings.Fields(body), " "))
	type word struct{ start, end int }
	var hits []word
	for i := 0; i < len(text); {
		if !isWordRune(text[i]) {
			i++
			continue
		}
		j := i
		for j < len(text) && isWordRune(text[j]) {
			j++
		}
		f := Fold(string(text[i:j]))
		for _, t := range terms {
			if strings.HasPrefix(f, t) {
				hits = append(hits, word{i, j})
				break
			}
		}
		i = j
	}
	start := 0
	if len(hits) > 0 && hits[0].start > snippetBefore {
		start = hits[0].start - snippetBefore
		for start < hits[0].start && isWordRune(text[start]) && start > 0 && isWordRune(text[start-1]) {
			start++ // do not cut a word in half
		}
	}
	end := min(len(text), start+snippetLength)
	for end < len(text) && end > start && isWordRune(text[end-1]) && isWordRune(text[end]) {
		end--
	}
	if end == start {
		end = min(len(text), start+snippetLength)
	}
	out := Snippet{Text: string(text[start:end]), CutStart: start > 0, CutEnd: end < len(text)}
	for _, h := range hits {
		if h.start < start || h.end > end {
			continue
		}
		out.Ranges = append(out.Ranges, Range{
			Start: utf16Len(text[start:h.start]),
			End:   utf16Len(text[start:h.end]),
		})
	}
	return out
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func utf16Len(rs []rune) int { return len(utf16.Encode(rs)) }
