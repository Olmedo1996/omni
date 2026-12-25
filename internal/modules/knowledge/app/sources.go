package app

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/knowledge/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// checkJob refuses a job whose company is not the one of its metadata (written by InsertTx).
func checkJob(ctx context.Context, tenant uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenant {
		return domain.ErrJobTenantMismatch
	}
	return nil
}

// Change is an edit of a source at the version read. Nil fields stay.
type Change struct {
	Title   *string
	Body    *string
	Publish *bool
	// Public, Category (with SetCategory; nil takes it out of its category) and Slug place an
	// article or FAQ in the help center (spec 0049).
	Public      *bool
	SetCategory bool
	Category    *uuid.UUID
	Slug        *string
	Version     int32
}

// helpChange applies the help center fields of c to next, an article or FAQ being saved.
func (s *Service) helpChange(ctx context.Context, cur domain.Source, next *domain.Source, c Change) error {
	if c.Public == nil && !c.SetCategory && c.Slug == nil {
		return nil
	}
	if cur.Kind != domain.KindArticle && cur.Kind != domain.KindFAQ {
		return &domain.ValidationError{Fields: []domain.FieldError{{Field: "public", Code: "kind"}}}
	}
	if c.Public != nil {
		if *c.Public && next.Status != domain.StatusPublished {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "public", Code: "not_published"}}}
		}
		next.Public = *c.Public
	}
	if c.SetCategory {
		if c.Category != nil {
			if _, err := s.d.Repo.LockCategory(ctx, *c.Category); errors.Is(err, domain.ErrNotFound) {
				return &domain.ValidationError{Fields: []domain.FieldError{{Field: "category_id", Code: "not_found"}}}
			} else if err != nil {
				return err
			}
		}
		next.CategoryID = c.Category
	}
	slug := next.Slug
	if c.Slug != nil {
		slug = strings.TrimSpace(*c.Slug)
		if code := domain.CheckSlug(slug, domain.MaxSourceSlug); code != "" {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "slug", Code: code}}}
		}
		taken, err := s.d.Repo.SourceSlugTaken(ctx, cur.ID, slug)
		if err != nil {
			return err
		}
		if taken {
			return domain.ErrSlugTaken
		}
	} else if slug == "" && next.Public {
		var err error
		if slug, err = s.freeSourceSlug(ctx, cur.ID, next.Title); err != nil {
			return err
		}
	}
	if slug != cur.Slug && cur.Slug != "" {
		next.PreviousSlug = cur.Slug
	}
	next.Slug = slug
	return nil
}

// freeSourceSlug is an address made of title that no other source has, with a number when
// the plain one is taken.
func (s *Service) freeSourceSlug(ctx context.Context, id uuid.UUID, title string) (string, error) {
	base := domain.Slugify(title, domain.MaxSourceSlug)
	if base == "" {
		base = "articulo"
	}
	for n := 1; n <= 50; n++ {
		slug := base
		if n > 1 {
			slug = domain.WithSuffix(base, n, domain.MaxSourceSlug)
		}
		taken, err := s.d.Repo.SourceSlugTaken(ctx, id, slug)
		if err != nil || !taken {
			return slug, err
		}
	}
	return domain.WithSuffix(base, int(s.d.IDs.New().ID()%1_000_000), domain.MaxSourceSlug), nil
}

// currentModel is the company's embedding model, uuid.Nil without one.
func (s *Service) currentModel(ctx context.Context) (uuid.UUID, error) {
	m, ok, err := s.d.Embedder.EmbeddingModel(ctx)
	if err != nil || !ok {
		return uuid.Nil, err
	}
	return m, nil
}

// ListSources lists the sources of the company, and says whether it chose an embedding
// model. A member without knowledge.manage sees only what is live.
func (s *Service) ListSources(ctx context.Context, f Filter) ([]domain.Source, bool, error) {
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return nil, false, err
	}
	if !a.Manage {
		f.Live = true
	}
	var out []domain.Source
	var m uuid.UUID
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if m, err = s.currentModel(ctx); err != nil {
			return err
		}
		out, err = s.d.Repo.ListSources(ctx, f, m)
		return err
	})
	return out, m != uuid.Nil, err
}

// GetSource reads one source; a member without knowledge.manage reads only what is live.
func (s *Service) GetSource(ctx context.Context, id uuid.UUID) (domain.Source, error) {
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return domain.Source{}, err
	}
	var out domain.Source
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		m, err := s.currentModel(ctx)
		if err != nil {
			return err
		}
		out, err = s.d.Repo.GetSource(ctx, id, m)
		return err
	})
	if err == nil && !a.Manage && !out.Status.Live() {
		return domain.Source{}, domain.ErrNotFound
	}
	return out, err
}

