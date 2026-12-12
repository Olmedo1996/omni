package app

import (
	"log/slog"
	"time"

	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

// Rate limit policies of spec 0007 §7: creating contacts by hand and writing notes, per person.
const (
	PolicyCreate = "contacts.create_per_user"
	PolicyNote   = "contacts.note_per_user"
)

// Deps are the ports every use case shares.
type Deps struct {
	Auth        Authorizer
	Tx          TxRunner
	Repo        Repository
	Users       Users
	Connections ConnectionLookup
	Limiter     RateLimiter
	Clock       clock.Clock
	IDs         id.Generator
	Logger      *slog.Logger
	// CursorSecret signs the cursors of the lists (derived from AUTH_SECRET by the domain).
	CursorSecret []byte
}

// Service holds the contact use cases, one file each.
type Service struct{ d Deps }

// NewService returns the use cases over d.
func NewService(d Deps) *Service { return &Service{d: d} }

func (s *Service) now() time.Time { return s.d.Clock.Now() }
