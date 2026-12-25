package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/knowledge/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// UseWidgets connects the web chat of the «Escribinos» button; call it before serving.
func (s *Service) UseWidgets(w Widgets) { s.d.Widgets = w }

// HelpCenter reads the help center of the company: its settings, or the defaults of one never
// saved (off, with an address made of the company's name).
func (s *Service) HelpCenter(ctx context.Context) (domain.HelpCenter, error) {
	if _, err := s.d.Auth.Member(ctx); err != nil {
		return domain.HelpCenter{}, err
	}
	var out domain.HelpCenter
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.helpCenter(ctx)
		return err
	})
	return out, err
}

func (s *Service) helpCenter(ctx context.Context) (domain.HelpCenter, error) {
	h, err := s.d.Repo.HelpCenter(ctx)
	if err == nil {
		h.Stored = true
		return h, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return domain.HelpCenter{}, err
	}
	name, _, err := s.d.Repo.TenantInfo(ctx)
	if err != nil {
		return domain.HelpCenter{}, err
	}
	return domain.HelpCenter{Slug: domain.DefaultCenterSlug(name), Name: name, Color: domain.DefaultColor}, nil
}

// SaveHelpCenter stores the settings at the version read (0 for the first save). A new address
// keeps the old one redirecting for domain.RedirectDays.
func (s *Service) SaveHelpCenter(ctx context.Context, in domain.HelpCenter) (domain.HelpCenter, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.HelpCenter{}, err
	}
	in, err = in.Normalize()
	if err != nil {
		return domain.HelpCenter{}, err
	}
	if in.ChatInboxID != nil {
		if s.d.Widgets == nil {
			return domain.HelpCenter{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "chat_inbox_id", Code: "not_found"}}}
		}
		if _, err := s.d.Widgets.WidgetKey(ctx, *in.ChatInboxID); errors.Is(err, domain.ErrNotFound) {
			return domain.HelpCenter{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "chat_inbox_id", Code: "not_found"}}}
		} else if err != nil {
			return domain.HelpCenter{}, err
		}
	}
	var out domain.HelpCenter
	var oldSlug string
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.HelpCenter(ctx)
		stored := err == nil
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if (stored && cur.Version != in.Version) || (!stored && in.Version != 0) {
			return domain.ErrVersionConflict
		}
		now := s.now()
		if !stored || cur.Slug != in.Slug {
			if err := s.d.Repo.ClaimAddress(ctx, in.Slug, now, now.AddDate(0, 0, domain.RedirectDays)); err != nil {
				return err
			}
			oldSlug = cur.Slug
		}
		in.UpdatedBy, in.UpdatedAt = &a.UserID, now
		if stored {
			out, err = s.d.Repo.UpdateHelpCenter(ctx, in, cur.Version)
		} else {
			out, err = s.d.Repo.InsertHelpCenter(ctx, in)
		}
		if err != nil {
			return err
		}
		out.Stored = true
		skip := []string{"logo_type", "version", "updated_by", "updated_at", "stored"}
		if ch := audit.DiffValues(cur, out, skip); len(ch) > 0 {
			if err := audit.Record(ctx, audit.Event{Action: "help_center.changed", TargetType: audit.TargetHelpCenter, TargetLabel: out.Name, Changes: ch}); err != nil {
				return err
			}
		}
		return s.d.Publisher.SourceChanged(ctx, uuid.Nil)
	})
	if err == nil {
		attrs := []slog.Attr{slog.Bool("enabled", out.Enabled), slog.String("slug", out.Slug)}
		if oldSlug != "" {
			attrs = append(attrs, slog.String("old_slug", oldSlug))
		}
		s.audit(ctx, "knowledge.help_center_changed", a, attrs...)
	}
	return out, err
}

