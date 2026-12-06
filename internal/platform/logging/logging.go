// Package logging builds the process logger: JSON lines on stdout via log/slog.
//
// Never log message content, request bodies, query strings, cookies, tokens or secrets.
package logging

import (
	"io"
	"log/slog"
)

// New returns a JSON logger that writes to w at the given level.
func New(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level}))
}