// CreateSource adds an article, a FAQ or a web page. A published article or FAQ is cut into
// chunks by a job; a page is fetched by one.
func (s *Service) CreateSource(ctx context.Context, f domain.Fields) (domain.Source, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Source{}, err
	}
	if f.Kind == domain.KindPDF {
		// A PDF is uploaded as a file (CreatePDF), never sent as text.
		return domain.Source{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "kind", Code: "upload"}}}
	}
	return s.create(ctx, a, f)
}

// create checks f and adds the source of a, with its job, in one transaction.
func (s *Service) create(ctx context.Context, a Actor, f domain.Fields) (domain.Source, error) {
	f, err := f.Normalize()
	if err != nil {
		return domain.Source{}, err
	}
	now := s.now()
	src := domain.Source{
		ID: s.d.IDs.New(), Kind: f.Kind, Title: f.Title, Body: f.Body, URL: f.URL, FileName: f.FileName, Status: f.Initial(),
		Version: 1, CreatedBy: &a.UserID, UpdatedBy: &a.UserID, CreatedAt: now, UpdatedAt: now,
	}
	if src.Kind == domain.KindPage {
		src.Title = src.URL // until the page says its own
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		n, err := s.d.Repo.CountSources(ctx)
		if err != nil {
			return err
		}
		if n >= domain.MaxSources {
			return domain.ErrLimit
		}
		if err := s.checkChunks(ctx, src); err != nil {
			return err
		}
		if src, err = s.d.Repo.InsertSource(ctx, src); err != nil {
			return err
		}
		if err := s.d.Publisher.SourceChanged(ctx, src.ID); err != nil {
			return err
		}
		return s.queue(ctx, a.TenantID, src)
	})
	if err == nil {
		s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "knowledge source created", slog.String("source_id", src.ID.String()),
			slog.String("kind", string(src.Kind)), slog.String("user_id", a.UserID.String()))
	}
	return src, err
}

// UpdateSource changes the title, text or status of an article or FAQ at the version read; a
// page takes no edits (it is fetched again with Refresh).
func (s *Service) UpdateSource(ctx context.Context, id uuid.UUID, c Change) (domain.Source, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Source{}, err
	}
	var out domain.Source
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.LockSource(ctx, id)
		if err != nil {
			return err
		}
		if cur.Kind == domain.KindPage {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "kind", Code: "page"}}}
		}
		if cur.Kind == domain.KindPDF && c.Body != nil {
			// The text of a PDF comes from its file: another file replaces it (ReplacePDF).
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "body", Code: "pdf"}}}
		}
		if cur.Version != c.Version {
			return domain.ErrVersionConflict
		}
		f := domain.Fields{Kind: cur.Kind, Title: cur.Title, Body: cur.Body, FileName: cur.FileName, Publish: cur.Status == domain.StatusPublished}
		if c.Title != nil {
			f.Title = *c.Title
		}
		if c.Body != nil {
			f.Body = *c.Body
		}
		if c.Publish != nil {
			f.Publish = *c.Publish
		}
		if f, err = f.Normalize(); err != nil {
			return err
		}
		next := cur
		next.Title, next.Body, next.FileName, next.Status = f.Title, f.Body, f.FileName, f.Initial()
		next.UpdatedBy, next.UpdatedAt = &a.UserID, s.now()
		if err := s.helpChange(ctx, cur, &next, c); err != nil {
			return err
		}
		if err := s.checkChunks(ctx, next); err != nil {
			return err
		}
		if out, err = s.d.Repo.UpdateSource(ctx, next, cur.Version); err != nil {
			return err
		}
		if err := s.d.Publisher.SourceChanged(ctx, out.ID); err != nil {
			return err
		}
		return s.queue(ctx, a.TenantID, out)
	})
	return out, err
}

// DeleteSource removes a source and its chunks.
func (s *Service) DeleteSource(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return err
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.d.Repo.LockSource(ctx, id); err != nil {
			return err
		}
		if err := s.d.Repo.DeleteSource(ctx, id); err != nil {
			return err
		}
		return s.d.Publisher.SourceChanged(ctx, id)
	})
	if err == nil {
		s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "knowledge source deleted", slog.String("source_id", id.String()),
			slog.String("user_id", a.UserID.String()))
	}
	return err
}

