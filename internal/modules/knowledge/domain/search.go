package domain

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Match is a chunk a search found.
type Match struct {
	ChunkID  uuid.UUID
	SourceID uuid.UUID
	Kind     Kind
	Title    string
	URL      string
	Content  string
	// Slug is the help center address of a public article or FAQ (spec 0049).
	Slug string
	// By says how it was found: semantic, text or both.
	By string
}

// How a match was found.
const (
	BySemantic = "semantic"
	ByText     = "text"
	ByBoth     = "both"
)

// rrfK is the constant of reciprocal rank fusion: a chunk's score is the sum of 1/(rrfK+rank)
// over the lists that have it, so being near the top of both lists beats being first in one.
const rrfK = 60

// Mix fuses the matches of the search by meaning and the search by words, best first, keeping
// at most limit and at most perSource from one source (a long article does not fill the list).
func Mix(semantic, text []Match, limit, perSource int) []Match {
	type scored struct {
		m     Match
		score float64
	}
	byID := map[uuid.UUID]*scored{}
	var order []uuid.UUID
	add := func(list []Match, by string) {
		for i, m := range list {
			s, ok := byID[m.ChunkID]
			if !ok {
				m.By = by
				s = &scored{m: m}
				byID[m.ChunkID] = s
				order = append(order, m.ChunkID)
			} else if s.m.By != by {
				s.m.By = ByBoth
			}
			s.score += 1 / float64(rrfK+i+1)
		}
	}
	add(semantic, BySemantic)
	add(text, ByText)
	all := make([]*scored, 0, len(order))
	for _, id := range order {
		all = append(all, byID[id])
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].score > all[j].score })
	out := make([]Match, 0, limit)
	per := map[uuid.UUID]int{}
	for _, s := range all {
		if len(out) == limit {
			break
		}
		if per[s.m.SourceID] >= perSource {
			continue
		}
		per[s.m.SourceID]++
		out = append(out, s.m)
	}
	return out
}

// Context keeps the matches the AI reads: at most ContextChunks and ContextChars in all, in
// their order.
func Context(matches []Match) []Match {
	var out []Match
	n := 0
	for _, m := range matches {
		if len(out) == ContextChunks {
			break
		}
		l := len([]rune(m.Content))
		if n+l > ContextChars {
			continue
		}
		n += l
		out = append(out, m)
	}
	return out
}

// stopWords are short words of Spanish and English that say nothing about a question.
var stopWords = map[string]bool{
	"hola": true, "como": true, "cómo": true, "para": true, "pero": true, "porque": true, "por": true,
	"que": true, "qué": true, "una": true, "uno": true, "unos": true, "unas": true, "los": true, "las": true,
	"del": true, "con": true, "sin": true, "mis": true, "sus": true, "este": true, "esta": true, "esto": true,
	"eso": true, "esa": true, "ese": true, "hay": true, "muy": true, "más": true, "mas": true, "cuando": true,
	"donde": true, "dónde": true, "cual": true, "cuál": true, "quiero": true, "puedo": true, "tengo": true,
	"gracias": true, "buenas": true, "buenos": true, "dias": true, "días": true, "tardes": true, "noches": true,
	"the": true, "and": true, "for": true, "with": true, "what": true, "how": true, "can": true, "you": true,
	"your": true, "are": true, "this": true, "that": true, "have": true, "from": true, "please": true, "hello": true,
}

// MaxQueryWords bounds the words a text search looks for.
const MaxQueryWords = 16

// TSQuery is the text query of a question: any of its words of three letters or more, the
// longer ones also as a prefix ("envio" finds "envios"). It holds only letters, digits and
// the operators it adds, so it is safe for to_tsquery. It is empty when no word is left.
func TSQuery(text string) string {
	seen := map[string]bool{}
	var parts []string
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if utf8.RuneCountInString(w) < 3 || stopWords[w] || seen[w] {
			continue
		}
		seen[w] = true
		if utf8.RuneCountInString(w) >= 4 {
			w += ":*"
		}
		parts = append(parts, w)
		if len(parts) == MaxQueryWords {
			break
		}
	}
	return strings.Join(parts, " | ")
}
