// Package migrations embeds the goose SQL migrations so the binary carries them.
//
// Never edit a migration that is already on main: add a new one.
package migrations

import "embed"

// FS holds every *.sql migration at its root.
//
//go:embed *.sql
var FS embed.FS
