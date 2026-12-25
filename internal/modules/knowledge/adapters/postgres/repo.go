// Package postgres implements the knowledge persistence port: sqlc for the sources and the
// chunks' text, and hand written queries for the embeddings (pgvector), which sqlc does not
// know. Every method runs in the transaction of the context (tx.From), so row level security
// applies.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Olmedo1996/omni/internal/modules/knowledge/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/knowledge/app"
	"github.com/Olmedo1996/omni/internal/modules/knowledge/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

// MaxDistance is the cosine distance past which a chunk is too far from a question to count
// as found by meaning.
const MaxDistance = 0.8

// Repo is the knowledge repository.
type Repo struct{}

var _ app.Repository = Repo{}

func run[T any](ctx context.Context, what string, fn func(ctx context.Context, q *sqlcgen.Queries, t pgx.Tx, tenant uuid.UUID) (T, error)) (T, error) {
	var zero T
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return zero, ptenancy.ErrNoTenant
	}
	t, err := tx.From(ctx)
	if err != nil {
		return zero, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	v, err := fn(ctx, sqlcgen.New(t), t, tenant)
	switch {
	case err == nil:
		return v, nil
	case errors.Is(err, pgx.ErrNoRows):
		return v, domain.ErrNotFound
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		switch pg.ConstraintName {
		case "knowledge_sources_url":
			return v, domain.ErrURLTaken
		case "knowledge_sources_slug", "knowledge_categories_tenant_id_slug_key", "help_centers_slug_key":
			return v, domain.ErrSlugTaken
		case "knowledge_categories_tenant_id_name_key":
			return v, &domain.ValidationError{Fields: []domain.FieldError{{Field: "name", Code: "taken"}}}
		}
	}
	return v, fmt.Errorf("knowledge: %s: %w", what, err)
}

// lim bounds a query's limit.
func lim(n int) int32 { return int32(min(max(n, 1), 1000)) } //nolint:gosec // bounded above

// lim32 is a chunk position, under domain.MaxChunks.
func lim32(n int) int32 { return int32(min(max(n, 0), domain.MaxChunks)) } //nolint:gosec // bounded above

func str(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func ptr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func model(m uuid.UUID) *uuid.UUID {
	if m == uuid.Nil {
		return nil
	}
	return &m
}

func toSource(r sqlcgen.KnowledgeSource) domain.Source {
	return domain.Source{
		ID: r.ID, Kind: domain.Kind(r.Kind), Title: r.Title, Body: r.Body, URL: r.Url, FileName: r.FileName, Status: domain.Status(r.Status),
		Failure: str(r.Failure), FetchedAt: r.FetchedAt, Version: r.Version, CreatedBy: r.CreatedBy, UpdatedBy: r.UpdatedBy,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, Public: r.Public, CategoryID: r.CategoryID, Slug: str(r.Slug),
		PreviousSlug: str(r.PreviousSlug),
	}
}

// CountSources implements app.Repository.
func (Repo) CountSources(ctx context.Context) (int, error) {
	return run(ctx, "count sources", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (int, error) {
		n, err := q.CountSources(ctx, tenant)
		return int(n), err
	})
}

// InsertSource implements app.Repository.
func (Repo) InsertSource(ctx context.Context, s domain.Source) (domain.Source, error) {
	return run(ctx, "insert source", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (domain.Source, error) {
		r, err := q.InsertSource(ctx, sqlcgen.InsertSourceParams{
			ID: s.ID, TenantID: tenant, Kind: string(s.Kind), Title: s.Title, Body: s.Body, Url: s.URL, FileName: s.FileName,
			Status: string(s.Status), Failure: ptr(s.Failure), FetchedAt: s.FetchedAt, CreatedBy: s.CreatedBy,
			UpdatedBy: s.UpdatedBy, Now: s.CreatedAt,
		})
		return toSource(r), err
	})
}

// GetSource implements app.Repository.
func (Repo) GetSource(ctx context.Context, id, m uuid.UUID) (domain.Source, error) {
	return run(ctx, "get source", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (domain.Source, error) {
		r, err := q.GetSource(ctx, sqlcgen.GetSourceParams{TenantID: tenant, ID: id, Model: model(m)})
		out := toSource(sqlcgen.KnowledgeSource{
			ID: r.ID, TenantID: r.TenantID, Kind: r.Kind, Title: r.Title, Body: r.Body, Url: r.Url, Status: r.Status,
			Failure: r.Failure, FetchedAt: r.FetchedAt, Version: r.Version, CreatedBy: r.CreatedBy, UpdatedBy: r.UpdatedBy,
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, FileName: r.FileName, Public: r.Public, CategoryID: r.CategoryID,
			Slug: r.Slug, PreviousSlug: r.PreviousSlug,
		})
		out.Chunks, out.Embedded = int(r.Chunks), int(r.Embedded)
		return out, err
	})
}

// LockSource implements app.Repository.
func (Repo) LockSource(ctx context.Context, id uuid.UUID) (domain.Source, error) {
	return run(ctx, "lock source", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (domain.Source, error) {
		r, err := q.LockSource(ctx, sqlcgen.LockSourceParams{TenantID: tenant, ID: id})
		return toSource(r), err
	})
}

// escapeLike escapes the wildcards of LIKE.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// ListSources implements app.Repository.
func (Repo) ListSources(ctx context.Context, f app.Filter, m uuid.UUID) ([]domain.Source, error) {
	return run(ctx, "list sources", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) ([]domain.Source, error) {
		p := sqlcgen.ListSourcesParams{TenantID: tenant, Model: model(m), Live: f.Live, Kind: ptr(string(f.Kind)), Status: ptr(string(f.Status)),
			Category: f.Category}
		if f.Public != nil {
			p.Public = pgtype.Bool{Bool: *f.Public, Valid: true}
		}
		if q := strings.TrimSpace(f.Query); q != "" {
			c := "%" + escapeLike(q) + "%"
			p.Contains = &c
		}
		rows, err := q.ListSources(ctx, p)
		if err != nil {
			return nil, err
		}
		out := make([]domain.Source, len(rows))
		for i, r := range rows {
			out[i] = toSource(sqlcgen.KnowledgeSource{
				ID: r.ID, TenantID: r.TenantID, Kind: r.Kind, Title: r.Title, Body: r.Body, Url: r.Url, Status: r.Status,
				Failure: r.Failure, FetchedAt: r.FetchedAt, Version: r.Version, CreatedBy: r.CreatedBy, UpdatedBy: r.UpdatedBy,
				CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, FileName: r.FileName, Public: r.Public, CategoryID: r.CategoryID, Slug: r.Slug,
			})
			out[i].Chunks, out[i].Embedded = int(r.Chunks), int(r.Embedded)
		}
		return out, nil
	})
}

