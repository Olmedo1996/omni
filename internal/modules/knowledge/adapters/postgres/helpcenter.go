package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Olmedo1996/omni/internal/modules/knowledge/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/knowledge/app"
	"github.com/Olmedo1996/omni/internal/modules/knowledge/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

func date(t time.Time) pgtype.Date {
	y, m, d := t.UTC().Date()
	return pgtype.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true}
}

func center(enabled bool, slug, name, welcome, color, website string, inbox *uuid.UUID, noindex bool,
	logo *string, version int32, by *uuid.UUID, at time.Time,
) domain.HelpCenter {
	return domain.HelpCenter{
		Enabled: enabled, Slug: slug, Name: name, Welcome: welcome, Color: color, WebsiteURL: website, ChatInboxID: inbox,
		NoIndex: noindex, LogoType: str(logo), Version: version, UpdatedBy: by, UpdatedAt: at, Stored: true,
	}
}

// TenantInfo implements app.Repository.
func (Repo) TenantInfo(ctx context.Context) (string, string, error) {
	type info struct{ name, locale string }
	v, err := run(ctx, "tenant info", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (info, error) {
		r, err := q.TenantInfo(ctx, tenant)
		return info{r.Name, r.DefaultLocale}, err
	})
	return v.name, v.locale, err
}

// HelpCenter implements app.Repository.
func (Repo) HelpCenter(ctx context.Context) (domain.HelpCenter, error) {
	return run(ctx, "get help center", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (domain.HelpCenter, error) {
		r, err := q.GetHelpCenter(ctx, tenant)
		return center(r.Enabled, r.Slug, r.Name, r.Welcome, r.Color, r.WebsiteUrl, r.ChatInboxID, r.Noindex,
			r.LogoType, r.Version, r.UpdatedBy, r.UpdatedAt), err
	})
}

