package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/contacts/app"
	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
)

// Spec 0065: possible duplicates, the contact settings and the proved values.

func toDuplicate(r sqlcgen.ContactDuplicate) domain.Duplicate {
	return domain.Duplicate{
		ID: r.ID, Low: r.ContactLow, High: r.ContactHigh, Reason: domain.DuplicateReason(r.Reason), Value: r.Value,
		Source: domain.DuplicateSource(r.Source), ValueProvedBy: deref(r.ValueProvedBy), State: domain.DuplicateState(r.State),
		CreatedAt: r.CreatedAt, DecidedAt: r.DecidedAt, DecidedBy: r.DecidedBy,
	}
}

func maybeDuplicate(d domain.Duplicate, err error) (domain.Duplicate, bool, error) {
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Duplicate{}, false, nil
	}
	if err != nil {
		return domain.Duplicate{}, false, err
	}
	return d, true, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func optionalText(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// InsertDuplicate implements app.DuplicateRepository.
func (Repo) InsertDuplicate(ctx context.Context, n app.NewDuplicate) (domain.Duplicate, bool, bool, error) {
	var inserted bool
	d, err := run(ctx, "insert duplicate", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Duplicate, error) {
		r, err := q.InsertDuplicate(ctx, sqlcgen.InsertDuplicateParams{
			TenantID: tenant, ContactLow: n.Low, ContactHigh: n.High, Reason: string(n.Reason), Value: n.Value,
			Source: string(n.Source), ValueProvedBy: optionalText(n.ProvedBy), Now: n.Now,
		})
		inserted = r.Inserted
		return toDuplicate(sqlcgen.ContactDuplicate{
			ID: r.ID, TenantID: r.TenantID, ContactLow: r.ContactLow, ContactHigh: r.ContactHigh, Reason: r.Reason, Value: r.Value,
			Source: r.Source, ValueProvedBy: r.ValueProvedBy, State: r.State, CreatedAt: r.CreatedAt, DecidedAt: r.DecidedAt, DecidedBy: r.DecidedBy,
		}), err
	})
	d, found, err := maybeDuplicate(d, err)
	return d, found, inserted && found, err
}

// GetDuplicateForUpdate implements app.DuplicateRepository.
func (Repo) GetDuplicateForUpdate(ctx context.Context, id uuid.UUID) (domain.Duplicate, error) {
	return run(ctx, "get duplicate", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Duplicate, error) {
		r, err := q.GetDuplicateForUpdate(ctx, sqlcgen.GetDuplicateForUpdateParams{TenantID: tenant, ID: id})
		return toDuplicate(r), err
	})
}

// GetPairForUpdate implements app.DuplicateRepository.
func (Repo) GetPairForUpdate(ctx context.Context, low, high uuid.UUID) (domain.Duplicate, error) {
	return run(ctx, "get duplicate pair", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Duplicate, error) {
		r, err := q.GetDuplicatePairForUpdate(ctx, sqlcgen.GetDuplicatePairForUpdateParams{TenantID: tenant, ContactLow: low, ContactHigh: high})
		return toDuplicate(r), err
	})
}

// ListOpenDuplicates implements app.DuplicateRepository.
func (Repo) ListOpenDuplicates(ctx context.Context, after *app.PageAfter, contact *uuid.UUID, limit int) ([]app.DuplicateRow, error) {
	return run(ctx, "list duplicates", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]app.DuplicateRow, error) {
		p := sqlcgen.ListOpenDuplicatesParams{TenantID: tenant, ContactID: contact, Lim: int32(limit)} //nolint:gosec // pages are small
		if after != nil {
			p.BeforeAt, p.BeforeID = &after.CreatedAt, &after.ID
		}
		rows, err := q.ListOpenDuplicates(ctx, p)
		if err != nil {
			return nil, err
		}
		out := make([]app.DuplicateRow, len(rows))
		for i, r := range rows {
			out[i] = app.DuplicateRow{
				Duplicate: toDuplicate(sqlcgen.ContactDuplicate{
					ID: r.ID, TenantID: r.TenantID, ContactLow: r.ContactLow, ContactHigh: r.ContactHigh, Reason: r.Reason,
					Value: r.Value, Source: r.Source, ValueProvedBy: r.ValueProvedBy, State: r.State, CreatedAt: r.CreatedAt, DecidedAt: r.DecidedAt, DecidedBy: r.DecidedBy,
				}),
				LowName: r.LowName, LowEmail: r.LowEmail, LowPhone: r.LowPhone,
				HighName: r.HighName, HighEmail: r.HighEmail, HighPhone: r.HighPhone,
			}
		}
		return out, nil
	})
}

// CountOpenDuplicates implements app.DuplicateRepository.
func (Repo) CountOpenDuplicates(ctx context.Context) (int64, error) {
	return run(ctx, "count duplicates", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int64, error) {
		return q.CountOpenDuplicates(ctx, tenant)
	})
}