// UpdateSource implements app.Repository.
func (Repo) UpdateSource(ctx context.Context, s domain.Source, version int32) (domain.Source, error) {
	out, err := run(ctx, "update source", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (domain.Source, error) {
		r, err := q.UpdateSource(ctx, sqlcgen.UpdateSourceParams{
			TenantID: tenant, ID: s.ID, Version: version, Title: s.Title, Body: s.Body, FileName: s.FileName, Status: string(s.Status),
			Failure: ptr(s.Failure), FetchedAt: s.FetchedAt, UpdatedBy: s.UpdatedBy, Now: s.UpdatedAt,
			Public: s.Public, CategoryID: s.CategoryID, Slug: ptr(s.Slug), PreviousSlug: ptr(s.PreviousSlug),
		})
		return toSource(r), err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return out, domain.ErrVersionConflict
	}
	return out, err
}

// DeleteSource implements app.Repository.
func (Repo) DeleteSource(ctx context.Context, id uuid.UUID) error {
	_, err := run(ctx, "delete source", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (struct{}, error) {
		n, err := q.DeleteSource(ctx, sqlcgen.DeleteSourceParams{TenantID: tenant, ID: id})
		if err == nil && n == 0 {
			err = domain.ErrNotFound
		}
		return struct{}{}, err
	})
	return err
}

// HasPendingChunks implements app.Repository.
func (Repo) HasPendingChunks(ctx context.Context, model uuid.UUID) (bool, error) {
	return run(ctx, "pending chunks", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (bool, error) {
		return q.HasPendingChunks(ctx, sqlcgen.HasPendingChunksParams{TenantID: tenant, Model: model})
	})
}

// CountChunks implements app.Repository.
func (Repo) CountChunks(ctx context.Context, except uuid.UUID) (int, error) {
	return run(ctx, "count chunks", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (int, error) {
		n, err := q.CountChunks(ctx, sqlcgen.CountChunksParams{TenantID: tenant, ExceptSource: except})
		return int(n), err
	})
}

// ReplaceChunks implements app.Repository.
func (Repo) ReplaceChunks(ctx context.Context, source uuid.UUID, version int32, chunks []app.NewChunk) error {
	_, err := run(ctx, "replace chunks", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (struct{}, error) {
		p := sqlcgen.ReplaceChunksParams{
			TenantID: tenant, SourceID: source, SourceVersion: version, Ids: make([]uuid.UUID, len(chunks)),
			Positions: make([]int32, len(chunks)), Contents: make([]string, len(chunks)), Hashes: make([]string, len(chunks)),
		}
		for i, c := range chunks {
			p.Ids[i], p.Positions[i], p.Contents[i], p.Hashes[i] = c.ID, lim32(c.Position), c.Content, c.Hash
		}
		return struct{}{}, q.ReplaceChunks(ctx, p)
	})
	return err
}

// ClaimStale is how old a claim is before another job may take the chunk.
const ClaimStale = 10 * time.Minute

// Claim implements app.Repository.
func (Repo) Claim(ctx context.Context, m uuid.UUID, limit int, now time.Time) ([]app.Pending, error) {
	return run(ctx, "claim chunks", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) ([]app.Pending, error) {
		rows, err := q.ClaimChunks(ctx, sqlcgen.ClaimChunksParams{TenantID: tenant, Model: m, Max: lim(limit), Now: now, Stale: now.Add(-ClaimStale)})
		if err != nil {
			return nil, err
		}
		out := make([]app.Pending, len(rows))
		for i, r := range rows {
			out[i] = app.Pending{ID: r.ID, Content: r.Content, Hash: r.ContentHash}
		}
		return out, nil
	})
}

