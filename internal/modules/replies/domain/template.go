// Package domain holds the rules of canned replies and macros that need no infrastructure:
// fields, the closed list of variables, the typed catalogue of macro actions, limits and
// errors (spec 0024).
package domain

import (
	"regexp"
	"strings"
)

// Variables are the only names a text may use between {{ and }} (spec 0024 §5.3).
var Variables = []string{
	"contact.name", "contact.first_name", "contact.last_name", "contact.email", "contact.phone",
	"agent.name", "agent.first_name", "inbox.name", "conversation.number",
}

var known = func() map[string]bool {
	m := make(map[string]bool, len(Variables))
	for _, v := range Variables {
		m[v] = true
	}
	return m
}()

// placeholder is {{ name }}, with optional spaces inside the braces.
var placeholder = regexp.MustCompile(`\{\{\s*([^{}]*?)\s*\}\}`)

// CheckVariables returns the first name between {{ }} that is not a known variable, or "".
func CheckVariables(text string) string {
	for _, m := range placeholder.FindAllStringSubmatch(text, -1) {
		if !known[m[1]] {
			return m[1]
		}
	}
	return ""
}

// UsedVariables returns the known variables a text uses, each once, in order.
func UsedVariables(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range placeholder.FindAllStringSubmatch(text, -1) {
		if known[m[1]] && !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	return out
}

// Values are the values of the variables for one conversation. A missing or blank value
// is absent.
type Values map[string]string

// NewValues builds the values from what the conversation knows. The first name is the
// first word of the name and the last name the rest.
func NewValues(contactName, contactEmail, contactPhone, agentName, inboxName, number string) Values {
	v := Values{}
	set := func(k, s string) {
		if s = strings.TrimSpace(s); s != "" {
			v[k] = s
		}
	}
	set("contact.name", contactName)
	first, last := splitName(contactName)
	set("contact.first_name", first)
	set("contact.last_name", last)
	set("contact.email", contactEmail)
	set("contact.phone", contactPhone)
	set("agent.name", agentName)
	agentFirst, _ := splitName(agentName)
	set("agent.first_name", agentFirst)
	set("inbox.name", inboxName)
	set("conversation.number", number)
	return v
}

func splitName(name string) (string, string) {
	parts := strings.Fields(name)
	if len(parts) == 0 {
		return "", ""
	}
	return parts[0], strings.Join(parts[1:], " ")
}

// Render replaces every known variable with its value in one pass: a value is plain text
// and is never read as another variable. missing lists the variables without a value, each
// once; they stay in the text as written.
func Render(text string, v Values) (out string, missing []string) {
	seen := map[string]bool{}
	out = placeholder.ReplaceAllStringFunc(text, func(m string) string {
		name := placeholder.FindStringSubmatch(m)[1]
		if !known[name] {
			return m
		}
		if val, ok := v[name]; ok {
			return val
		}
		if !seen[name] {
			seen[name] = true
			missing = append(missing, name)
		}
		return m
	})
	return out, missing
}

// RenderBlank is Render for texts nobody reviews before they go (automation rules, spec
// 0031): a variable without a value becomes empty instead of staying as written.
func RenderBlank(text string, v Values) string {
	return placeholder.ReplaceAllStringFunc(text, func(m string) string {
		name := placeholder.FindStringSubmatch(m)[1]
		if !known[name] {
			return m
		}
		return v[name]
	})
}
