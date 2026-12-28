// Package domain holds the rules that hide sensitive data in texts (spec 0066): the built-in
// ones (cards, secrets, CUIT/CUIL, CBU/CVU, CPF) and the company's own regular expressions.
// Hiding keeps the length of the text or shortens it, never the other way, and hiding an
// already hidden text changes nothing.
package domain

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Kinds of hidden data, as messages list them (spec 0066 §7).
const (
	KindCard          = "card"
	KindSecret        = "secret"
	KindARTaxID       = "ar_tax_id"
	KindARBankAccount = "ar_bank_account"
	KindBRTaxID       = "br_tax_id"
	// KindCustomPrefix starts the kind of a company rule: "custom:" and the rule's name.
	KindCustomPrefix = "custom:"
	// KindManual is a text or a file hidden by a person (second part of spec 0066).
	KindManual = "manual"
)

// Builtins are the built-in rules in the order they win a tie.
var Builtins = []string{KindCard, KindSecret, KindARTaxID, KindARBankAccount, KindBRTaxID}

// DefaultBuiltins are the rules a company has without settings: only cards (spec 0066 §5.1).
var DefaultBuiltins = []string{KindCard}

// Limits of the company rules (spec 0066 §5.2).
const (
	MaxCustomRules   = 10
	MaxPatternLen    = 300
	MaxRuleNameLen   = 60
	MaxTestTextRunes = 2000
	// SecretMask replaces the value after a secret word, whatever its length.
	SecretMask = "********"
)

// Errors of the settings.
var (
	ErrInvalidPattern = errors.New("privacy: invalid pattern")
	ErrTooManyRules   = errors.New("privacy: too many rules")
	ErrInvalidName    = errors.New("privacy: invalid rule name")
	ErrUnknownRule    = errors.New("privacy: unknown built-in rule")
)

// CustomRule is a company rule: a name and an RE2 pattern.
type CustomRule struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Pattern string `json:"pattern"`
}

// PatternError says which company rule is wrong and why.
type PatternError struct {
	Index  int
	Reason string
}

func (e *PatternError) Error() string { return fmt.Sprintf("privacy: rule %d: %s", e.Index, e.Reason) }
func (e *PatternError) Unwrap() error { return ErrInvalidPattern }

// Ruleset is a compiled set of rules, safe for concurrent use.
type Ruleset struct {
	builtins map[string]bool
	custom   []compiledRule
}

type compiledRule struct {
	kind string
	re   *regexp.Regexp
}

// Compile validates and compiles the rules. builtins must be known kinds; custom rules must
// have a name and a pattern that compiles and does not match the empty text.
func Compile(builtins []string, custom []CustomRule) (*Ruleset, error) {
	rs := &Ruleset{builtins: map[string]bool{}}
	for _, b := range builtins {
		if !slices.Contains(Builtins, b) {
			return nil, fmt.Errorf("%w: %q", ErrUnknownRule, b)
		}
		rs.builtins[b] = true
	}
	if len(custom) > MaxCustomRules {
		return nil, ErrTooManyRules
	}
	for i, c := range custom {
		name := strings.TrimSpace(c.Name)
		if name == "" || utf8.RuneCountInString(name) > MaxRuleNameLen || strings.ContainsAny(name, "\n\r\t") {
			return nil, fmt.Errorf("%w: rule %d", ErrInvalidName, i)
		}
		re, err := CompilePattern(c.Pattern)
		if err != nil {
			return nil, &PatternError{Index: i, Reason: err.Error()}
		}
		rs.custom = append(rs.custom, compiledRule{kind: KindCustomPrefix + name, re: re})
	}
	return rs, nil
}

// CompilePattern compiles one company pattern with the limits of spec 0066 §5.2.
func CompilePattern(p string) (*regexp.Regexp, error) {
	if strings.TrimSpace(p) == "" {
		return nil, errors.New("empty")
	}
	if utf8.RuneCountInString(p) > MaxPatternLen {
		return nil, errors.New("too long")
	}
	re, err := regexp.Compile(p)
	if err != nil {
		return nil, errors.New("does not compile")
	}
	if re.MatchString("") {
		return nil, errors.New("matches the empty text")
	}
	return re, nil
}

// Empty is true when no rule is on.
func (rs *Ruleset) Empty() bool { return rs == nil || (len(rs.builtins) == 0 && len(rs.custom) == 0) }

// span is one match to hide: bytes [start, end) of the text and what goes in its place.
type span struct {
	start, end int
	kind       string
	repl       string
	order      int
}

// Apply hides what the rules find in text and returns the new text and the kinds found, in
// rule order and without repeats.
func (rs *Ruleset) Apply(text string) (string, []string) {
	if rs.Empty() || text == "" {
		return text, nil
	}
	spans := rs.find(text)
	if len(spans) == 0 {
		return text, nil
	}
	return replace(text, spans)
}

// ApplyHTML hides what the rules find in the text of an HTML document, never inside its tags.
// A value broken by a tag is not seen.
func (rs *Ruleset) ApplyHTML(html string) (string, []string) {
	if rs.Empty() || html == "" {
		return html, nil
	}
	var b strings.Builder
	var kinds []string
	i := 0
	for i < len(html) {
		lt := strings.IndexByte(html[i:], '<')
		if lt < 0 {
			lt = len(html) - i
		}
		if lt > 0 {
			out, k := rs.Apply(html[i : i+lt])
			b.WriteString(out)
			kinds = merge(kinds, k)
		}
		i += lt
		if i >= len(html) {
			break
		}
		gt := strings.IndexByte(html[i:], '>')
		if gt < 0 {
			b.WriteString(html[i:])
			break
		}
		b.WriteString(html[i : i+gt+1])
		i += gt + 1
	}
	return b.String(), rs.order(kinds)
}