// SetLogo stores the logo of the help center: PNG, JPEG or WebP up to domain.MaxLogoBytes. The
// type is what the bytes are, never what the browser said.
func (s *Service) SetLogo(ctx context.Context, data []byte) (domain.HelpCenter, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.HelpCenter{}, err
	}
	if len(data) == 0 || len(data) > domain.MaxLogoBytes {
		return domain.HelpCenter{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "file", Code: "too_large"}}}
	}
	typ := domain.ImageType(data)
	if typ == "" {
		return domain.HelpCenter{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "file", Code: "not_image"}}}
	}
	return s.logo(ctx, a, data, typ)
}

// DeleteLogo removes the logo.
func (s *Service) DeleteLogo(ctx context.Context) (domain.HelpCenter, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.HelpCenter{}, err
	}
	return s.logo(ctx, a, nil, "")
}

func (s *Service) logo(ctx context.Context, a Actor, data []byte, typ string) (domain.HelpCenter, error) {
	var out domain.HelpCenter
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.d.Repo.HelpCenter(ctx); errors.Is(err, domain.ErrNotFound) {
			// The logo comes after the first save of the settings.
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "file", Code: "save_first"}}}
		} else if err != nil {
			return err
		}
		if err := s.d.Repo.SetLogo(ctx, data, typ, &a.UserID, s.now()); err != nil {
			return err
		}
		var err error
		if out, err = s.d.Repo.HelpCenter(ctx); err != nil {
			return err
		}
		out.Stored = true
		c := audit.Change{Field: "logo", New: typ}
		if data == nil {
			c = audit.Change{Field: "logo", Old: "image"}
		}
		if err := audit.Record(ctx, audit.Event{Action: "help_center.changed", TargetType: audit.TargetHelpCenter, TargetLabel: out.Name, Changes: []audit.Change{c}}); err != nil {
			return err
		}
		return s.d.Publisher.SourceChanged(ctx, uuid.Nil)
	})
	if err == nil {
		s.audit(ctx, "knowledge.help_center_logo_changed", a, slog.Bool("removed", data == nil))
	}
	return out, err
}

// Categories lists the categories in their order, with how many articles each has.
func (s *Service) Categories(ctx context.Context) ([]domain.Category, error) {
	if _, err := s.d.Auth.Member(ctx); err != nil {
		return nil, err
	}
	var out []domain.Category
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.Categories(ctx)
		return err
	})
	return out, err
}

// CreateCategory adds a category at the end.
func (s *Service) CreateCategory(ctx context.Context, c domain.Category) (domain.Category, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return domain.Category{}, err
	}
	c, err := c.Normalize()
	if err != nil {
		return domain.Category{}, err
	}
	now := s.now()
	c.ID, c.Version, c.CreatedAt, c.UpdatedAt = s.d.IDs.New(), 1, now, now
	var out domain.Category
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		n, err := s.d.Repo.CountCategories(ctx)
		if err != nil {
			return err
		}
		if n >= domain.MaxCategories {
			return domain.ErrLimit
		}
		if taken, err := s.d.Repo.CategorySlugTaken(ctx, c.ID, c.Slug); err != nil {
			return err
		} else if taken {
			return domain.ErrSlugTaken
		}
		if out, err = s.d.Repo.InsertCategory(ctx, c); err != nil {
			return err
		}
		return s.d.Publisher.SourceChanged(ctx, uuid.Nil)
	})
	return out, err
}

// CategoryChange is an edit of a category at the version read. Nil fields stay.
type CategoryChange struct {
	Name, Slug, Description *string
	Version                 int32
}

// UpdateCategory renames a category or changes its address or description.
func (s *Service) UpdateCategory(ctx context.Context, id uuid.UUID, ch CategoryChange) (domain.Category, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return domain.Category{}, err
	}
	var out domain.Category
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.LockCategory(ctx, id)
		if err != nil {
			return err
		}
		if cur.Version != ch.Version {
			return domain.ErrVersionConflict
		}
		next := cur
		if ch.Name != nil {
			next.Name = *ch.Name
		}
		if ch.Description != nil {
			next.Description = *ch.Description
		}
		if ch.Slug != nil {
			next.Slug = *ch.Slug
			if next.Slug == "" {
				next.Slug = " " // an emptied address is invalid, not made again from the name
			}
		}
		if next, err = next.Normalize(); err != nil {
			return err
		}
		if next.Slug != cur.Slug {
			if taken, err := s.d.Repo.CategorySlugTaken(ctx, id, next.Slug); err != nil {
				return err
			} else if taken {
				return domain.ErrSlugTaken
			}
		}
		next.UpdatedAt = s.now()
		if out, err = s.d.Repo.UpdateCategory(ctx, next, cur.Version); err != nil {
			return err
		}
		return s.d.Publisher.SourceChanged(ctx, uuid.Nil)
	})
	return out, err
}