// Release implements app.Repository.
func (Repo) Release(ctx context.Context, ids []uuid.UUID) error {
	_, err := run(ctx, "release chunks", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.ReleaseChunks(ctx, sqlcgen.ReleaseChunksParams{TenantID: tenant, Ids: ids})
	})
	return err
}

// literal writes a vector as pgvector's text form, [1,2,3].
func literal(v []float32) string {
	var b strings.Builder
	b.Grow(len(v) * 10)
	b.WriteByte('[')
	for i, x := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(x), 'g', -1, 32))
	}
	b.WriteByte(']')
	return b.String()
}

// SetEmbedding implements app.Repository.
func (Repo) SetEmbedding(ctx context.Context, chunk uuid.UUID, hash string, m uuid.UUID, vector []float32, at time.Time) error {
	_, err := run(ctx, "set embedding", func(ctx context.Context, _ *sqlcgen.Queries, t pgx.Tx, tenant uuid.UUID) (struct{}, error) {
		_, err := t.Exec(ctx, `UPDATE knowledge_chunks SET embedding = $1::text::vector, embedding_model_id = $2, embedded_at = $3, claimed_at = NULL
			WHERE tenant_id = $4 AND id = $5 AND content_hash = $6`, literal(vector), m, at, tenant, chunk, hash)
		return struct{}{}, err
	})
	return err
}

// TextSearch implements app.Repository.
func (r Repo) TextSearch(ctx context.Context, query string, limit int) ([]domain.Match, error) {
	return r.textSearch(ctx, query, limit, false)
}

func (Repo) textSearch(ctx context.Context, query string, limit int, public bool) ([]domain.Match, error) {
	ts := domain.TSQuery(query)
	if ts == "" {
		return nil, nil
	}
	return run(ctx, "text search", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) ([]domain.Match, error) {
		rows, err := q.TextSearch(ctx, sqlcgen.TextSearchParams{TenantID: tenant, Tsquery: ts, Max: lim(limit), PublicOnly: public})
		if err != nil {
			return nil, err
		}
		out := make([]domain.Match, len(rows))
		for i, r := range rows {
			out[i] = domain.Match{ChunkID: r.ID, SourceID: r.SourceID, Kind: domain.Kind(r.Kind), Title: r.Title, URL: r.Url,
				Content: r.Content, Slug: r.Slug, By: domain.ByText}
		}
		return out, nil
	})
}

// VectorSearch implements app.Repository: an exact cosine search over the company's chunks
// embedded with the model (spec 0041 keeps them under 20 000, so no approximate index).
func (r Repo) VectorSearch(ctx context.Context, m uuid.UUID, vector []float32, limit int) ([]domain.Match, error) {
	return r.vectorSearch(ctx, m, vector, limit, false)
}

func (Repo) vectorSearch(ctx context.Context, m uuid.UUID, vector []float32, limit int, public bool) ([]domain.Match, error) {
	if len(vector) == 0 {
		return nil, nil
	}
	return run(ctx, "vector search", func(ctx context.Context, _ *sqlcgen.Queries, t pgx.Tx, tenant uuid.UUID) ([]domain.Match, error) {
		rows, err := t.Query(ctx, `
			WITH q AS (SELECT $3::text::vector AS v)
			SELECT c.id, c.source_id, s.kind, s.title, s.url, c.content, coalesce(s.slug, '')
			FROM knowledge_chunks c
			JOIN knowledge_sources s ON s.tenant_id = c.tenant_id AND s.id = c.source_id, q
			WHERE c.tenant_id = $1 AND c.embedding_model_id = $2 AND s.status IN ('published', 'ready')
			  AND vector_dims(c.embedding) = $4 AND (c.embedding <=> q.v) < $5
			  AND (NOT $7::boolean OR (s.public AND s.status = 'published'))
			ORDER BY c.embedding <=> q.v, c.id
			LIMIT $6`, tenant, m, literal(vector), len(vector), MaxDistance, limit, public)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, func(r pgx.CollectableRow) (domain.Match, error) {
			var x domain.Match
			var kind string
			err := r.Scan(&x.ChunkID, &x.SourceID, &kind, &x.Title, &x.URL, &x.Content, &x.Slug)
			x.Kind, x.By = domain.Kind(kind), domain.BySemantic
			return x, err
		})
	})
}

// TenantIDs implements app.Repository; it runs without a company.
func (Repo) TenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	ids, err := sqlcgen.New(t).ListTenantIDsWithChunks(ctx)
	if err != nil {
		return nil, fmt.Errorf("knowledge: tenant ids: %w", err)
	}
	return ids, nil
}
