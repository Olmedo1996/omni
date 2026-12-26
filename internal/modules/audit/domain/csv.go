package domain

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"sort"
	"strings"
	"time"
)

// CSVHeader is the first line of an export.
var CSVHeader = []string{"at", "actor_type", "actor_label", "action", "target_type", "target_label", "changes", "ip", "user_agent"}

// CSVWriter writes entries as CSV. A cell that starts like a formula is quoted with ' so a
// spreadsheet shows it as text.
type CSVWriter struct{ w *csv.Writer }

// NewCSVWriter writes the header and returns the writer.
func NewCSVWriter(w io.Writer) (*CSVWriter, error) {
	c := &CSVWriter{w: csv.NewWriter(w)}
	return c, c.w.Write(CSVHeader)
}

// Write adds one entry.
func (c *CSVWriter) Write(e Entry) error {
	return c.w.Write([]string{
		e.At.UTC().Format(time.RFC3339), e.ActorType, cell(e.ActorLabel), e.Action, e.TargetType,
		cell(e.TargetLabel), cell(ChangesText(e.Changes)), e.IP, cell(e.UserAgent),
	})
}

// Flush ends the export.
func (c *CSVWriter) Flush() error {
	c.w.Flush()
	return c.w.Error()
}

// ChangesText is the changes in one line: field: old → new; a secret as "changed".
func ChangesText(cs map[string]Change) string {
	keys := make([]string, 0, len(cs))
	for k := range cs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		c := cs[k]
		if c.Secret {
			parts = append(parts, k+": changed")
			continue
		}
		parts = append(parts, k+": "+text(c.Old)+" → "+text(c.New))
	}
	return strings.Join(parts, "; ")
}

func text(v any) string {
	if v == nil {
		return "—"
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
