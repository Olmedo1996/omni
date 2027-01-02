// Package attachments is the public API of the attachments module (spec 0029): files that
// agents, visitors and customers send in a conversation, stored in S3. Other modules import
// only this package; the conversations, channels and webchat modules reach it through ports
// wired in bootstrap.
package attachments

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/netip"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	ahttp "github.com/Olmedo1996/omni/internal/modules/attachments/adapters/http"
	ajobs "github.com/Olmedo1996/omni/internal/modules/attachments/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/attachments/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/attachments/app"
	"github.com/Olmedo1996/omni/internal/modules/attachments/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	"github.com/Olmedo1996/omni/internal/platform/storage"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Types other modules use.
type (
	// Attachment is one file of a conversation.
	Attachment = domain.Attachment
	// Kind is the class of a file: image, audio, video, document or archive.
	Kind = domain.Kind
	// UploadInput is a file an agent or a visitor uploads before sending it.
	UploadInput = app.UploadInput
	// LinkInput ties uploads to a new message.
	LinkInput = app.LinkInput
	// IncomingFile is a file a customer sent through a provider.
	IncomingFile = app.IncomingFile
	// IncomingInput is the files of a message that just arrived.
	IncomingInput = app.IncomingInput
	// Content is how to answer a download.
	Content = app.Content
	// Object is a stored file being read.
	Object = app.Object
	// Media is a file a provider is sending us.
	Media = app.Media
	// Fetcher downloads a customer's file from the provider of a connection.
	Fetcher = app.Fetcher
	// Notifier announces that a message changed.
	Notifier = app.Notifier
	// TooLargeError carries the limit a file went over.
	TooLargeError = domain.TooLargeError
)

// Kinds of file.
const (
	KindImage    = domain.KindImage
	KindAudio    = domain.KindAudio
	KindVideo    = domain.KindVideo
	KindDocument = domain.KindDocument
	KindArchive  = domain.KindArchive
)

// Who uploaded a file, states and failure reasons.
const (
	ByUser                = domain.ByUser
	ByVisitor             = domain.ByVisitor
	ByProvider            = domain.ByProvider
	StatusPending         = domain.StatusPending
	StatusReady           = domain.StatusReady
	StatusFailed          = domain.StatusFailed
	ReasonTooLarge        = domain.ReasonTooLarge
	ReasonTypeNotAllowed  = domain.ReasonTypeNotAllowed
	ReasonUnavailable     = domain.ReasonUnavailable
	ReasonKindNotAccepted = domain.ReasonKindNotAccepted
	MaxPerMessage         = domain.MaxPerMessage
)

// Errors of the module.
var (
	ErrNotFound           = domain.ErrNotFound
	ErrTooLarge           = domain.ErrTooLarge
	ErrTypeNotAllowed     = domain.ErrTypeNotAllowed
	ErrKindNotAccepted    = domain.ErrKindNotAccepted
	ErrNotAvailable       = domain.ErrNotAvailable
	ErrNotReady           = domain.ErrNotReady
	ErrTooMany            = domain.ErrTooMany
	ErrEmpty              = domain.ErrEmpty
	ErrStorageUnavailable = domain.ErrStorageUnavailable
	ErrMediaGone          = domain.ErrMediaGone
	ErrNoSharing          = domain.ErrNoSharing
)

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter = ajobs.Inserter

// Deps are what the module needs.
type Deps struct {
	Pool   *pgxpool.Pool
	Logger *slog.Logger
	// Store is the bucket; nil turns attachments off (uploads answer 503, incoming files
	// are recorded as unavailable).
	Store *storage.Store
	Jobs  Inserter
	// Fetcher downloads customers' files; Notifier announces changed messages. Both may
	// also be set later with UseFetcher and UseNotifier.
	Fetcher  Fetcher
	Notifier Notifier
	// MaxBytes is the size limit of one file (ATTACHMENTS_MAX_MB).
	MaxBytes int64
	Clock    clock.Clock
	// Secret is the server's secret (the shared links' key comes from it) and PublicURL the
	// public address of omni, without trailing slash (spec 0074).
	Secret    []byte
	PublicURL string
}

// Module wires the use cases and adapters of attachments.
type Module struct {
	svc    *app.Service
	logger *slog.Logger
}

