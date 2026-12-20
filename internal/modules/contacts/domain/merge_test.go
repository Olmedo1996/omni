package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
)

func s(v string) *string { return &v }

func TestProposePicks_TakesTheOtherOnlyWhenTheKeptIsEmpty(t *testing.T) {
	kept := domain.Contact{Name: s("Ana"), Email: nil, Phone: s("+34600000001")}
	other := domain.Contact{Name: s("Ana Pérez"), Email: s("ana@example.com"), Phone: nil}
	require.Equal(t, domain.MergePicks{Name: domain.PickKept, Email: domain.PickOther, Phone: domain.PickKept},
		domain.ProposePicks(kept, other))
}

func TestMergePicks_Valid(t *testing.T) {
	require.True(t, domain.MergePicks{Name: domain.PickKept, Email: domain.PickOther, Phone: domain.PickKept}.Valid())
	require.False(t, domain.MergePicks{Name: domain.PickKept, Email: "", Phone: domain.PickKept}.Valid())
	require.False(t, domain.MergePicks{Name: "both", Email: domain.PickKept, Phone: domain.PickKept}.Valid())
}

func TestMergedFields_NamesOnlyTheFieldsThatChange(t *testing.T) {
	kept := domain.Contact{Name: s("Ana"), Email: s("ana@example.com")}
	other := domain.Contact{Name: s("Ana Pérez"), Email: s("ana@example.com"), Phone: s("+34600000001")}
	f, changed := domain.MergedFields(kept, other, domain.MergePicks{Name: domain.PickOther, Email: domain.PickOther, Phone: domain.PickOther})
	require.Equal(t, "Ana Pérez", *f.Name)
	require.Equal(t, "+34600000001", *f.Phone)
	require.Equal(t, []string{"name", "phone"}, changed, "the same email is no change")
}

func TestCheckMergeable(t *testing.T) {
	now := time.Now()
	a, b := domain.Contact{ID: uuid.New()}, domain.Contact{ID: uuid.New()}
	require.NoError(t, domain.CheckMergeable(a, b))
	require.ErrorIs(t, domain.CheckMergeable(a, a), domain.ErrSameContact)
	into := a.ID
	require.ErrorIs(t, domain.CheckMergeable(a, domain.Contact{ID: b.ID, MergedIntoID: &into, MergedAt: &now, DeletedAt: &now}), domain.ErrContactMerged)
	require.ErrorIs(t, domain.CheckMergeable(a, domain.Contact{ID: b.ID, DeletedAt: &now}), domain.ErrContactDeleted)
	require.ErrorIs(t, domain.CheckMergeable(domain.Contact{ID: a.ID, ErasedAt: &now, DeletedAt: &now}, b), domain.ErrContactErased)
}

func TestMerge_UndoableDuringTheWindowOnly(t *testing.T) {
	now := time.Now()
	m := domain.Merge{CreatedAt: now.Add(-time.Hour), Undo: &domain.MergeUndo{}}
	require.True(t, m.Undoable(now))
	require.False(t, domain.Merge{CreatedAt: now.Add(-domain.MergeUndoWindow), Undo: &domain.MergeUndo{}}.Undoable(now))
	require.False(t, domain.Merge{CreatedAt: now, Undo: nil}.Undoable(now), "undo data emptied")
	require.False(t, domain.Merge{CreatedAt: now, UndoneAt: &now, Undo: &domain.MergeUndo{}}.Undoable(now))
}

func TestKeptAfterUndo(t *testing.T) {
	blockedAt := time.Now().Add(-time.Hour)
	u := domain.MergeUndo{
		Kept:   domain.ContactState{Name: s("Ana"), Email: s("ana@example.com")},
		Merged: domain.ContactState{Name: s("Ana Pérez"), Phone: s("+34600000001"), BlockedAt: &blockedAt},
	}
	// The kept contact took the name and phone and the block; later someone edited the phone.
	current := domain.Contact{Name: s("Ana Pérez"), Email: s("ana@example.com"), Phone: s("+34600000009"), BlockedAt: &blockedAt}
	f, block := domain.KeptAfterUndo(current, u)
	require.Equal(t, "Ana", *f.Name, "the taken value goes back")
	require.Equal(t, "+34600000009", *f.Phone, "an edit made after the merge stays")
	require.Equal(t, "ana@example.com", *f.Email)
	require.Nil(t, block.BlockedAt, "the block came from the merged contact")

	// Blocked again later by someone: the new block stays.
	later := time.Now()
	current.BlockedAt = &later
	_, block = domain.KeptAfterUndo(current, u)
	require.NotNil(t, block.BlockedAt)
}
