// Package app holds the use cases of attachments (spec 0029): uploading a file, tying it to a
// message, downloading a customer's file from its provider, serving it and cleaning up. It
// knows no infrastructure: the database, S3, the providers and the jobs queue are ports
// implemented in adapters/ and wired in the root package and bootstrap.
package app

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/attachments/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

// TxRunner opens the transaction of the company of ctx (*tx.Runner).
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// LinkParams ties uploads to a message.
type LinkParams struct {
	TenantID, MessageID, ConversationID uuid.UUID
	ByType                              string
	ByID                                uuid.UUID
	// VisitorID lets an upload a visitor made before the conversation existed be tied too.
	VisitorID *uuid.UUID
	IDs       []uuid.UUID
	Now       time.Time
}

// Ready is what a finished download sets.
type Ready struct {
	Kind        domain.Kind
	ContentType string
	Size        int64
	SHA256      []byte
	Filename    string
}

// Repository persists attachments. Every method runs in the transaction of ctx.
type Repository interface {
	Insert(ctx context.Context, a domain.Attachment) (domain.Attachment, error)
	Get(ctx context.Context, tenant, id uuid.UUID) (domain.Attachment, error)
	// Link ties the uploads and returns the ids it tied (fewer when some are not available).
	Link(ctx context.Context, p LinkParams) ([]uuid.UUID, error)
	ListByMessages(ctx context.Context, tenant uuid.UUID, messages []uuid.UUID) ([]domain.Attachment, error)
	// DeleteForMessage removes the files of a message (spec 0055).
	DeleteForMessage(ctx context.Context, tenant, message uuid.UUID) error
	// DeleteFilesOfMessage removes the files ids of a message (spec 0066 §4.5) and returns how
	// many it removed.
	DeleteFilesOfMessage(ctx context.Context, tenant, message uuid.UUID, ids []uuid.UUID) (int64, error)
	// MarkReady and MarkFailed change a pending attachment and report whether they did.
	MarkReady(ctx context.Context, tenant, id uuid.UUID, r Ready, now time.Time) (bool, error)
	MarkFailed(ctx context.Context, tenant, id uuid.UUID, reason string, now time.Time) (bool, error)
	SetProviderMessageID(ctx context.Context, tenant, id uuid.UUID, providerMessageID string, now time.Time) error
	// SentFileExists reports whether a file was sent with that provider message id.
	SentFileExists(ctx context.Context, tenant uuid.UUID, providerMessageID string) (bool, error)
	DeleteUnsent(ctx context.Context, tenant uuid.UUID, before time.Time, limit int) (int64, error)
	// ListTenantIDs, ListDeletions and DeleteDeletion run without a company.
	ListTenantIDs(ctx context.Context) ([]uuid.UUID, error)
	ListDeletions(ctx context.Context, limit int) ([]string, error)
	DeleteDeletion(ctx context.Context, key string) error
}

// Object is a stored file being read.
type Object struct {
	Body         io.ReadCloser
	Size         int64
	Length       int64
	ContentRange string
}

// Store is the bucket (internal/platform/storage). It is never called inside a database
// transaction. A missing object is domain.ErrNotFound.
type Store interface {
	Put(ctx context.Context, key string, body io.Reader, size int64, contentType string) error
	Get(ctx context.Context, key, rng string) (Object, error)
	Delete(ctx context.Context, key string) error
	CanPresign() bool
	PresignGet(ctx context.Context, key, contentType, disposition string, ttl time.Duration) (string, error)
}

// Media is a file a provider is sending us.
type Media struct {
	Body io.ReadCloser
	// Filename and ContentType as the provider declares them; either may be "".
	Filename    string
	ContentType string
}

// Fetcher downloads the file of a customer from the provider of a connection. It returns
// domain.ErrMediaGone when the provider has no such file (no retry helps) and a
// *domain.TooLargeError when the provider says it is over a limit. It runs outside any
// database transaction, with the company in ctx.
type Fetcher interface {
	Fetch(ctx context.Context, connection uuid.UUID, ref string) (Media, error)
}

// Enqueuer queues, in the transaction of ctx, the download of an incoming file. accept is
// what the inbox took when the file arrived (spec 0029 §5.14).
type Enqueuer interface {
	Fetch(ctx context.Context, tenant, attachment, connection uuid.UUID, accept []domain.Kind) error
}

// Notifier announces, in the transaction of ctx, that a message changed (its attachment
// finished downloading or failed): the conversations module publishes message.updated.
type Notifier interface {
	MessageUpdated(ctx context.Context, conversation, message uuid.UUID) error
}

// ReadyHook hears, in the transaction of ctx, that a file of a message is ready: downloaded
// from its provider, or a visitor's upload sent in a message. The AI transcribes it (spec
// 0054).
type ReadyHook func(ctx context.Context, a domain.Attachment) error

// Deps are what the service needs.
type Deps struct {
	Tx       TxRunner
	Repo     Repository
	Store    Store // nil when S3 is not configured: attachments are off
	Fetchers Fetcher
	Jobs     Enqueuer
	Notifier Notifier
	// Ready is told of every file of a message that became ready; nil hears nothing.
	Ready  ReadyHook
	Clock  clock.Clock
	IDs    id.Generator
	Logger *slog.Logger
	// MaxBytes is the size limit of one file (ATTACHMENTS_MAX_MB).
	MaxBytes int64
	// TempDir holds files while they are checked; "" is the system default.
	TempDir string
	// SharedKey signs the shared links and PublicURL is where they hang (spec 0074); without
	// either, files are not shared.
	SharedKey []byte
	PublicURL string
}

// Service implements the use cases.
type Service struct {
	d Deps
	m *metrics
}

// NewService builds the service.
func NewService(d Deps) *Service {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Service{d: d, m: newMetrics()}
}

// UseFetcher sets the provider downloads (bootstrap, before any job runs).
func (s *Service) UseFetcher(f Fetcher) { s.d.Fetchers = f }

// UseReadyHook sets who hears that a file of a message is ready (bootstrap, before any job
// runs).
func (s *Service) UseReadyHook(h ReadyHook) { s.d.Ready = h }

// UseNotifier sets who announces changed messages (bootstrap, before any job runs).
func (s *Service) UseNotifier(n Notifier) { s.d.Notifier = n }

// MaxBytes is the size limit of one file.
func (s *Service) MaxBytes() int64 { return s.d.MaxBytes }

// Enabled reports whether files can be stored (S3 is configured).
func (s *Service) Enabled() bool { return s.d.Store != nil }