// Refresh fetches a page again.
func (s *Service) Refresh(ctx context.Context, id uuid.UUID) (domain.Source, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Source{}, err
	}
	var out domain.Source
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.LockSource(ctx, id)
		if err != nil {
			return err
		}
		if cur.Kind != domain.KindPage {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "kind", Code: "not_page"}}}
		}
		if cur.Status == domain.StatusFetching {
			out = cur // a fetch is already queued
			return nil
		}
		next := cur
		next.Status, next.Failure, next.UpdatedBy, next.UpdatedAt = domain.StatusFetching, "", &a.UserID, s.now()
		if out, err = s.d.Repo.UpdateSource(ctx, next, cur.Version); err != nil {
			return err
		}
		if err := s.d.Publisher.SourceChanged(ctx, out.ID); err != nil {
			return err
		}
		return s.d.Enqueuer.EnqueueFetch(ctx, a.TenantID, out.ID, out.Version)
	})
	return out, err
}

// checkChunks keeps the company under MaxChunks with the chunks src would have.
func (s *Service) checkChunks(ctx context.Context, src domain.Source) error {
	if !src.Status.Live() {
		return nil
	}
	n, err := s.d.Repo.CountChunks(ctx, src.ID)
	if err != nil {
		return err
	}
	if n+len(domain.Chunks(src.Title, src.Body)) > domain.MaxChunks {
		return domain.ErrLimit
	}
	return nil
}

// queue starts what a source needs after a change: its fetch, or cutting it into chunks.
func (s *Service) queue(ctx context.Context, tenant uuid.UUID, src domain.Source) error {
	if src.Kind == domain.KindPage {
		if src.Status == domain.StatusFetching {
			return s.d.Enqueuer.EnqueueFetch(ctx, tenant, src.ID, src.Version)
		}
		return nil
	}
	return s.d.Enqueuer.EnqueueIndex(ctx, tenant, src.ID, src.Version)
}

// Index cuts a source into chunks at its version (the job of a change). A newer version, or a
// source that is gone, makes it do nothing; a draft has no chunks.
func (s *Service) Index(ctx context.Context, tenant, id uuid.UUID, version int32) error {
	if err := checkJob(ctx, tenant); err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		src, err := s.d.Repo.LockSource(ctx, id)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if src.Version != version {
			return nil
		}
		if err := s.replace(ctx, src); err != nil {
			return err
		}
		if err := s.d.Publisher.SourceChanged(ctx, src.ID); err != nil {
			return err
		}
		return s.d.Enqueuer.EnqueueEmbed(ctx, tenant)
	})
}

// replace stores the chunks of src (none when it is not live).
func (s *Service) replace(ctx context.Context, src domain.Source) error {
	var chunks []NewChunk
	if src.Status.Live() {
		for i, c := range domain.Chunks(src.Title, src.Body) {
			chunks = append(chunks, NewChunk{ID: s.d.IDs.New(), Position: i, Content: c, Hash: domain.Hash(c)})
		}
	}
	return s.d.Repo.ReplaceChunks(ctx, src.ID, src.Version, chunks)
}

// Fetch reads a page outside any transaction and keeps its text, or why it failed (the job of
// an added or refreshed page). A newer version makes it do nothing.
func (s *Service) Fetch(ctx context.Context, tenant, id uuid.UUID, version int32) error {
	if err := checkJob(ctx, tenant); err != nil {
		return err
	}
	var url string
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		src, err := s.d.Repo.GetSource(ctx, id, uuid.Nil)
		if err != nil {
			return err
		}
		if src.Version == version && src.Status == domain.StatusFetching {
			url = src.URL
		}
		return nil
	}); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		return err
	}
	if url == "" {
		return nil
	}
	page, err := s.d.Fetcher.Fetch(ctx, url)
	if err != nil {
		return err
	}
	pageFetches.Add(ctx, 1, resultAttr(page.Failure))
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.LockSource(ctx, id)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil || cur.Version != version {
			return err
		}
		now := s.now()
		next := cur
		next.FetchedAt, next.UpdatedAt = &now, now
		if page.Failure != "" {
			next.Status, next.Failure = domain.StatusFailed, page.Failure
		} else {
			next.Status, next.Failure, next.Body = domain.StatusReady, "", page.Text
			if page.Title != "" {
				next.Title = page.Title
			}
			if err := s.checkChunks(ctx, next); errors.Is(err, domain.ErrLimit) {
				next.Status, next.Failure, next.Body = domain.StatusFailed, domain.FailTooLarge, ""
			} else if err != nil {
				return err
			}
		}
		if next, err = s.d.Repo.UpdateSource(ctx, next, cur.Version); err != nil {
			return err
		}
		if err := s.replace(ctx, next); err != nil {
			return err
		}
		if err := s.d.Publisher.SourceChanged(ctx, next.ID); err != nil {
			return err
		}
		if next.Status != domain.StatusReady {
			return nil
		}
		return s.d.Enqueuer.EnqueueEmbed(ctx, tenant)
	})
}
