package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
)

var (
	t0    = time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	t1    = t0.Add(time.Hour)
	actor = uuid.MustParse("00000000-0000-7000-8000-000000000001")
)

func str(s string) *string { return &s }

func newContact() domain.Contact {
	return domain.Contact{
		ID: uuid.New(), TenantID: uuid.New(), Version: 3,
		Name: str("Ana"), Email: str("ana@example.com"), Phone: str("+34600123456"),
		CreatedAt: t0, UpdatedAt: t0,
	}
}

func TestContact_Update(t *testing.T) {
	t.Run("changes only the fields that differ and names them", func(t *testing.T) {
		c := newContact()
		r, err := c.Update(domain.Fields{Name: str("Ana García"), Email: c.Email, Phone: nil}, 3, t1)
		require.NoError(t, err)
		require.True(t, r.Changed)
		require.Equal(t, 4, r.Contact.Version)
		require.Equal(t, t1, r.Contact.UpdatedAt)
		require.Equal(t, domain.EventUpdated, r.Event.Kind)
		require.Equal(t, []string{"name", "phone"}, r.Event.Fields, "names of fields, never their values")
		require.Equal(t, "Ana García", *r.Contact.Name)
		require.Nil(t, r.Contact.Phone)
	})
	t.Run("nothing changes: no new version and no event", func(t *testing.T) {
		c := newContact()
		r, err := c.Update(domain.Fields{Name: str("Ana"), Email: str("ana@example.com"), Phone: str("+34600123456")}, 3, t1)
		require.NoError(t, err)
		require.False(t, r.Changed)
		require.Equal(t, 3, r.Contact.Version)
	})
	t.Run("a stale version is a conflict", func(t *testing.T) {
		_, err := newContact().Update(domain.Fields{Name: str("X")}, 2, t1)
		require.ErrorIs(t, err, domain.ErrVersionConflict)
	})
	t.Run("a stale version is a conflict even when nothing would change", func(t *testing.T) {
		c := newContact()
		_, err := c.Update(domain.Fields{Name: c.Name, Email: c.Email, Phone: c.Phone}, 1, t1)
		require.ErrorIs(t, err, domain.ErrVersionConflict)
	})
	t.Run("a deleted contact is not edited", func(t *testing.T) {
		c := newContact()
		d := t0
		c.DeletedAt = &d
		_, err := c.Update(domain.Fields{Name: str("X")}, 3, t1)
		require.ErrorIs(t, err, domain.ErrContactDeleted)
	})
	t.Run("an erased contact is not edited", func(t *testing.T) {
		r, err := newContact().Erase(actor, t0)
		require.NoError(t, err)
		_, err = r.Contact.Update(domain.Fields{Name: str("X")}, r.Contact.Version, t1)
		require.ErrorIs(t, err, domain.ErrContactErased)
	})
}

func TestContact_BlockAndUnblock(t *testing.T) {
	c := newContact()
	r, err := c.Block("  spam  ", actor, t1)
	require.NoError(t, err)
	require.True(t, r.Changed)
	require.Equal(t, domain.EventBlocked, r.Event.Kind)
	require.Empty(t, r.Event.Fields)
	require.True(t, r.Contact.IsBlocked())
	require.Equal(t, "spam", *r.Contact.BlockReason)
	require.Equal(t, actor, *r.Contact.BlockedBy)
	require.Equal(t, 4, r.Contact.Version)

	t.Run("blocking twice changes nothing", func(t *testing.T) {
		again, err := r.Contact.Block("other reason", uuid.New(), t1.Add(time.Hour))
		require.NoError(t, err)
		require.False(t, again.Changed)
		require.Equal(t, "spam", *again.Contact.BlockReason, "the first block stays")
		require.Equal(t, 4, again.Contact.Version)
	})
	t.Run("the reason is optional and limited", func(t *testing.T) {
		b, err := c.Block("   ", actor, t1)
		require.NoError(t, err)
		require.Nil(t, b.Contact.BlockReason)
		_, err = c.Block(strings.Repeat("ñ", 501), actor, t1)
		require.Error(t, err)
		b, err = c.Block(strings.Repeat("ñ", 500), actor, t1)
		require.NoError(t, err)
		require.Len(t, []rune(*b.Contact.BlockReason), 500)
	})
	t.Run("unblock clears author, date and reason", func(t *testing.T) {
		u, err := r.Contact.Unblock(t1.Add(time.Hour))
		require.NoError(t, err)
		require.True(t, u.Changed)
		require.Equal(t, domain.EventUnblocked, u.Event.Kind)
		require.False(t, u.Contact.IsBlocked())
		require.Nil(t, u.Contact.BlockedBy)
		require.Nil(t, u.Contact.BlockReason)
	})
	t.Run("unblocking a contact that is not blocked changes nothing", func(t *testing.T) {
		u, err := c.Unblock(t1)
		require.NoError(t, err)
		require.False(t, u.Changed)
	})
	t.Run("a deleted contact is neither blocked nor unblocked", func(t *testing.T) {
		d, _ := c.Delete(actor, t1)
		_, err := d.Contact.Block("x", actor, t1)
		require.ErrorIs(t, err, domain.ErrContactDeleted)
		b, _ := c.Block("x", actor, t1)
		d, _ = b.Contact.Delete(actor, t1)
		_, err = d.Contact.Unblock(t1)
		require.ErrorIs(t, err, domain.ErrContactDeleted)
	})
	t.Run("an erased contact cannot be blocked", func(t *testing.T) {
		e, _ := c.Erase(actor, t1)
		_, err := e.Contact.Block("x", actor, t1)
		require.ErrorIs(t, err, domain.ErrContactErased)
	})
}

