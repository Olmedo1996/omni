package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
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
	// Conversations and Visitors are what a merge moves besides the contact's own rows
	// (spec 0037); set late with UseMergeParts, nil until then (merging is then refused).
	Conversations MergeConversations
	Visitors      MergeVisitors
	// Attributes checks custom attribute values and Types names the defined ones (spec 0038);
	// set late with UseAttributes, nil until then (changing values is then refused).
	Attributes customattrs.Checker
	Types      customattrs.Types
	// AutoMerges queues the merges omni makes on its own (spec 0065); set late with UseJobs.
	// Without it, pairs only wait in the list.
	AutoMerges AutoMergeEnqueuer
	// Redactor hides sensitive data in memories before they are stored (spec 0066).
	Redactor Redactor
}

// Service holds the contact use cases, one file each.
type Service struct{ d Deps }

// NewService returns the use cases over d.
func NewService(d Deps) *Service { return &Service{d: d} }

// UseMergeParts installs the modules a merge moves rows of (spec 0037). v may be nil.
func (s *Service) UseMergeParts(c MergeConversations, v MergeVisitors) {
	s.d.Conversations, s.d.Visitors = c, v
}

// UseJobs installs the queue of automatic merges (spec 0065).
func (s *Service) UseJobs(e AutoMergeEnqueuer) { s.d.AutoMerges = e }

// Redactor hides sensitive data before a text is stored (spec 0066): in place, in the
// transaction of ctx. An error means the text must not be stored.
type Redactor interface {
	Redact(ctx context.Context, plain []*string, html []*string) ([]string, error)
}

// UseRedactor sets the rules that hide sensitive data in what the contact's memories say.
func (s *Service) UseRedactor(r Redactor) { s.d.Redactor = r }

// redact hides sensitive data in text, in place, in the transaction of ctx.
func (s *Service) redact(ctx context.Context, text *string) error {
	if s.d.Redactor == nil {
		return nil
	}
	_, err := s.d.Redactor.Redact(ctx, []*string{text}, nil)
	return err
}

func (s *Service) now() time.Time { return s.d.Clock.Now() }