// InsertHelpCenter implements app.Repository.
func (Repo) InsertHelpCenter(ctx context.Context, h domain.HelpCenter) (domain.HelpCenter, error) {
	out, err := run(ctx, "insert help center", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (domain.HelpCenter, error) {
		r, err := q.InsertHelpCenter(ctx, sqlcgen.InsertHelpCenterParams{
			TenantID: tenant, Enabled: h.Enabled, Slug: h.Slug, Name: h.Name, Welcome: h.Welcome, Color: h.Color,
			WebsiteUrl: h.WebsiteURL, ChatInboxID: h.ChatInboxID, Noindex: h.NoIndex, UpdatedBy: h.UpdatedBy, Now: h.UpdatedAt,
		})
		return center(r.Enabled, r.Slug, r.Name, r.Welcome, r.Color, r.WebsiteUrl, r.ChatInboxID, r.Noindex,
			r.LogoType, r.Version, r.UpdatedBy, r.UpdatedAt), err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return out, domain.ErrVersionConflict
	}
	return out, err
}

// UpdateHelpCenter implements app.Repository.
func (Repo) UpdateHelpCenter(ctx context.Context, h domain.HelpCenter, version int32) (domain.HelpCenter, error) {
	out, err := run(ctx, "update help center", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (domain.HelpCenter, error) {
		r, err := q.UpdateHelpCenter(ctx, sqlcgen.UpdateHelpCenterParams{
			TenantID: tenant, Version: version, Enabled: h.Enabled, Slug: h.Slug, Name: h.Name, Welcome: h.Welcome, Color: h.Color,
			WebsiteUrl: h.WebsiteURL, ChatInboxID: h.ChatInboxID, Noindex: h.NoIndex, UpdatedBy: h.UpdatedBy, Now: h.UpdatedAt,
		})
		return center(r.Enabled, r.Slug, r.Name, r.Welcome, r.Color, r.WebsiteUrl, r.ChatInboxID, r.Noindex,
			r.LogoType, r.Version, r.UpdatedBy, r.UpdatedAt), err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return out, domain.ErrVersionConflict
	}
	return out, err
}

// ClaimAddress implements app.Repository.
func (Repo) ClaimAddress(ctx context.Context, slug string, now, retire time.Time) error {
	_, err := run(ctx, "claim help center address", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (struct{}, error) {
		if err := q.RetireHelpCenterAddresses(ctx, sqlcgen.RetireHelpCenterAddressesParams{ExpiresAt: retire, TenantID: tenant, Slug: slug}); err != nil {
			return struct{}{}, err
		}
		_, err := q.ClaimHelpCenterAddress(ctx, sqlcgen.ClaimHelpCenterAddressParams{Slug: slug, TenantID: tenant, Now: now})
		return struct{}{}, err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.ErrSlugTaken
	}
	return err
}

// SetLogo implements app.Repository.
func (Repo) SetLogo(ctx context.Context, data []byte, contentType string, by *uuid.UUID, now time.Time) error {
	_, err := run(ctx, "set help center logo", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (struct{}, error) {
		n, err := q.SetHelpCenterLogo(ctx, sqlcgen.SetHelpCenterLogoParams{Logo: data, LogoType: ptr(contentType), UpdatedBy: by, Now: now, TenantID: tenant})
		if err == nil && n == 0 {
			err = domain.ErrNotFound
		}
		return struct{}{}, err
	})
	return err
}

// Logo implements app.Repository.
func (Repo) Logo(ctx context.Context) ([]byte, string, time.Time, error) {
	r, err := run(ctx, "get help center logo", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (sqlcgen.GetHelpCenterLogoRow, error) {
		return q.GetHelpCenterLogo(ctx, tenant)
	})
	return r.Logo, str(r.LogoType), r.UpdatedAt, err
}

// global runs fn in the global transaction of ctx (no company), for help_center_addresses.
func global[T any](ctx context.Context, what string, fn func(ctx context.Context, q *sqlcgen.Queries) (T, error)) (T, error) {
	var zero T
	t, err := tx.From(ctx)
	if err != nil {
		return zero, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	v, err := fn(ctx, sqlcgen.New(t))
	if errors.Is(err, pgx.ErrNoRows) {
		return v, domain.ErrNotFound
	}
	if err != nil {
		return v, fmt.Errorf("knowledge: %s: %w", what, err)
	}
	return v, nil
}

// ResolveAddress implements app.Repository; it runs without a company.
func (Repo) ResolveAddress(ctx context.Context, slug string, now time.Time) (uuid.UUID, string, error) {
	r, err := global(ctx, "resolve help center address", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.ResolveHelpCenterAddressRow, error) {
		return q.ResolveHelpCenterAddress(ctx, sqlcgen.ResolveHelpCenterAddressParams{Slug: slug, Now: now})
	})
	return r.RouteTenantID, r.CurrentSlug, err
}

// PurgeAddresses implements app.Repository; it runs without a company.
func (Repo) PurgeAddresses(ctx context.Context, now time.Time) (int64, error) {
	return global(ctx, "purge help center addresses", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.PurgeHelpCenterAddresses(ctx, now)
	})
}

func toCategory(r sqlcgen.KnowledgeCategory) domain.Category {
	return domain.Category{
		ID: r.ID, Name: r.Name, Slug: r.Slug, Description: r.Description, Position: r.Position, Version: r.Version,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

// Categories implements app.Repository.
func (Repo) Categories(ctx context.Context) ([]domain.Category, error) {
	return run(ctx, "list categories", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) ([]domain.Category, error) {
		rows, err := q.ListCategories(ctx, tenant)
		if err != nil {
			return nil, err
		}
		out := make([]domain.Category, len(rows))
		for i, r := range rows {
			out[i] = toCategory(sqlcgen.KnowledgeCategory{
				ID: r.ID, TenantID: r.TenantID, Name: r.Name, Slug: r.Slug, Description: r.Description, Position: r.Position,
				Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
			})
			out[i].Sources = int(r.Sources)
		}
		return out, nil
	})
}

// CountCategories implements app.Repository.
func (Repo) CountCategories(ctx context.Context) (int, error) {
	return run(ctx, "count categories", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (int, error) {
		n, err := q.CountCategories(ctx, tenant)
		return int(n), err
	})
}

// InsertCategory implements app.Repository.
func (Repo) InsertCategory(ctx context.Context, c domain.Category) (domain.Category, error) {
	return run(ctx, "insert category", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (domain.Category, error) {
		r, err := q.InsertCategory(ctx, sqlcgen.InsertCategoryParams{
			ID: c.ID, TenantID: tenant, Name: c.Name, Slug: c.Slug, Description: c.Description, Now: c.CreatedAt,
		})
		return toCategory(r), err
	})
}

// LockCategory implements app.Repository.
func (Repo) LockCategory(ctx context.Context, id uuid.UUID) (domain.Category, error) {
	return run(ctx, "lock category", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (domain.Category, error) {
		r, err := q.LockCategory(ctx, sqlcgen.LockCategoryParams{TenantID: tenant, ID: id})
		return toCategory(r), err
	})
}

// UpdateCategory implements app.Repository.
func (Repo) UpdateCategory(ctx context.Context, c domain.Category, version int32) (domain.Category, error) {
	out, err := run(ctx, "update category", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (domain.Category, error) {
		r, err := q.UpdateCategory(ctx, sqlcgen.UpdateCategoryParams{
			TenantID: tenant, ID: c.ID, Version: version, Name: c.Name, Slug: c.Slug, Description: c.Description, Now: c.UpdatedAt,
		})
		return toCategory(r), err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return out, domain.ErrVersionConflict
	}
	return out, err
}

// DeleteCategory implements app.Repository.
func (Repo) DeleteCategory(ctx context.Context, id uuid.UUID) error {
	_, err := run(ctx, "delete category", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (struct{}, error) {
		n, err := q.DeleteCategory(ctx, sqlcgen.DeleteCategoryParams{TenantID: tenant, ID: id})
		if err == nil && n == 0 {
			err = domain.ErrNotFound
		}
		return struct{}{}, err
	})
	return err
}

// OrderCategories implements app.Repository.
func (Repo) OrderCategories(ctx context.Context, ids []uuid.UUID, now time.Time) error {
	_, err := run(ctx, "order categories", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (struct{}, error) {
		_, err := q.OrderCategories(ctx, sqlcgen.OrderCategoriesParams{TenantID: tenant, Ids: ids, Now: now})
		return struct{}{}, err
	})
	return err
}

// CategoryBySlug implements app.Repository.
func (Repo) CategoryBySlug(ctx context.Context, slug string) (domain.Category, error) {
	return run(ctx, "category by slug", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (domain.Category, error) {
		r, err := q.CategoryBySlug(ctx, sqlcgen.CategoryBySlugParams{TenantID: tenant, Slug: slug})
		return toCategory(r), err
	})
}

// SourceSlugTaken implements app.Repository.
func (Repo) SourceSlugTaken(ctx context.Context, id uuid.UUID, slug string) (bool, error) {
	return run(ctx, "source slug taken", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (bool, error) {
		return q.SourceSlugTaken(ctx, sqlcgen.SourceSlugTakenParams{TenantID: tenant, ID: id, Slug: slug})
	})
}

// CategorySlugTaken implements app.Repository.
func (Repo) CategorySlugTaken(ctx context.Context, id uuid.UUID, slug string) (bool, error) {
	return run(ctx, "category slug taken", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (bool, error) {
		return q.CategorySlugTaken(ctx, sqlcgen.CategorySlugTakenParams{TenantID: tenant, ID: id, Slug: slug})
	})
}

func item(id uuid.UUID, kind, title string, slug *string, category *uuid.UUID, excerpt string, at time.Time) app.PublicItem {
	return app.PublicItem{ID: id, Kind: domain.Kind(kind), Title: title, Slug: str(slug), CategoryID: category, Excerpt: excerpt, UpdatedAt: at}
}

// PublicSources implements app.Repository.
func (Repo) PublicSources(ctx context.Context, category *uuid.UUID) ([]app.PublicItem, error) {
	return run(ctx, "public sources", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) ([]app.PublicItem, error) {
		rows, err := q.PublicSources(ctx, sqlcgen.PublicSourcesParams{TenantID: tenant, Category: category})
		if err != nil {
			return nil, err
		}
		out := make([]app.PublicItem, len(rows))
		for i, r := range rows {
			out[i] = item(r.ID, r.Kind, r.Title, r.Slug, r.CategoryID, r.Excerpt, r.UpdatedAt)
		}
		return out, nil
	})
}

// PublicSource implements app.Repository.
func (Repo) PublicSource(ctx context.Context, slug string) (app.PublicArticle, error) {
	return run(ctx, "public source", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (app.PublicArticle, error) {
		r, err := q.PublicSourceBySlug(ctx, sqlcgen.PublicSourceBySlugParams{TenantID: tenant, Slug: slug})
		return app.PublicArticle{
			PublicItem: item(r.ID, r.Kind, r.Title, r.Slug, r.CategoryID, "", r.UpdatedAt), Body: r.Body, Current: r.Current,
		}, err
	})
}

// MostViewed implements app.Repository.
func (Repo) MostViewed(ctx context.Context, since time.Time, limit int) ([]app.PublicItem, error) {
	return run(ctx, "most viewed", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) ([]app.PublicItem, error) {
		rows, err := q.MostViewed(ctx, sqlcgen.MostViewedParams{TenantID: tenant, Since: date(since), Max: lim(limit)})
		if err != nil {
			return nil, err
		}
		out := make([]app.PublicItem, len(rows))
		for i, r := range rows {
			out[i] = item(r.ID, r.Kind, r.Title, r.Slug, r.CategoryID, r.Excerpt, r.UpdatedAt)
		}
		return out, nil
	})
}

// PublicTextSearch implements app.Repository.
func (r Repo) PublicTextSearch(ctx context.Context, query string, limit int) ([]domain.Match, error) {
	return r.textSearch(ctx, query, limit, true)
}

// PublicVectorSearch implements app.Repository.
func (r Repo) PublicVectorSearch(ctx context.Context, m uuid.UUID, vector []float32, limit int) ([]domain.Match, error) {
	return r.vectorSearch(ctx, m, vector, limit, true)
}

// RecordView implements app.Repository.
func (Repo) RecordView(ctx context.Context, source uuid.UUID, day time.Time, reader []byte) error {
	_, err := run(ctx, "record view", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.RecordView(ctx, sqlcgen.RecordViewParams{TenantID: tenant, SourceID: source, Day: date(day), Reader: reader})
	})
	return err
}

// RecordVote implements app.Repository.
func (Repo) RecordVote(ctx context.Context, source uuid.UUID, day time.Time, reader []byte, vote domain.Vote) error {
	_, err := run(ctx, "record vote", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.RecordVote(ctx, sqlcgen.RecordVoteParams{TenantID: tenant, SourceID: source, Day: date(day), Reader: reader, Vote: int16(vote)})
	})
	return err
}

// SourceStats implements app.Repository.
func (Repo) SourceStats(ctx context.Context, source uuid.UUID, since time.Time) (domain.Stats, error) {
	return run(ctx, "source stats", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (domain.Stats, error) {
		rows, err := q.SourceStats(ctx, sqlcgen.SourceStatsParams{TenantID: tenant, SourceID: source, Since: date(since)})
		if err != nil {
			return domain.Stats{}, err
		}
		var out domain.Stats
		for _, r := range rows {
			out.Views += int(r.Views)
			out.Yes += int(r.Yes)
			out.No += int(r.No)
			out.Days = append(out.Days, domain.DayStat{Day: r.Day.Time, Views: int(r.Views)})
		}
		return out, nil
	})
}

// PurgeStats implements app.Repository.
func (Repo) PurgeStats(ctx context.Context, before time.Time) (int64, error) {
	return run(ctx, "purge stats", func(ctx context.Context, q *sqlcgen.Queries, _ pgx.Tx, tenant uuid.UUID) (int64, error) {
		return q.PurgeStats(ctx, sqlcgen.PurgeStatsParams{TenantID: tenant, Before: date(before)})
	})
}
