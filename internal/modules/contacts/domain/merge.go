package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// MergeUndoWindow is how long a merge can be undone (spec 0037 §15 P4). After it the undo
// data, which holds personal data, is emptied.
const MergeUndoWindow = 7 * 24 * time.Hour

// Pick says which of the two contacts gives the value of a field in a merge.
type Pick string

// The two sides of a merge.
const (
	PickKept  Pick = "kept"
	PickOther Pick = "other"
)

// MergePicks are the values chosen for name, email and phone in the preview.
type MergePicks struct{ Name, Email, Phone Pick }

// ProposePicks is the preview's proposal: the kept contact's value, or the other's when
// the kept one has none (spec 0037 §4).
func ProposePicks(kept, other Contact) MergePicks {
	pick := func(k, o *string) Pick {
		if k == nil && o != nil {
			return PickOther
		}
		return PickKept
	}
	return MergePicks{Name: pick(kept.Name, other.Name), Email: pick(kept.Email, other.Email), Phone: pick(kept.Phone, other.Phone)}
}

// Valid reports whether every pick is one of the two sides.
func (p MergePicks) Valid() bool {
	ok := func(v Pick) bool { return v == PickKept || v == PickOther }
	return ok(p.Name) && ok(p.Email) && ok(p.Phone)
}

// MergedFields are name, email and phone of the kept contact after a merge, and the names of
// the fields that change.
func MergedFields(kept, other Contact, p MergePicks) (Fields, []string) {
	choose := func(v Pick, k, o *string) *string {
		if v == PickOther {
			return o
		}
		return k
	}
	f := Fields{Name: choose(p.Name, kept.Name, other.Name), Email: choose(p.Email, kept.Email, other.Email), Phone: choose(p.Phone, kept.Phone, other.Phone)}
	var names []string
	if !equalPtr(kept.Name, f.Name) {
		names = append(names, "name")
	}
	if !equalPtr(kept.Email, f.Email) {
		names = append(names, "email")
	}
	if !equalPtr(kept.Phone, f.Phone) {
		names = append(names, "phone")
	}
	return f, names
}

// CheckMergeable says whether two contacts can be merged: distinct, neither deleted, erased
// nor already merged (spec 0037 §5.1).
func CheckMergeable(kept, other Contact) error {
	if kept.ID == other.ID {
		return ErrSameContact
	}
	for _, c := range []Contact{kept, other} {
		switch {
		case c.IsMerged():
			return ErrContactMerged
		case c.IsErased():
			return ErrContactErased
		case c.IsDeleted():
			return ErrContactDeleted
		}
	}
	return nil
}

// ContactState is what undo puts back on a contact: its fields and block as they were.
type ContactState struct {
	Name        *string    `json:"name,omitempty"`
	Email       *string    `json:"email,omitempty"`
	Phone       *string    `json:"phone,omitempty"`
	BlockedAt   *time.Time `json:"blocked_at,omitempty"`
	BlockedBy   *uuid.UUID `json:"blocked_by,omitempty"`
	BlockReason *string    `json:"block_reason,omitempty"`
	// CustomAttributes are the custom attribute values (spec 0038).
	CustomAttributes map[string]any `json:"custom_attributes,omitempty"`
}

// StateOf is the undo state of a contact.
func StateOf(c Contact) ContactState {
	return ContactState{Name: c.Name, Email: c.Email, Phone: c.Phone, BlockedAt: c.BlockedAt, BlockedBy: c.BlockedBy, BlockReason: c.BlockReason,
		CustomAttributes: c.CustomAttributes}
}

// MergedAttributes are the values of the kept contact after a merge: its own, plus those of the
// other contact for the attributes it has no value for (spec 0038 §5.9). changed says whether it
// took any.
func MergedAttributes(kept, other Contact) (map[string]any, bool) {
	out := make(map[string]any, len(kept.CustomAttributes)+len(other.CustomAttributes))
	for k, v := range kept.CustomAttributes {
		out[k] = v
	}
	changed := false
	for k, v := range other.CustomAttributes {
		if _, ok := out[k]; !ok {
			out[k] = v
			changed = true
		}
	}
	return out, changed
}

// KeptAttributesAfterUndo are the values the kept contact keeps when a merge is undone: its
// current ones, except those it took from the merged contact and still holds unchanged, which go.
func KeptAttributesAfterUndo(current Contact, u MergeUndo) map[string]any {
	out := make(map[string]any, len(current.CustomAttributes))
	for k, v := range current.CustomAttributes {
		out[k] = v
	}
	for k, taken := range u.Merged.CustomAttributes {
		if _, had := u.Kept.CustomAttributes[k]; had {
			continue
		}
		if cur, ok := out[k]; ok && sameValue(cur, taken) {
			delete(out, k)
		}
	}
	return out
}

func sameValue(a, b any) bool {
	ja, errA := json.Marshal(a)
	jb, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(ja) == string(jb)
}

// MergeUndo is the undo data of a merge: both contacts as they were and what moved from the
// merged contact to the kept one.
type MergeUndo struct {
	Kept          ContactState `json:"kept"`
	Merged        ContactState `json:"merged"`
	Conversations []uuid.UUID  `json:"conversations"`
	Identities    []uuid.UUID  `json:"identities"`
	Notes         []uuid.UUID  `json:"notes"`
	Visitors      []uuid.UUID  `json:"visitors"`
	// Memories moved with the merge (spec 0064); absent in merges made before it.
	Memories []uuid.UUID `json:"memories,omitempty"`
}

// Merge is a merge of a contact into another (spec 0037).
type Merge struct {
	ID, KeptID, MergedID uuid.UUID
	// ActorID is nil for a merge omni made on its own (Automatic, spec 0065).
	ActorID   *uuid.UUID
	Automatic bool
	CreatedAt time.Time
	UndoneAt  *time.Time
	// Undo is nil once the merge expired, was undone or a contact was erased.
	Undo *MergeUndo
}

// Undoable reports whether the merge can still be undone at now.
func (m Merge) Undoable(now time.Time) bool {
	return m.UndoneAt == nil && m.Undo != nil && now.Sub(m.CreatedAt) < MergeUndoWindow
}

// KeptAfterUndo is what the kept contact keeps when a merge is undone: its current fields,
// except those that still hold the value it took from the merged contact, which go back to
// what it had. The block it took from the merged contact goes too, if it was not blocked
// before and the block is still the merged contact's.
func KeptAfterUndo(current Contact, u MergeUndo) (Fields, ContactState) {
	back := func(cur, before, taken *string) *string {
		if !equalPtr(before, taken) && taken != nil && equalPtr(cur, taken) {
			return before
		}
		return cur
	}
	f := Fields{
		Name:  back(current.Name, u.Kept.Name, u.Merged.Name),
		Email: back(current.Email, u.Kept.Email, u.Merged.Email),
		Phone: back(current.Phone, u.Kept.Phone, u.Merged.Phone),
	}
	block := ContactState{BlockedAt: current.BlockedAt, BlockedBy: current.BlockedBy, BlockReason: current.BlockReason}
	if u.Kept.BlockedAt == nil && u.Merged.BlockedAt != nil && current.BlockedAt != nil && current.BlockedAt.Equal(*u.Merged.BlockedAt) {
		block = ContactState{}
	}
	return f, block
}
