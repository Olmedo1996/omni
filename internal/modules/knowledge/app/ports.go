// Package app holds the use cases of the knowledge base (spec 0041): writing articles and FAQs,
// adding web pages, cutting sources into chunks, embedding them with the company's model, and
// searching them for people and for the AI. A call to a provider or a web page never runs
// inside a database transaction.
package app

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/knowledge/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

// Actor is the person of a request in their active company.
type Actor struct {
	TenantID, UserID uuid.UUID
	// Manage says they may write the base (knowledge.manage).
	Manage bool
}

// Authorizer checks a request.
type Authorizer interface {
	// Manage needs knowledge.manage (admins and supervisors).
	Manage(ctx context.Context) (Actor, error)
	// Member is any member of the company.
	Member(ctx context.Context) (Actor, error)
}

// TxRunner opens the transaction of the company of ctx (*tx.Runner).
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// Filter narrows the list of sources.
type Filter struct {
	Kind   domain.Kind
	Status domain.Status
	Query  string
	// Live keeps only what agents may read (published articles and FAQs, ready pages).
	Live bool
}

// NewChunk is a chunk ready to store.
type NewChunk struct {
	ID       uuid.UUID
	Position int
	Content  string
	Hash     string
}

// Pending is a chunk without an embedding of the current model.
type Pending struct {
	ID      uuid.UUID
	Content string
	Hash    string
}

// Repository is the persistence of the module. Every method runs in the transaction of ctx,
// which belongs to one company.
type Repository interface {
	CountSources(ctx context.Context) (int, error)
	// InsertSource returns domain.ErrURLTaken for a page already added.
	InsertSource(ctx context.Context, s domain.Source) (domain.Source, error)
	// GetSource reads a source with its chunk counts for model (uuid.Nil: none embedded).
	GetSource(ctx context.Context, id uuid.UUID, model uuid.UUID) (domain.Source, error)
	// LockSource reads a source under its row lock.
	LockSource(ctx context.Context, id uuid.UUID) (domain.Source, error)
	ListSources(ctx context.Context, f Filter, model uuid.UUID) ([]domain.Source, error)
	// UpdateSource stores s at version (domain.ErrVersionConflict otherwise) and moves the
	// version on.
	UpdateSource(ctx context.Context, s domain.Source, version int32) (domain.Source, error)
	DeleteSource(ctx context.Context, id uuid.UUID) error

	// CountChunks counts the chunks of the company, leaving out those of a source.
	CountChunks(ctx context.Context, except uuid.UUID) (int, error)
	// ReplaceChunks replaces the chunks of a source with those cut from its version; a chunk
	// whose text did not change keeps its embedding.
	ReplaceChunks(ctx context.Context, source uuid.UUID, version int32, chunks []NewChunk) error
	// Claim takes chunks of live sources without an embedding of model that no other job
	// holds, so two jobs never embed the same ones.
	Claim(ctx context.Context, model uuid.UUID, limit int, now time.Time) ([]Pending, error)
	// Release gives back chunks that could not be embedded.
	Release(ctx context.Context, ids []uuid.UUID) error
	// SetEmbedding stores the embedding of a chunk when it still has the text of hash.
	SetEmbedding(ctx context.Context, chunk uuid.UUID, hash string, model uuid.UUID, vector []float32, at time.Time) error
	// TextSearch finds chunks of live sources by their words.
	TextSearch(ctx context.Context, query string, limit int) ([]domain.Match, error)
	// VectorSearch finds chunks of live sources closest to vector, among those embedded with model.
	VectorSearch(ctx context.Context, model uuid.UUID, vector []float32, limit int) ([]domain.Match, error)
	// TenantIDs are the companies that have chunks (runs without a company).
	TenantIDs(ctx context.Context) ([]uuid.UUID, error)
}

// Embedder is the AI module.
type Embedder interface {
	// Embed runs outside any transaction, with the company of ctx. reason is set, with a nil
	// error, when the AI is not available or the provider failed.
	Embed(ctx context.Context, key string, texts []string) (vectors [][]float32, model uuid.UUID, reason string, err error)
	// EmbeddingModel is the company's embedding model, in the transaction of ctx.
	EmbeddingModel(ctx context.Context) (uuid.UUID, bool, error)
}

// Page is what a fetch took from a web page.
type Page struct {
	Title, Text string
	// Failure is why it could not be taken (domain.Fail...).
	Failure string
}

// Fetcher reads a web page, outside any transaction.
type Fetcher interface {
	Fetch(ctx context.Context, url string) (Page, error)
}

// PDFText is the text taken from a PDF and how many pages it has.
type PDFText struct {
	Text  string
	Pages int
}

// PDFReader takes the text of an uploaded PDF (ADR-0049), outside any transaction. failure is
// set, with a nil error, when the file is not a readable PDF with text (domain.PDF...).
type PDFReader interface {
	Text(ctx context.Context, r io.Reader) (text PDFText, failure string, err error)
}

// Enqueuer queues jobs in the transaction of ctx (River InsertTx).
type Enqueuer interface {
	EnqueueIndex(ctx context.Context, tenant, source uuid.UUID, version int32) error
	EnqueueFetch(ctx context.Context, tenant, source uuid.UUID, version int32) error
	// EnqueueEmbed queues the embedding of the company's pending chunks.
	EnqueueEmbed(ctx context.Context, tenant uuid.UUID) error
}

// Publisher announces in the transaction of ctx that a source changed (its status or its
// embeddings), to the company.
type Publisher interface {
	SourceChanged(ctx context.Context, source uuid.UUID) error
}

// Deps are the ports every use case shares.
type Deps struct {
	Auth      Authorizer
	Tx        TxRunner
	Repo      Repository
	Embedder  Embedder
	Fetcher   Fetcher
	PDF       PDFReader
	Enqueuer  Enqueuer
	Publisher Publisher
	Clock     clock.Clock
	IDs       id.Generator
	Logger    *slog.Logger
}

// Service holds the use cases.
type Service struct{ d Deps }

// NewService returns the use cases over d.
func NewService(d Deps) *Service {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Service{d: d}
}

func (s *Service) now() time.Time { return s.d.Clock.Now() }
