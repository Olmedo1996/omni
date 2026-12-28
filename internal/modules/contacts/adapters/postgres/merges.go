package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/contacts/app"
	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// MergeAway implements app.MergeRepository.
func (Repo) MergeAway(ctx context.Context, id uuid.UUID, version int, keptID uuid.UUID, actor *uuid.UUID, now time.Time) (domain.Contact, bool, error) {
	c, err := run(ctx, "merge away contact", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Contact, error) {
		r, err := q.MergeAwayContact(ctx, sqlcgen.MergeAwayContactParams{
			TenantID: tenant, ID: id, Version: int32(version), KeptID: &keptID, ActorID: actor, Now: now, //nolint:gosec // versions are small
		})
		return toContact(r), err
	})
	return maybe(c, err)
}

// SetMerged implements app.MergeRepository.
func (Repo) SetMerged(ctx context.Context, v app.ContactValues) (domain.Contact, bool, error) {
	c, err := run(ctx, "set merged contact", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Contact, error) {
		r, err := q.SetMergedContact(ctx, sqlcgen.SetMergedContactParams{
			TenantID: tenant, ID: v.ID, Version: int32(v.Version), Name: v.Name, Email: v.Email, Phone: v.Phone, //nolint:gosec // versions are small
			BlockedAt: v.BlockedAt, BlockedBy: v.BlockedBy, BlockReason: v.BlockReason, Now: v.Now,
		})
		return toContact(r), err
	})
	return maybe(c, err)
}

// Unmerge implements app.MergeRepository.
func (Repo) Unmerge(ctx context.Context, keptID uuid.UUID, v app.ContactValues) (domain.Contact, bool, error) {
	c, err := run(ctx, "unmerge contact", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Contact, error) {
		r, err := q.UnmergeContact(ctx, sqlcgen.UnmergeContactParams{
			TenantID: tenant, ID: v.ID, KeptID: &keptID, Name: v.Name, Email: v.Email, Phone: v.Phone,
			BlockedAt: v.BlockedAt, BlockedBy: v.BlockedBy, BlockReason: v.BlockReason, Now: v.Now,
		})
		return toContact(r), err
	})
	return maybe(c, err)
}

// HoldsEmail implements app.MergeRepository.
func (Repo) HoldsEmail(ctx context.Context, email string, except uuid.UUID) (bool, error) {
	return run(ctx, "contact holds email", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (bool, error) {
		return q.ContactHoldsEmail(ctx, sqlcgen.ContactHoldsEmailParams{TenantID: tenant, Email: &email, OtherThan: except})
	})
}

// HoldsPhone implements app.MergeRepository.
func (Repo) HoldsPhone(ctx context.Context, phone string, except uuid.UUID) (bool, error) {
	return run(ctx, "contact holds phone", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (bool, error) {
		return q.ContactHoldsPhone(ctx, sqlcgen.ContactHoldsPhoneParams{TenantID: tenant, Phone: &phone, OtherThan: except})
	})
}

// MoveIdentities implements app.MergeRepository.
func (Repo) MoveIdentities(ctx context.Context, from, to uuid.UUID) ([]uuid.UUID, error) {
	return run(ctx, "move identities", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]uuid.UUID, error) {
		return q.MoveIdentities(ctx, sqlcgen.MoveIdentitiesParams{TenantID: tenant, FromID: from, ToID: to})
	})
}

// MoveIdentitiesBack implements app.MergeRepository.
func (Repo) MoveIdentitiesBack(ctx context.Context, ids []uuid.UUID, from, to uuid.UUID) ([]app.MovedIdentity, error) {
	rows, err := run(ctx, "move identities back", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.MoveIdentitiesByIDsRow, error) {
		return q.MoveIdentitiesByIDs(ctx, sqlcgen.MoveIdentitiesByIDsParams{TenantID: tenant, FromID: from, ToID: to, Ids: ids})
	})
	out := make([]app.MovedIdentity, len(rows))
	for i, r := range rows {
		out[i] = app.MovedIdentity{ID: r.ID, ConnectionID: r.ConnectionID}
	}
	return out, err
}

// MoveNotes implements app.MergeRepository.
func (Repo) MoveNotes(ctx context.Context, from, to uuid.UUID) ([]uuid.UUID, error) {
	return run(ctx, "move notes", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]uuid.UUID, error) {
		return q.MoveNotes(ctx, sqlcgen.MoveNotesParams{TenantID: tenant, FromID: from, ToID: to})
	})
}

// MoveNotesBack implements app.MergeRepository.
func (Repo) MoveNotesBack(ctx context.Context, ids []uuid.UUID, from, to uuid.UUID) error {
	_, err := run(ctx, "move notes back", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.MoveNotesByIDs(ctx, sqlcgen.MoveNotesByIDsParams{TenantID: tenant, FromID: from, ToID: to, Ids: ids})
	})
	return err
}