func (rs *Ruleset) find(text string) []span {
	var all []span
	order := 0
	add := func(kind string, found []span) {
		for _, s := range found {
			s.kind, s.order = kind, order
			all = append(all, s)
		}
		order++
	}
	if rs.builtins[KindCard] {
		add(KindCard, findCards(text))
	}
	if rs.builtins[KindSecret] {
		add(KindSecret, findSecrets(text))
	}
	if rs.builtins[KindARTaxID] {
		add(KindARTaxID, findChecked(text, cuitRE, 11, validCUIT))
	}
	if rs.builtins[KindARBankAccount] {
		add(KindARBankAccount, findChecked(text, cbuRE, 22, validCBU))
	}
	if rs.builtins[KindBRTaxID] {
		add(KindBRTaxID, findChecked(text, cpfRE, 11, validCPF))
	}
	for _, c := range rs.custom {
		var found []span
		for _, m := range c.re.FindAllStringIndex(text, -1) {
			if m[1] > m[0] {
				found = append(found, span{start: m[0], end: m[1], repl: starAll(text[m[0]:m[1]])})
			}
		}
		add(c.kind, found)
	}
	// Longest first, then the earliest, then the rule that comes first.
	sort.SliceStable(all, func(i, j int) bool {
		li, lj := all[i].end-all[i].start, all[j].end-all[j].start
		if li != lj {
			return li > lj
		}
		if all[i].start != all[j].start {
			return all[i].start < all[j].start
		}
		return all[i].order < all[j].order
	})
	var kept []span
	for _, s := range all {
		if s.repl == text[s.start:s.end] {
			continue // already hidden
		}
		overlaps := false
		for _, k := range kept {
			if s.start < k.end && k.start < s.end {
				overlaps = true
				break
			}
		}
		if !overlaps {
			kept = append(kept, s)
		}
	}
	return kept
}

func replace(text string, spans []span) (string, []string) {
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	var b strings.Builder
	b.Grow(len(text))
	last := 0
	type ko struct {
		kind  string
		order int
	}
	var kinds []ko
	for _, s := range spans {
		b.WriteString(text[last:s.start])
		b.WriteString(s.repl)
		last = s.end
		if !slices.ContainsFunc(kinds, func(k ko) bool { return k.kind == s.kind }) {
			kinds = append(kinds, ko{s.kind, s.order})
		}
	}
	b.WriteString(text[last:])
	sort.SliceStable(kinds, func(i, j int) bool { return kinds[i].order < kinds[j].order })
	out := make([]string, len(kinds))
	for i, k := range kinds {
		out[i] = k.kind
	}
	return b.String(), out
}

// order sorts kinds as the rules come: built-ins first, then the company rules.
func (rs *Ruleset) order(kinds []string) []string {
	rank := func(k string) int {
		if i := slices.Index(Builtins, k); i >= 0 {
			return i
		}
		for i, c := range rs.custom {
			if c.kind == k {
				return len(Builtins) + i
			}
		}
		return len(Builtins) + len(rs.custom)
	}
	sort.SliceStable(kinds, func(i, j int) bool { return rank(kinds[i]) < rank(kinds[j]) })
	return kinds
}

// Merge joins two lists of kinds without repeats, keeping the order of a then b.
func Merge(a, b []string) []string { return merge(a, b) }

func merge(a, b []string) []string {
	out := a
	for _, k := range b {
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// starAll replaces every character but white space with '*'.
func starAll(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte('*')
		}
	}
	return b.String()
}

// starDigits replaces the digits of s with '*', except the last keep ones; separators stay.
func starDigits(s string, keep int) string {
	digits := 0
	for i := 0; i < len(s); i++ {
		if isDigit(s[i]) {
			digits++
		}
	}
	var b strings.Builder
	seen := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isDigit(c) {
			seen++
			if seen > digits-keep {
				b.WriteByte(c)
			} else {
				b.WriteByte('*')
			}
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// bounded is true when text[start:end] has no digit (nor a '+', for cards) right before it and
// no digit right after it: a number inside a longer one does not count.
func bounded(text string, start, end int, plus bool) bool {
	if start > 0 {
		c := text[start-1]
		if isDigit(c) || (plus && c == '+') {
			return false
		}
	}
	if end < len(text) && isDigit(text[end]) {
		return false
	}
	return true
}

func digitsOf(s string) []int {
	out := make([]int, 0, len(s))
	for i := 0; i < len(s); i++ {
		if isDigit(s[i]) {
			out = append(out, int(s[i]-'0'))
		}
	}
	return out
}

// findChecked finds the matches of re with n digits, bounded, that pass check, and hides
// every digit.
func findChecked(text string, re *regexp.Regexp, n int, check func([]int) bool) []span {
	var out []span
	for _, m := range re.FindAllStringIndex(text, -1) {
		d := digitsOf(text[m[0]:m[1]])
		if len(d) != n || !bounded(text, m[0], m[1], false) || !check(d) {
			continue
		}
		out = append(out, span{start: m[0], end: m[1], repl: starDigits(text[m[0]:m[1]], 0)})
	}
	return out
}