// DecideDuplicate implements app.DuplicateRepository.
func (Repo) DecideDuplicate(ctx context.Context, id uuid.UUID, state domain.DuplicateState, by *uuid.UUID, now time.Time) (domain.Duplicate, bool, error) {
	d, err := run(ctx, "decide duplicate", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Duplicate, error) {
		r, err := q.DecideDuplicate(ctx, sqlcgen.DecideDuplicateParams{TenantID: tenant, ID: id, State: string(state), DecidedBy: by, Now: now})
		return toDuplicate(r), err
	})
	return maybeDuplicate(d, err)
}

// SetPairState implements app.DuplicateRepository.
func (Repo) SetPairState(ctx context.Context, low, high uuid.UUID, state domain.DuplicateState, by *uuid.UUID, now time.Time) error {
	_, err := run(ctx, "set duplicate pair state", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.SetPairState(ctx, sqlcgen.SetPairStateParams{
			TenantID: tenant, ContactLow: low, ContactHigh: high, State: string(state), DecidedBy: by, Now: now,
		})
	})
	return err
}

// DuplicatesOfContact implements app.DuplicateRepository.
func (Repo) DuplicatesOfContact(ctx context.Context, contact, kept uuid.UUID) ([]domain.Duplicate, error) {
	return run(ctx, "duplicates of contact", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]domain.Duplicate, error) {
		rows, err := q.DuplicatesOfContact(ctx, sqlcgen.DuplicatesOfContactParams{TenantID: tenant, ContactID: contact, KeptID: kept})
		out := make([]domain.Duplicate, len(rows))
		for i, r := range rows {
			out[i] = toDuplicate(r)
		}
		return out, err
	})
}

// DeleteDuplicate implements app.DuplicateRepository.
func (Repo) DeleteDuplicate(ctx context.Context, id uuid.UUID) error {
	_, err := run(ctx, "delete duplicate", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.DeleteDuplicate(ctx, sqlcgen.DeleteDuplicateParams{TenantID: tenant, ID: id})
	})
	return err
}

// DeleteDuplicatesOfContact implements app.DuplicateRepository.
func (Repo) DeleteDuplicatesOfContact(ctx context.Context, contact uuid.UUID) error {
	_, err := run(ctx, "delete duplicates of contact", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.DeleteDuplicatesOfContact(ctx, sqlcgen.DeleteDuplicatesOfContactParams{TenantID: tenant, ContactID: contact})
	})
	return err
}

// PurgeDecidedDuplicates implements app.DuplicateRepository.
func (Repo) PurgeDecidedDuplicates(ctx context.Context, before time.Time) (int64, error) {
	return run(ctx, "purge decided duplicates", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int64, error) {
		return q.PurgeDecidedDuplicates(ctx, sqlcgen.PurgeDecidedDuplicatesParams{TenantID: tenant, Before: before})
	})
}

func toSettings(r sqlcgen.ContactSetting) domain.Settings {
	return domain.Settings{AutoMerge: r.AutoMerge, Version: int(r.Version), UpdatedBy: r.UpdatedBy, UpdatedAt: r.UpdatedAt}
}

// ContactSettings implements app.DuplicateRepository.
func (Repo) ContactSettings(ctx context.Context) (domain.Settings, error) {
	st, err := run(ctx, "get contact settings", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Settings, error) {
		r, err := q.GetContactSettings(ctx, tenant)
		return toSettings(r), err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Settings{}, nil
	}
	return st, err
}

// SaveContactSettings implements app.DuplicateRepository.
func (Repo) SaveContactSettings(ctx context.Context, autoMerge bool, version int, by uuid.UUID, now time.Time) (domain.Settings, bool, error) {
	st, err := run(ctx, "save contact settings", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Settings, error) {
		r, err := q.UpsertContactSettings(ctx, sqlcgen.UpsertContactSettingsParams{
			TenantID: tenant, AutoMerge: autoMerge, Version: int32(version), UpdatedBy: &by, Now: now, //nolint:gosec // versions are small
		})
		return toSettings(r), err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Settings{}, false, nil
	}
	return st, err == nil, err
}

// SetProvedPhone implements app.DuplicateRepository.
func (Repo) SetProvedPhone(ctx context.Context, id uuid.UUID, phone, by string) error {
	_, err := run(ctx, "set proved phone", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.SetProvedPhone(ctx, sqlcgen.SetProvedPhoneParams{TenantID: tenant, ID: id, Phone: phone, By: by})
	})
	return err
}

// SetProvedEmail implements app.DuplicateRepository.
func (Repo) SetProvedEmail(ctx context.Context, id uuid.UUID, email, by string) error {
	_, err := run(ctx, "set proved email", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.SetProvedEmail(ctx, sqlcgen.SetProvedEmailParams{TenantID: tenant, ID: id, Email: &email, By: by})
	})
	return err
}

// CountAutoMergesSince implements app.DuplicateRepository.
func (Repo) CountAutoMergesSince(ctx context.Context, since time.Time) (int64, error) {
	return run(ctx, "count automatic merges", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int64, error) {
		return q.CountAutoMergesSince(ctx, sqlcgen.CountAutoMergesSinceParams{TenantID: tenant, Since: since})
	})
}