func TestContact_DeleteAndRestore(t *testing.T) {
	c := newContact()
	d, err := c.Delete(actor, t1)
	require.NoError(t, err)
	require.True(t, d.Changed)
	require.Equal(t, domain.EventDeleted, d.Event.Kind)
	require.True(t, d.Contact.IsDeleted())
	require.Equal(t, actor, *d.Contact.DeletedBy)
	require.Equal(t, "ana@example.com", *d.Contact.Email, "soft delete keeps the data")
	require.Equal(t, 4, d.Contact.Version)

	t.Run("deleting twice is a no-op, not an error", func(t *testing.T) {
		again, err := d.Contact.Delete(uuid.New(), t1.Add(time.Hour))
		require.NoError(t, err)
		require.False(t, again.Changed)
		require.Equal(t, actor, *again.Contact.DeletedBy)
	})
	t.Run("restore brings it back", func(t *testing.T) {
		r, err := d.Contact.Restore(t1.Add(time.Hour))
		require.NoError(t, err)
		require.True(t, r.Changed)
		require.Equal(t, domain.EventRestored, r.Event.Kind)
		require.False(t, r.Contact.IsDeleted())
		require.Nil(t, r.Contact.DeletedBy)
	})
	t.Run("restoring a contact that is not deleted is a no-op", func(t *testing.T) {
		r, err := c.Restore(t1)
		require.NoError(t, err)
		require.False(t, r.Changed)
	})
	t.Run("an erased contact cannot be restored", func(t *testing.T) {
		e, _ := c.Erase(actor, t1)
		_, err := e.Contact.Restore(t1)
		require.ErrorIs(t, err, domain.ErrContactErased)
	})
	t.Run("deleting an erased contact is a no-op", func(t *testing.T) {
		e, _ := c.Erase(actor, t1)
		r, err := e.Contact.Delete(actor, t1)
		require.NoError(t, err)
		require.False(t, r.Changed)
	})
}

func TestContact_RestoreByMessage(t *testing.T) {
	c := newContact()
	d, _ := c.Delete(actor, t1)

	r, err := d.Contact.RestoreByMessage(t1.Add(time.Hour))
	require.NoError(t, err)
	require.True(t, r.Changed)
	require.Equal(t, domain.EventRestoredByMessage, r.Event.Kind)
	require.False(t, r.Contact.IsDeleted())

	t.Run("a blocked contact stays deleted", func(t *testing.T) {
		b, _ := c.Block("spam", actor, t1)
		bd, _ := b.Contact.Delete(actor, t1)
		r, err := bd.Contact.RestoreByMessage(t1.Add(time.Hour))
		require.NoError(t, err)
		require.False(t, r.Changed)
		require.True(t, r.Contact.IsDeleted())
	})
	t.Run("an active contact is untouched", func(t *testing.T) {
		r, err := c.RestoreByMessage(t1)
		require.NoError(t, err)
		require.False(t, r.Changed)
	})
	t.Run("an erased contact never comes back", func(t *testing.T) {
		e, _ := c.Erase(actor, t1)
		r, err := e.Contact.RestoreByMessage(t1)
		require.NoError(t, err)
		require.False(t, r.Changed)
		require.True(t, r.Contact.IsErased())
	})
}

func TestContact_Erase(t *testing.T) {
	c := newContact()
	b, _ := c.Block("spam", actor, t1)

	e, err := b.Contact.Erase(actor, t1.Add(time.Hour))
	require.NoError(t, err)
	require.True(t, e.Changed)
	require.Equal(t, domain.EventErased, e.Event.Kind)
	require.Empty(t, e.Event.Fields, "the event carries no personal data, not even field names")
	got := e.Contact
	require.Nil(t, got.Name)
	require.Nil(t, got.Email)
	require.Nil(t, got.Phone)
	require.False(t, got.IsBlocked(), "the block is lost with the data (spec 0007 §14)")
	require.Nil(t, got.BlockedBy)
	require.Nil(t, got.BlockReason)
	require.True(t, got.IsDeleted())
	require.True(t, got.IsErased())
	require.Equal(t, actor, *got.DeletedBy)
	require.Equal(t, c.ID, got.ID, "the id stays so conversations and reports keep their reference")
	require.Equal(t, 5, got.Version)

	t.Run("erasing keeps who and when a previous delete happened", func(t *testing.T) {
		other := uuid.New()
		d, _ := c.Delete(other, t1)
		e, err := d.Contact.Erase(actor, t1.Add(time.Hour))
		require.NoError(t, err)
		require.Equal(t, other, *e.Contact.DeletedBy)
		require.Equal(t, t1, *e.Contact.DeletedAt)
	})
	t.Run("erasing twice is a no-op", func(t *testing.T) {
		again, err := e.Contact.Erase(actor, t1.Add(2*time.Hour))
		require.NoError(t, err)
		require.False(t, again.Changed)
	})
}
