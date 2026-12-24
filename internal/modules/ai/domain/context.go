package domain

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Line is one message of a conversation as the AI reads it: who wrote it and its plain text.
type Line struct {
	// Author is "customer", "agent", "bot" or "note".
	Author string
	Text   string
	At     time.Time
}

// Transcript is what a feature sends about a conversation: its channel, the customer's first
// name and its newest lines, oldest first. Never emails, phones or custom attributes.
type Transcript struct {
	Channel   string
	FirstName string
	Lines     []Line
}

// Message is one message of a chat request.
type Message struct {
	Role    string // system, user or assistant
	Content string
}

// FirstName is the first word of a name.
func FirstName(name string) string {
	f := strings.Fields(name)
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

// Render writes the transcript as text, newest lines kept: at most MaxContextMessages lines and
// MaxContextChars characters, cutting the oldest first. Notes are kept only when withNotes.
func Render(t Transcript, withNotes bool) string {
	lines := make([]string, 0, len(t.Lines))
	for _, l := range t.Lines {
		text := strings.TrimSpace(l.Text)
		if text == "" || (l.Author == "note" && !withNotes) {
			continue
		}
		who := map[string]string{"customer": "Customer", "agent": "Agent", "bot": "Automatic reply", "note": "Internal note"}[l.Author]
		if who == "" {
			who = "Agent"
		}
		if l.Author == "customer" && t.FirstName != "" {
			who = "Customer (" + t.FirstName + ")"
		}
		lines = append(lines, who+": "+text)
	}
	if len(lines) > MaxContextMessages {
		lines = lines[len(lines)-MaxContextMessages:]
	}
	total := 0
	start := len(lines)
	for start > 0 {
		n := len([]rune(lines[start-1])) + 1
		if total+n > MaxContextChars {
			break
		}
		total += n
		start--
	}
	kept := lines[start:]
	if len(kept) == 0 && len(lines) > 0 {
		// One message longer than the whole budget: keep its end.
		last := []rune(lines[len(lines)-1])
		kept = []string{string(last[len(last)-MaxContextChars:])}
	}
	head := ""
	if t.Channel != "" {
		head = "Channel: " + t.Channel + "\n"
	}
	return head + strings.Join(kept, "\n")
}

// RewriteMessages is the request to rewrite a draft with a prompt.
func RewriteMessages(prompt, draft string) []Message {
	return []Message{{Role: "system", Content: prompt}, {Role: "user", Content: draft}}
}

// ConversationMessages is the request of a feature that reads the conversation.
func ConversationMessages(prompt string, t Transcript, withNotes bool) []Message {
	return []Message{{Role: "system", Content: prompt}, {Role: "user", Content: Render(t, withNotes)}}
}

// ClassifyMessages asks to classify the conversation with the company's tags.
func ClassifyMessages(prompt string, t Transcript, tags []string) []Message {
	list, _ := json.Marshal(tags)
	return []Message{
		{Role: "system", Content: prompt},
		{Role: "user", Content: fmt.Sprintf("Tags: %s\n\n%s", list, Render(t, false))},
	}
}

// Classification is what the AI chose: existing tags and a priority ("" = keep).
type Classification struct {
	Tags     []string
	Priority string
}

var priorities = map[string]bool{"none": true, "low": true, "medium": true, "high": true, "urgent": true}

// ParseClassification reads the model's answer: only tags of the company (by their own
// spelling, at most MaxTags) and a known priority survive. JSON inside a code block or with
// text around it is found; an answer with nothing usable gives an empty classification.
func ParseClassification(answer string, tags []string) Classification {
	start, end := strings.Index(answer, "{"), strings.LastIndex(answer, "}")
	if start < 0 || end <= start {
		return Classification{}
	}
	var raw struct {
		Tags     []any `json:"tags"`
		Priority any   `json:"priority"`
	}
	if json.Unmarshal([]byte(answer[start:end+1]), &raw) != nil {
		return Classification{}
	}
	known := make(map[string]string, len(tags))
	for _, t := range tags {
		known[strings.ToLower(strings.TrimSpace(t))] = t
	}
	var out Classification
	seen := map[string]bool{}
	for _, v := range raw.Tags {
		s, ok := v.(string)
		if !ok {
			continue
		}
		tag, ok := known[strings.ToLower(strings.TrimSpace(s))]
		if !ok || seen[tag] || len(out.Tags) == MaxTags {
			continue
		}
		seen[tag] = true
		out.Tags = append(out.Tags, tag)
	}
	if p, ok := raw.Priority.(string); ok && priorities[strings.ToLower(strings.TrimSpace(p))] {
		out.Priority = strings.ToLower(strings.TrimSpace(p))
	}
	return out
}

// CleanAnswer drops what models add around a text: a code fence and surrounding quotes.
func CleanAnswer(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		if i := strings.Index(s, "\n"); i >= 0 {
			s = s[i+1:]
		}
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	}
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"') {
		s = s[1 : len(s)-1]
	}
	return strings.TrimSpace(s)
}