// New wires the module.
func New(d Deps) *Module {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	ad := app.Deps{
		Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{}, Jobs: ajobs.Enqueuer{Jobs: d.Jobs},
		Fetchers: d.Fetcher, Notifier: d.Notifier, Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger,
		MaxBytes: d.MaxBytes, PublicURL: d.PublicURL,
	}
	if len(d.Secret) > 0 {
		ad.SharedKey = domain.SharedKey(d.Secret)
	}
	if d.Store != nil {
		ad.Store = store{d.Store}
	}
	return &Module{svc: app.NewService(ad), logger: d.Logger}
}

// UseFetcher sets the provider downloads (bootstrap, once the channels exist).
func (m *Module) UseFetcher(f Fetcher) { m.svc.UseFetcher(f) }

// UseNotifier sets who announces changed messages (bootstrap, once conversations exists).
func (m *Module) UseNotifier(n Notifier) { m.svc.UseNotifier(n) }

// Enabled reports whether files can be stored (S3 is configured).
func (m *Module) Enabled() bool { return m.svc.Enabled() }

// MaxBytes is the size limit of one file.
func (m *Module) MaxBytes() int64 { return m.svc.MaxBytes() }

// Upload checks a file, stores it and records it as a ready upload without a message.
func (m *Module) Upload(ctx context.Context, in UploadInput) (Attachment, error) {
	return m.svc.Upload(ctx, in)
}

// Link ties uploads to a new message in the transaction of ctx (see app.Service.Link).
func (m *Module) Link(ctx context.Context, in LinkInput) ([]Attachment, error) {
	return m.svc.Link(ctx, in)
}

// CreateIncoming records the files of an incoming message in the transaction of ctx and
// queues their download.
func (m *Module) CreateIncoming(ctx context.Context, in IncomingInput) ([]Attachment, error) {
	return m.svc.CreateIncoming(ctx, in)
}

// ForMessages returns the attachments of the messages, in the transaction of ctx.
func (m *Module) ForMessages(ctx context.Context, tenant uuid.UUID, messages []uuid.UUID) (map[uuid.UUID][]Attachment, error) {
	return m.svc.ForMessages(ctx, tenant, messages)
}

// RemoveForMessage deletes the files of a message the team took back (spec 0055), in the
// transaction of ctx.
func (m *Module) RemoveForMessage(ctx context.Context, tenant, message uuid.UUID) error {
	return m.svc.RemoveForMessage(ctx, tenant, message)
}

// RemoveFiles deletes files of a message a person hid by hand (spec 0066 §4.5), in the
// transaction of ctx, and returns how many were the message's.
func (m *Module) RemoveFiles(ctx context.Context, tenant, message uuid.UUID, ids []uuid.UUID) (int64, error) {
	return m.svc.RemoveFiles(ctx, tenant, message, ids)
}

// Open prepares the download of an attachment; check says whether the person may see it.
func (m *Module) Open(ctx context.Context, tenant, id uuid.UUID, rng string, check func(ctx context.Context, a Attachment) error) (Content, error) {
	return m.svc.Open(ctx, tenant, id, rng, check)
}

// Get is an attachment of the company, in the transaction of ctx; domain ErrNotFound when the
// company has none with that id.
func (m *Module) Get(ctx context.Context, tenant, id uuid.UUID) (Attachment, error) {
	return m.svc.Get(ctx, tenant, id)
}

// UseReadyHook sets who hears, in the transaction of ctx, that a file of a message is ready
// (bootstrap, once the AI exists).
func (m *Module) UseReadyHook(h func(ctx context.Context, a Attachment) error) {
	m.svc.UseReadyHook(h)
}

// Read gives a ready attachment and its file, for sending it to a provider.
func (m *Module) Read(ctx context.Context, tenant, id uuid.UUID) (Attachment, Object, error) {
	return m.svc.Read(ctx, tenant, id)
}

// MarkSent keeps the provider's id of a file that was sent.
func (m *Module) MarkSent(ctx context.Context, tenant, id uuid.UUID, providerMessageID string) error {
	return m.svc.MarkSent(ctx, tenant, id, providerMessageID)
}

// IsSentFile reports, in the transaction of ctx, whether a file was sent with that provider
// message id.
func (m *Module) IsSentFile(ctx context.Context, tenant uuid.UUID, providerMessageID string) (bool, error) {
	return m.svc.IsSentFile(ctx, tenant, providerMessageID)
}

// Sweep deletes old unsent uploads and the files of deleted attachments (the hourly job).
func (m *Module) Sweep(ctx context.Context) (int64, error) { return m.svc.Sweep(ctx) }