// CountNotes implements app.MergeRepository.
func (Repo) CountNotes(ctx context.Context, contactID uuid.UUID) (int, error) {
	n, err := run(ctx, "count notes", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int32, error) {
		return q.CountNotes(ctx, sqlcgen.CountNotesParams{TenantID: tenant, ContactID: contactID})
	})
	return int(n), err
}

// InsertMerge implements app.MergeRepository.
func (Repo) InsertMerge(ctx context.Context, m app.NewMerge) error {
	undo, err := json.Marshal(m.Undo)
	if err != nil {
		return fmt.Errorf("contacts: encode merge undo: %w", err)
	}
	_, err = run(ctx, "insert merge", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.InsertMerge(ctx, sqlcgen.InsertMergeParams{
			ID: m.ID, TenantID: tenant, KeptID: m.KeptID, MergedID: m.MergedID, ActorUserID: m.ActorID, Automatic: m.ActorID == nil, Now: m.Now, Undo: undo,
		})
	})
	return err
}

func toMerge(r sqlcgen.ContactMerge) (domain.Merge, error) {
	m := domain.Merge{ID: r.ID, KeptID: r.KeptID, MergedID: r.MergedID, ActorID: r.ActorUserID, Automatic: r.Automatic, CreatedAt: r.CreatedAt, UndoneAt: r.UndoneAt}
	if len(r.Undo) > 0 {
		var u domain.MergeUndo
		if err := json.Unmarshal(r.Undo, &u); err != nil {
			return domain.Merge{}, fmt.Errorf("contacts: decode merge undo: %w", err)
		}
		m.Undo = &u
	}
	return m, nil
}

// GetMergeForUpdate implements app.MergeRepository.
func (Repo) GetMergeForUpdate(ctx context.Context, id uuid.UUID) (domain.Merge, error) {
	r, err := run(ctx, "get merge", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.ContactMerge, error) {
		return q.GetMergeForUpdate(ctx, sqlcgen.GetMergeForUpdateParams{TenantID: tenant, ID: id})
	})
	if err != nil {
		return domain.Merge{}, err
	}
	return toMerge(r)
}

// LatestMergeOf implements app.MergeRepository.
func (Repo) LatestMergeOf(ctx context.Context, mergedID uuid.UUID) (domain.Merge, error) {
	r, err := run(ctx, "latest merge", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.ContactMerge, error) {
		return q.LatestMergeOf(ctx, sqlcgen.LatestMergeOfParams{TenantID: tenant, MergedID: mergedID})
	})
	if err != nil {
		return domain.Merge{}, err
	}
	return toMerge(r)
}

// ListUndoableMerges implements app.MergeRepository.
func (Repo) ListUndoableMerges(ctx context.Context, keptID uuid.UUID, since time.Time) ([]app.UndoableMerge, error) {
	rows, err := run(ctx, "list undoable merges", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.ListUndoableMergesRow, error) {
		return q.ListUndoableMerges(ctx, sqlcgen.ListUndoableMergesParams{TenantID: tenant, KeptID: keptID, Since: since})
	})
	out := make([]app.UndoableMerge, len(rows))
	for i, r := range rows {
		out[i] = app.UndoableMerge{ID: r.ID, MergedID: r.MergedID, ActorID: r.ActorUserID, Automatic: r.Automatic, CreatedAt: r.CreatedAt}
	}
	return out, err
}

// MarkMergeUndone implements app.MergeRepository.
func (Repo) MarkMergeUndone(ctx context.Context, id, by uuid.UUID, since, now time.Time) (bool, error) {
	_, err := run(ctx, "mark merge undone", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (uuid.UUID, error) {
		return q.MarkMergeUndone(ctx, sqlcgen.MarkMergeUndoneParams{TenantID: tenant, ID: id, UndoneBy: &by, Since: since, Now: now})
	})
	_, ok, err := maybe(domain.Contact{}, err)
	return ok, err
}

// ForgetMergeUndo implements app.MergeRepository.
func (Repo) ForgetMergeUndo(ctx context.Context, contactID uuid.UUID) error {
	_, err := run(ctx, "forget merge undo", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.ForgetMergeUndo(ctx, sqlcgen.ForgetMergeUndoParams{TenantID: tenant, ContactID: contactID})
	})
	return err
}

// PurgeMergeUndo implements app.MergeRepository.
func (Repo) PurgeMergeUndo(ctx context.Context, before time.Time) (int64, error) {
	return run(ctx, "purge merge undo", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int64, error) {
		return q.PurgeMergeUndo(ctx, sqlcgen.PurgeMergeUndoParams{TenantID: tenant, Before: before})
	})
}

// TenantIDs implements app.MergeRepository. It runs in a transaction without a company.
func (Repo) TenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	ids, err := sqlcgen.New(t).ListTenantIDsForMerges(ctx)
	if err != nil {
		return nil, translate("list companies", err)
	}
	return ids, nil
}
