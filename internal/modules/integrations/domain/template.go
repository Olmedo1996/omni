package domain

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MaxTemplateValueLen bounds each value of a template variable (spec 0020 §5.3).
const MaxTemplateValueLen = 1024

// MaxTemplateVariables bounds how many variables a template sent from omni may fill.
const MaxTemplateVariables = 32

// Template is a message template approved at the provider (spec 0020). Only the body has
// variables that omni fills: {{1}}, {{2}}… (positional) or {{first_name}}… (Named).
type Template struct {
	Name     string
	Language string
	Category string
	Body     string
	Named    bool
	// Variables are the variables of the body in order of first use ("1", "2"… sorted).
	Variables []string
}

// TemplatePage is one page of the catalogue of a connection; Next is empty on the last.
type TemplatePage struct {
	Templates []Template
	Next      string
}

// TemplateSource is implemented by a provider that sends approved templates. Both
// methods use the network and are never called inside a database transaction. They
// return ErrRejected when the provider refuses the credentials, ErrUnavailable when it
// cannot answer, and Template returns ErrTemplateNotFound when no approved template has
// that name and language.
type TemplateSource interface {
	Templates(ctx context.Context, a Account, cursor string) (TemplatePage, error)
	Template(ctx context.Context, a Account, name, language string) (Template, error)
}

// Errors of the templates of a connection.
var (
	// ErrTemplateNotFound: no approved template with that name and language.
	ErrTemplateNotFound = errors.New("integrations: no approved template with that name and language")
	// ErrUnsupported: the provider of the connection has no templates.
	ErrUnsupported = errors.New("integrations: the channel does not support this")
	// ErrCredentialsInvalid: the provider rejected the credentials; they must be replaced.
	ErrCredentialsInvalid = errors.New("integrations: the credentials were rejected by the provider")
)

var (
	positionalVar = regexp.MustCompile(`\{\{\s*([0-9]{1,2})\s*\}\}`)
	namedVar      = regexp.MustCompile(`\{\{\s*([a-z][a-z0-9_]{0,63})\s*\}\}`)
)

func (t Template) pattern() *regexp.Regexp {
	if t.Named {
		return namedVar
	}
	return positionalVar
}

// BodyVariables returns the variables of body in order of first use; positional ones
// are sorted by number.
func BodyVariables(body string, named bool) []string {
	re := Template{Named: named}.pattern()
	seen := map[string]bool{}
	var out []string
	for _, m := range re.FindAllStringSubmatch(body, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	if !named {
		sort.Slice(out, func(i, j int) bool { a, _ := strconv.Atoi(out[i]); b, _ := strconv.Atoi(out[j]); return a < b })
	}
	return out
}

// Render fills the body with values. It reports false unless there is exactly one
// non-blank value, of at most MaxTemplateValueLen characters, for each variable.
func (t Template) Render(values map[string]string) (string, bool) {
	want := make(map[string]bool, len(t.Variables))
	for _, v := range t.Variables {
		want[v] = true
	}
	if len(values) != len(want) {
		return "", false
	}
	for k, v := range values {
		if !want[k] || strings.TrimSpace(v) == "" || utf8.RuneCountInString(v) > MaxTemplateValueLen {
			return "", false
		}
	}
	re := t.pattern()
	return re.ReplaceAllStringFunc(t.Body, func(m string) string {
		return values[re.FindStringSubmatch(m)[1]]
	}), true
}