// DeleteCategory removes a category; its articles stay, without a category.
func (s *Service) DeleteCategory(ctx context.Context, id uuid.UUID) error {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.d.Repo.DeleteCategory(ctx, id); err != nil {
			return err
		}
		return s.d.Publisher.SourceChanged(ctx, uuid.Nil)
	})
}

// OrderCategories puts the categories in the order of ids, which must name each one once.
func (s *Service) OrderCategories(ctx context.Context, ids []uuid.UUID) ([]domain.Category, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return nil, err
	}
	var out []domain.Category
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.Categories(ctx)
		if err != nil {
			return err
		}
		if !sameSet(cur, ids) {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "ids", Code: "invalid"}}}
		}
		if err := s.d.Repo.OrderCategories(ctx, ids, s.now()); err != nil {
			return err
		}
		if out, err = s.d.Repo.Categories(ctx); err != nil {
			return err
		}
		return s.d.Publisher.SourceChanged(ctx, uuid.Nil)
	})
	return out, err
}

func sameSet(cats []domain.Category, ids []uuid.UUID) bool {
	if len(cats) != len(ids) {
		return false
	}
	want := make(map[uuid.UUID]bool, len(cats))
	for _, c := range cats {
		want[c.ID] = true
	}
	for _, id := range ids {
		if !want[id] {
			return false
		}
		delete(want, id)
	}
	return true
}

// SourceStats are the views and votes of a source over the last domain.StatsDays days.
func (s *Service) SourceStats(ctx context.Context, id uuid.UUID) (domain.Stats, error) {
	if _, err := s.d.Auth.Member(ctx); err != nil {
		return domain.Stats{}, err
	}
	var out domain.Stats
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.d.Repo.GetSource(ctx, id, uuid.Nil); err != nil {
			return err
		}
		var err error
		out, err = s.d.Repo.SourceStats(ctx, id, statsSince(s.now()))
		return err
	})
	return out, err
}

// statsSince is the first day the panel's numbers count.
func statsSince(now time.Time) time.Time {
	return day(now).AddDate(0, 0, -(domain.StatsDays - 1))
}

// day is the UTC day of t.
func day(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// PurgeHelp drops the old addresses whose redirect ran out and the stats older than
// domain.StatsKeptMonths, in every company (a daily job).
func (s *Service) PurgeHelp(ctx context.Context) (int64, error) {
	now := s.now()
	var tenants []uuid.UUID
	var total int64
	if err := s.d.Tx.WithoutTenant(ctx, "knowledge: purge old help center addresses and list companies", func(ctx context.Context) error {
		n, err := s.d.Repo.PurgeAddresses(ctx, now)
		total += n
		if err != nil {
			return err
		}
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	}); err != nil {
		return total, err
	}
	before := day(now).AddDate(0, -domain.StatsKeptMonths, 0)
	for _, t := range tenants {
		if err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
			n, err := s.d.Repo.PurgeStats(ctx, before)
			total += n
			return err
		}); err != nil {
			return total, err
		}
	}
	return total, nil
}

func (s *Service) audit(ctx context.Context, event string, a Actor, attrs ...slog.Attr) {
	all := append([]slog.Attr{
		slog.String("event", event), slog.String("result", "ok"),
		slog.String("tenant_id", a.TenantID.String()), slog.String("actor_user_id", a.UserID.String()),
	}, attrs...)
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "knowledge event", all...)
}