// AddWorkers registers the download and the sweep.
func (m *Module) AddWorkers(ws *jobs.Workers) { ajobs.AddWorkers(ws, m.svc) }

// PeriodicJobs are the module's scheduled jobs: the sweep.
func PeriodicJobs() []*river.PeriodicJob { return []*river.PeriodicJob{ajobs.SweepPeriodicJob()} }

// store adapts the bucket to the app.Store port.
type store struct{ s *storage.Store }

func (s store) Put(ctx context.Context, key string, body io.Reader, size int64, contentType string) error {
	return s.s.Put(ctx, key, body, size, contentType)
}

func (s store) Get(ctx context.Context, key, rng string) (app.Object, error) {
	o, err := s.s.Get(ctx, key, rng)
	if errors.Is(err, storage.ErrNotFound) {
		return app.Object{}, domain.ErrNotFound
	}
	if err != nil {
		return app.Object{}, err
	}
	return app.Object{Body: o.Body, Size: o.Size, Length: o.Length, ContentRange: o.ContentRange}, nil
}

func (s store) Delete(ctx context.Context, key string) error { return s.s.Delete(ctx, key) }

func (s store) CanPresign() bool { return s.s.CanPresign() }

func (s store) PresignGet(ctx context.Context, key, contentType, disposition string, ttl time.Duration) (string, error) {
	return s.s.PresignGet(ctx, key, contentType, disposition, ttl)
}

// Detect returns the type and kind of a file from its first bytes and its name (spec 0029
// §5.3), or ErrTypeNotAllowed.
func Detect(head []byte, filename string) (string, Kind, error) { return app.Detect(head, filename) }

// Access is how the panel routes check the signed-in agent (implemented in bootstrap over
// the tenancy and conversations modules).
type Access = ahttp.Conversations

// Limiter spends one event of a rate limit policy for a value.
type Limiter = ahttp.Limiter

// PolicyUpload is the rate limit policy of uploads, per person.
const PolicyUpload = ahttp.PolicyUpload

// PolicyShared is the rate limit policy of the shared links, per client IP (spec 0074).
const PolicyShared = ahttp.PolicyShared

// RateLimits are the rate limit policies of the module.
func RateLimits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{
		PolicyUpload:       {Rate: ahttp.UploadLimit.Rate, Period: ahttp.UploadLimit.Period},
		ahttp.PolicyShared: ahttp.SharedLimit,
	}
}

// Routes returns the panel routes (spec 0029 §7): uploads, downloads and the limits.
// mapTilesURL is the tile template of the dashboard map ("" = no map).
func (m *Module) Routes(access Access, limiter Limiter, mapTilesURL string) func(chi.Router) {
	s := &ahttp.Server{UC: m.svc, Conversations: access, Limiter: limiter, MapTilesURL: mapTilesURL, Logger: m.logger}
	return s.Mount
}

// CanShare reports whether files can be shared by a link (spec 0074).
func (m *Module) CanShare() bool { return m.svc.CanShare() }

// Ready is a ready attachment without its file, outside any transaction of the caller.
func (m *Module) Ready(ctx context.Context, tenant, id uuid.UUID) (Attachment, error) {
	return m.svc.Ready(ctx, tenant, id)
}

// SharedLink is a public address of one file that works a few minutes (spec 0074).
func (m *Module) SharedLink(tenant, id uuid.UUID) (string, error) {
	return m.svc.SharedLink(tenant, id)
}

// SharedRoutes returns the public route of the shared links; limiter caps it per client IP.
func (m *Module) SharedRoutes(limiter Limiter, trusted []netip.Prefix) func(chi.Router) {
	p := &ahttp.Shared{UC: m.svc, Limiter: limiter, TrustedProxies: trusted, Logger: m.logger}
	return p.Mount
}

// FilePart reads a multipart/form-data upload up to its part named file.
func FilePart(w http.ResponseWriter, r *http.Request, maxBytes int64) (*multipart.Part, error) {
	return ahttp.FilePart(w, r, maxBytes)
}

// Serve answers a download prepared by Open.
func (m *Module) Serve(w http.ResponseWriter, r *http.Request, c Content) {
	ahttp.ServeContent(w, r, c, m.logger)
}

// ToHTTP turns the errors of the module into problems (codes of spec 0029 §7).
func ToHTTP(err error) error { return ahttp.ToHTTP(err) }
