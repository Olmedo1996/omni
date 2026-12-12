//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/contacts/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/contacts/app"
	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// The repository against PostgreSQL with the application role (omni_app), the one that is
// subject to row level security and cannot delete history.

var now = time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

type world struct {
	d       *testdb.DB
	runner  *tx.Runner
	repo    postgres.Repo
	tenantA uuid.UUID
	tenantB uuid.UUID
	user    uuid.UUID
	connA   uuid.UUID
	connB   uuid.UUID
	ctxA    context.Context
	ctxB    context.Context
}

func newWorld(t *testing.T) *world {
	t.Helper()
	ctx := context.Background()
	w := &world{d: testdb.NewMigrated(t), tenantA: uuid.New(), tenantB: uuid.New(), user: uuid.New(), connA: uuid.New(), connB: uuid.New()}
	w.runner = tx.NewRunner(w.d.AppPool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	for _, id := range []uuid.UUID{w.tenantA, w.tenantB} {
		_, err := w.d.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'T')`, id)
		require.NoError(t, err)
	}
	_, err := w.d.Pool.Exec(ctx, `INSERT INTO users (id, email, display_name) VALUES ($1, 'u@example.com', 'U')`, w.user)
	require.NoError(t, err)
	for conn, tenant := range map[uuid.UUID]uuid.UUID{w.connA: w.tenantA, w.connB: w.tenantB} {
		_, err := w.d.Pool.Exec(ctx, `INSERT INTO channel_connections (id, tenant_id, provider, external_id, status, connected_at, disconnected_at)
			VALUES ($1, $2, 'dev_fake', $3, 'disconnected', now(), now())`, conn, tenant, "acct-"+conn.String())
		require.NoError(t, err)
	}
	w.ctxA = ptenancy.WithTenantID(ctx, w.tenantA)
	w.ctxB = ptenancy.WithTenantID(ctx, w.tenantB)
	return w
}

// in runs fn in a transaction of the company of ctx and commits it.
func (w *world) in(ctx context.Context, t *testing.T, fn func(ctx context.Context)) {
	t.Helper()
	require.NoError(t, w.runner.WithTenant(ctx, func(ctx context.Context) error { fn(ctx); return nil }))
}

func ptr[T any](v T) *T { return &v }

func (w *world) newContact(ctx context.Context, t *testing.T, name, email, phone *string) domain.Contact {
	t.Helper()
	var c domain.Contact
	w.in(ctx, t, func(ctx context.Context) {
		var ok bool
		var err error
		c, ok, err = w.repo.InsertContact(ctx, app.NewContact{ID: uuid.New(), Name: name, Email: email, Phone: phone, Now: now})
		require.NoError(t, err)
		require.True(t, ok)
	})
	return c
}

func TestRepo_NeedsATransactionAndACompany(t *testing.T) {
	w := newWorld(t)
	_, err := w.repo.GetContact(w.ctxA, uuid.New(), app.LockNone)
	require.ErrorIs(t, err, tx.ErrNoTx)
	require.ErrorIs(t, w.repo.Savepoint(w.ctxA, func(context.Context) error { return nil }), tx.ErrNoTx)

	_, err = w.repo.GetContact(context.Background(), uuid.New(), app.LockNone)
	require.ErrorIs(t, err, ptenancy.ErrNoTenant)
}

func TestRepo_InsertAndGet_ScopedToTheCompany(t *testing.T) {
	w := newWorld(t)
	c := w.newContact(w.ctxA, t, ptr("Ana"), ptr("ana@example.com"), ptr("+34600123456"))
	require.Equal(t, 1, c.Version)
	require.Equal(t, w.tenantA, c.TenantID)

	w.in(w.ctxA, t, func(ctx context.Context) {
		for _, lock := range []app.Lock{app.LockNone, app.LockShare, app.LockUpdate} {
			got, err := w.repo.GetContact(ctx, c.ID, lock)
			require.NoError(t, err)
			require.Equal(t, "Ana", *got.Name)
		}
		_, err := w.repo.GetContact(ctx, uuid.New(), app.LockNone)
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
	// Another company sees nothing, whatever the id.
	w.in(w.ctxB, t, func(ctx context.Context) {
		_, err := w.repo.GetContact(ctx, c.ID, app.LockNone)
		require.ErrorIs(t, err, domain.ErrNotFound)
		_, err = w.repo.FindByEmail(ctx, "ana@example.com")
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestRepo_InsertContact_LosesToAnExistingEmailOrPhoneWithoutError(t *testing.T) {
	w := newWorld(t)
	first := w.newContact(w.ctxA, t, nil, ptr("ana@example.com"), ptr("+34600123456"))
	w.in(w.ctxA, t, func(ctx context.Context) {
		for _, n := range []app.NewContact{
			{ID: uuid.New(), Email: ptr("ana@example.com"), Now: now},
			{ID: uuid.New(), Phone: ptr("+34600123456"), Now: now},
		} {
			_, ok, err := w.repo.InsertContact(ctx, n)
			require.NoError(t, err, "ON CONFLICT DO NOTHING: losing is not an error")
			require.False(t, ok)
		}
		got, err := w.repo.FindByPhone(ctx, "+34600123456")
		require.NoError(t, err)
		require.Equal(t, first.ID, got.ID)
	})
	// The same email in another company is another contact.
	w.newContact(w.ctxB, t, nil, ptr("ana@example.com"), nil)
}

func TestRepo_UpdateContact_VersionAndDuplicatesInASavepoint(t *testing.T) {
	w := newWorld(t)
	a := w.newContact(w.ctxA, t, ptr("Ana"), ptr("ana@example.com"), nil)
	b := w.newContact(w.ctxA, t, ptr("Beto"), ptr("beto@example.com"), ptr("+34600000002"))

	w.in(w.ctxA, t, func(ctx context.Context) {
		// A stale version: nothing changes.
		_, err := w.repo.UpdateContact(ctx, app.ContactChange{ID: a.ID, Version: 7, Name: ptr("X"), Now: now})
		require.ErrorIs(t, err, domain.ErrVersionConflict)

		// A taken email inside a savepoint: the error says which, carries no value, and the
		// transaction is still usable afterwards.
		err = w.repo.Savepoint(ctx, func(ctx context.Context) error {
			_, err := w.repo.UpdateContact(ctx, app.ContactChange{ID: a.ID, Version: 1, Email: ptr("beto@example.com"), Now: now})
			return err
		})
		require.ErrorIs(t, err, domain.ErrDuplicateEmail)
		require.NotContains(t, err.Error(), "beto@example.com")
		err = w.repo.Savepoint(ctx, func(ctx context.Context) error {
			_, err := w.repo.UpdateContact(ctx, app.ContactChange{ID: a.ID, Version: 1, Phone: ptr("+34600000002"), Now: now})
			return err
		})
		require.ErrorIs(t, err, domain.ErrDuplicatePhone)

		got, err := w.repo.UpdateContact(ctx, app.ContactChange{ID: a.ID, Version: 1, Name: ptr("Ana María"), Email: ptr("ana@example.com"), Now: now})
		require.NoError(t, err)
		require.Equal(t, 2, got.Version)
		require.Equal(t, "Ana María", *got.Name)
	})
	_ = b
}

func TestRepo_Savepoint_UndoesEverythingInsideWithoutDeleting(t *testing.T) {
	w := newWorld(t)
	keep := w.newContact(w.ctxA, t, nil, nil, nil)
	lost := uuid.New()
	boom := errors.New("lost the race")

	w.in(w.ctxA, t, func(ctx context.Context) {
		err := w.repo.Savepoint(ctx, func(ctx context.Context) error {
			_, ok, err := w.repo.InsertContact(ctx, app.NewContact{ID: lost, Now: now})
			require.NoError(t, err)
			require.True(t, ok)
			require.NoError(t, w.repo.InsertEvent(ctx, app.NewEvent{ID: uuid.New(), ContactID: lost, Event: domain.Event{Kind: domain.EventCreated}, Now: now}))
			// Inside the savepoint the new contact exists.
			_, err = w.repo.GetContact(ctx, lost, app.LockNone)
			require.NoError(t, err)
			return boom
		})
		require.ErrorIs(t, err, boom)
		// After the rollback: gone, with its event, though omni_app cannot DELETE events.
		_, err = w.repo.GetContact(ctx, lost, app.LockNone)
		require.ErrorIs(t, err, domain.ErrNotFound)
		// The outer transaction works and keeps what was done before.
		_, err = w.repo.GetContact(ctx, keep.ID, app.LockNone)
		require.NoError(t, err)

		// A savepoint that succeeds keeps its work; they nest.
		require.NoError(t, w.repo.Savepoint(ctx, func(ctx context.Context) error {
			err := w.repo.Savepoint(ctx, func(ctx context.Context) error {
				_, _, err := w.repo.InsertContact(ctx, app.NewContact{ID: lost, Now: now})
				return err
			})
			require.NoError(t, err)
			return nil
		}))
		_, err = w.repo.GetContact(ctx, lost, app.LockNone)
		require.NoError(t, err)
	})
	var events int
	require.NoError(t, w.d.Pool.QueryRow(context.Background(), `SELECT count(*) FROM contact_events WHERE contact_id = $1`, lost).Scan(&events))
	require.Zero(t, events)
}

func TestRepo_StateChangesAreConditional(t *testing.T) {
	w := newWorld(t)
	c := w.newContact(w.ctxA, t, ptr("Ana"), ptr("ana@example.com"), ptr("+34600123456"))
	w.in(w.ctxA, t, func(ctx context.Context) {
		got, ok, err := w.repo.Block(ctx, c.ID, w.user, ptr("spam"), now)
		require.NoError(t, err)
		require.True(t, ok)
		require.NotNil(t, got.BlockedAt)
		require.Equal(t, 2, got.Version)
		_, ok, err = w.repo.Block(ctx, c.ID, w.user, nil, now)
		require.NoError(t, err)
		require.False(t, ok, "already blocked")

		got, ok, err = w.repo.Unblock(ctx, c.ID, now)
		require.NoError(t, err)
		require.True(t, ok)
		require.Nil(t, got.BlockedAt)
		require.Nil(t, got.BlockReason)
		_, ok, _ = w.repo.Unblock(ctx, c.ID, now)
		require.False(t, ok)

		got, ok, err = w.repo.SoftDelete(ctx, c.ID, w.user, now)
		require.NoError(t, err)
		require.True(t, ok)
		require.NotNil(t, got.DeletedAt)
		require.Equal(t, "Ana", *got.Name, "deleting keeps the data")
		_, ok, _ = w.repo.SoftDelete(ctx, c.ID, w.user, now)
		require.False(t, ok)

		got, ok, err = w.repo.Restore(ctx, c.ID, now)
		require.NoError(t, err)
		require.True(t, ok)
		require.Nil(t, got.DeletedAt)
		_, ok, _ = w.repo.Restore(ctx, c.ID, now)
		require.False(t, ok)

		// A deleted contact that writes again comes back, unless blocked.
		_, _, _ = w.repo.SoftDelete(ctx, c.ID, w.user, now)
		got, ok, err = w.repo.RestoreByMessage(ctx, c.ID, now)
		require.NoError(t, err)
		require.True(t, ok)
		require.Nil(t, got.DeletedAt)
		_, _, _ = w.repo.SoftDelete(ctx, c.ID, w.user, now)
		_, _, _ = w.repo.Block(ctx, c.ID, w.user, nil, now) // already deleted: not blockable
		require.NoError(t, w.repo.SetNameIfEmpty(ctx, c.ID, "Other", now))
		got, _ = w.repo.GetContact(ctx, c.ID, app.LockNone)
		require.Equal(t, "Ana", *got.Name, "a name is never overwritten")
	})
}

func TestRepo_Erase_KeepsOnlyTheIDAndIsIrreversible(t *testing.T) {
	w := newWorld(t)
	c := w.newContact(w.ctxA, t, ptr("Ana"), ptr("ana@example.com"), ptr("+34600123456"))
	w.in(w.ctxA, t, func(ctx context.Context) {
		_, ok, err := w.repo.Block(ctx, c.ID, w.user, ptr("spam"), now)
		require.NoError(t, err)
		require.True(t, ok)
		_, err = w.repo.InsertNote(ctx, app.NewNote{ID: uuid.New(), ContactID: c.ID, AuthorID: w.user, Body: "private", Now: now})
		require.NoError(t, err)
		_, ok, err = w.repo.InsertIdentity(ctx, app.NewIdentity{ID: uuid.New(), ContactID: c.ID, ConnectionID: w.connA, ExternalID: "34600123456", Now: now})
		require.NoError(t, err)
		require.True(t, ok)

		got, ok, err := w.repo.Erase(ctx, c.ID, w.user, now)
		require.NoError(t, err)
		require.True(t, ok)
		require.NotNil(t, got.ErasedAt)
		require.Nil(t, got.Name)
		require.Nil(t, got.Email)
		require.Nil(t, got.Phone)
		require.Nil(t, got.BlockedAt)
		require.NotNil(t, got.DeletedAt)
		require.NoError(t, w.repo.DeleteNotes(ctx, c.ID))
		require.NoError(t, w.repo.DeleteIdentities(ctx, c.ID))

		_, ok, _ = w.repo.Erase(ctx, c.ID, w.user, now)
		require.False(t, ok, "already erased")
		_, ok, _ = w.repo.Restore(ctx, c.ID, now)
		require.False(t, ok, "erasing is irreversible")
		_, ok, _ = w.repo.RestoreByMessage(ctx, c.ID, now)
		require.False(t, ok)
		notes, err := w.repo.ListNotes(ctx, c.ID, nil, 10)
		require.NoError(t, err)
		require.Empty(t, notes)
		ids, err := w.repo.ListIdentities(ctx, c.ID)
		require.NoError(t, err)
		require.Empty(t, ids)
	})
	// The freed number can belong to a new contact.
	w.newContact(w.ctxA, t, nil, nil, ptr("+34600123456"))
}

func TestRepo_Identities(t *testing.T) {
	w := newWorld(t)
	c := w.newContact(w.ctxA, t, nil, nil, nil)
	w.in(w.ctxA, t, func(ctx context.Context) {
		n := app.NewIdentity{ID: uuid.New(), ContactID: c.ID, ConnectionID: w.connA, ExternalID: "34600123456", Now: now}
		i, ok, err := w.repo.InsertIdentity(ctx, n)
		require.NoError(t, err)
		require.True(t, ok)
		require.Equal(t, c.ID, i.ContactID)

		// The second insert of the same identity loses without an error.
		n.ID = uuid.New()
		_, ok, err = w.repo.InsertIdentity(ctx, n)
		require.NoError(t, err)
		require.False(t, ok)

		got, err := w.repo.FindIdentity(ctx, w.connA, "34600123456")
		require.NoError(t, err)
		require.Equal(t, i.ID, got.ID)
		_, err = w.repo.FindIdentity(ctx, w.connA, "other")
		require.ErrorIs(t, err, domain.ErrNotFound)

		// A connection of another company: a typed error, in a savepoint so the
		// transaction survives (a foreign key violation aborts it).
		err = w.repo.Savepoint(ctx, func(ctx context.Context) error {
			_, _, err := w.repo.InsertIdentity(ctx, app.NewIdentity{ID: uuid.New(), ContactID: c.ID, ConnectionID: w.connB, ExternalID: "x", Now: now})
			return err
		})
		require.ErrorIs(t, err, domain.ErrConnectionNotInTenant)
		list, err := w.repo.ListIdentities(ctx, c.ID)
		require.NoError(t, err)
		require.Len(t, list, 1)
	})
	// The company B sees no identity of A, and the same external id is free there.
	w.in(w.ctxB, t, func(ctx context.Context) {
		_, err := w.repo.FindIdentity(ctx, w.connA, "34600123456")
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestRepo_NotesAndEvents(t *testing.T) {
	w := newWorld(t)
	c := w.newContact(w.ctxA, t, nil, nil, nil)
	w.in(w.ctxA, t, func(ctx context.Context) {
		var ids []uuid.UUID
		for i := range 5 {
			n, err := w.repo.InsertNote(ctx, app.NewNote{ID: uuid.New(), ContactID: c.ID, AuthorID: w.user, Body: fmt.Sprintf("note %d", i), Now: now.Add(time.Duration(i) * time.Minute)})
			require.NoError(t, err)
			ids = append(ids, n.ID)
			require.NoError(t, w.repo.InsertEvent(ctx, app.NewEvent{
				ID: uuid.New(), ContactID: c.ID, Event: domain.Event{Kind: domain.EventUpdated, Fields: []string{"name", "email"}},
				ActorID: &w.user, Now: now.Add(time.Duration(i) * time.Minute),
			}))
		}
		// Newest first, in pages, without repeating or skipping.
		var seen []string
		var after *app.PageAfter
		for range 3 {
			page, err := w.repo.ListNotes(ctx, c.ID, after, 2)
			require.NoError(t, err)
			for _, n := range page {
				seen = append(seen, n.Body)
			}
			if len(page) < 2 {
				break
			}
			last := page[len(page)-1]
			after = &app.PageAfter{CreatedAt: last.CreatedAt, ID: last.ID}
		}
		require.Equal(t, []string{"note 4", "note 3", "note 2", "note 1", "note 0"}, seen)

		n, err := w.repo.UpdateNote(ctx, c.ID, ids[0], "edited", now)
		require.NoError(t, err)
		require.Equal(t, "edited", n.Body)
		require.NotNil(t, n.EditedAt)
		// A note is looked up with its contact: another contact's id finds nothing.
		_, err = w.repo.GetNote(ctx, uuid.New(), ids[0])
		require.ErrorIs(t, err, domain.ErrNotFound)

		deleted, err := w.repo.DeleteNote(ctx, c.ID, ids[1])
		require.NoError(t, err)
		require.True(t, deleted)
		deleted, err = w.repo.DeleteNote(ctx, c.ID, ids[1])
		require.NoError(t, err)
		require.False(t, deleted)

		events, err := w.repo.ListEvents(ctx, c.ID, nil, 10)
		require.NoError(t, err)
		require.Len(t, events, 5)
		require.Equal(t, []string{"name", "email"}, events[0].Fields)
		require.Equal(t, domain.EventUpdated, events[0].Kind)
		require.Equal(t, &w.user, events[0].ActorID)
		require.True(t, events[0].CreatedAt.After(events[4].CreatedAt))
	})
}

func TestRepo_Lists_KeysetWithUnnamedContactsAndSearch(t *testing.T) {
	w := newWorld(t)
	names := []*string{ptr("Zoe"), ptr("ana"), nil, ptr("Beto"), nil, ptr("Álvaro"), nil, ptr("beto")}
	for i, n := range names {
		w.newContact(w.ctxA, t, n, ptr(fmt.Sprintf("c%d@example.com", i)), nil)
	}
	w.newContact(w.ctxB, t, ptr("Other company"), nil, nil)
	// A deleted one is only listed with Deleted.
	gone := w.newContact(w.ctxA, t, ptr("Gone"), nil, nil)
	w.in(w.ctxA, t, func(ctx context.Context) {
		_, _, err := w.repo.SoftDelete(ctx, gone.ID, w.user, now)
		require.NoError(t, err)
	})

	type row struct {
		domain.Contact
		key string
	}
	byNameList := func(ctx context.Context, f app.ListFilter) ([]row, error) {
		page, err := w.repo.ListByName(ctx, f)
		out := make([]row, len(page))
		for i, p := range page {
			out[i] = row{p.Contact, p.SortKey}
		}
		return out, err
	}
	byCreatedList := func(ctx context.Context, f app.ListFilter) ([]row, error) {
		page, err := w.repo.ListByCreated(ctx, f)
		out := make([]row, len(page))
		for i, p := range page {
			out[i] = row{Contact: p}
		}
		return out, err
	}
	walk := func(list func(context.Context, app.ListFilter) ([]row, error), cursor func(row) *domain.Cursor, f app.ListFilter) []row {
		var all []row
		w.in(w.ctxA, t, func(ctx context.Context) {
			f.Limit = 3
			for range 10 {
				page, err := list(ctx, f)
				require.NoError(t, err)
				all = append(all, page...)
				if len(page) < f.Limit {
					return
				}
				f.After = cursor(page[len(page)-1])
			}
			t.Fatal("pagination did not end")
		})
		return all
	}
	byName := func(c row) *domain.Cursor {
		return &domain.Cursor{Sort: "name", ID: c.ID, NameIsNull: c.Name == nil, Key: c.key}
	}
	got := walk(byNameList, byName, app.ListFilter{})
	require.Len(t, got, 8, "every contact once: none skipped, none repeated")
	var order []string
	for _, c := range got {
		if c.Name == nil {
			order = append(order, "-")
		} else {
			order = append(order, strings.ToLower(*c.Name)) // "Beto" and "beto" tie: the id decides
		}
	}
	// Binary order of the lower-case name ("C" collation): Á after z; then the unnamed ones.
	require.Equal(t, []string{"ana", "beto", "beto", "zoe", "álvaro", "-", "-", "-"}, order)

	got = walk(byCreatedList, func(c row) *domain.Cursor {
		return &domain.Cursor{Sort: "recent", ID: c.ID, CreatedAt: c.CreatedAt}
	}, app.ListFilter{})
	require.Len(t, got, 8)

	w.in(w.ctxA, t, func(ctx context.Context) {
		deleted, err := w.repo.ListByName(ctx, app.ListFilter{Deleted: true, Limit: 10})
		require.NoError(t, err)
		require.Len(t, deleted, 1)
		require.Equal(t, gone.ID, deleted[0].ID)

		s1, err := domain.ParseSearch("BET")
		require.NoError(t, err)
		found, err := w.repo.ListByName(ctx, app.ListFilter{Search: s1, Limit: 10})
		require.NoError(t, err)
		require.Len(t, found, 2)
		s2, err := domain.ParseSearch("c3@exam")
		require.NoError(t, err)
		found, err = w.repo.ListByName(ctx, app.ListFilter{Search: s2, Limit: 10})
		require.NoError(t, err)
		require.Len(t, found, 1)
	})
}
