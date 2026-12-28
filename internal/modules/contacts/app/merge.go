package app

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// PolicyMerge limits merges and undos per person (spec 0037 §7).
const PolicyMerge = "contacts_merge_user"

// ErrMergeUnavailable means the process was built without the modules a merge moves rows of.
var ErrMergeUnavailable = errors.New("contacts: merging is not available in this process")

// MergeSide is one of the two contacts of a merge preview with what would move.
type MergeSide struct {
	Contact       ContactView
	Conversations int
	Notes         int
}

// MergePreview is what the screen shows before a merge (spec 0037 §7).
type MergePreview struct {
	Kept, Other MergeSide
	// SuggestedKeptID is the contact with more conversations (the kept one on a tie).
	SuggestedKeptID uuid.UUID
	Picks           domain.MergePicks
	// ConflictInboxes are the inboxes where both have an active conversation: merging is
	// refused until one is resolved.
	ConflictInboxes []InboxRef
}

// MergeInput is a merge of OtherID into the kept contact, at the versions of the preview.
type MergeInput struct {
	OtherID                   uuid.UUID
	KeptVersion, OtherVersion int
	Picks                     domain.MergePicks
}

// UndoResult is the outcome of undoing a merge. ClearedFields are the fields of the
// restored contact that came back empty because another contact took the value meanwhile.
type UndoResult struct {
	Kept, Restored ContactView
	ClearedFields  []string
}

// MergeView is a contact with the merges into it that can still be undone.
type MergeView struct {
	ID, MergedID uuid.UUID
	MergedName   *string
	// ActorID is nil for a merge omni made on its own.
	ActorID   *uuid.UUID
	Automatic bool
	ActorName string
	CreatedAt time.Time
	UndoUntil time.Time
}

func (s *Service) allowMerge(ctx context.Context, a Actor) error {
	if s.d.Limiter == nil {
		return nil
	}
	if ok, retry := s.d.Limiter.Allow(ctx, PolicyMerge, a.UserID.String()); !ok {
		return &domain.RateLimitedError{RetryAfter: retry}
	}
	return nil
}

// PreviewMerge shows two contacts side by side before merging other into kept.
func (s *Service) PreviewMerge(ctx context.Context, keptID, otherID uuid.UUID) (MergePreview, error) {
	if _, err := s.d.Auth.Authorize(ctx, PermMerge); err != nil {
		return MergePreview{}, err
	}
	if s.d.Conversations == nil {
		return MergePreview{}, ErrMergeUnavailable
	}
	var out MergePreview
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		kept, err := s.d.Repo.GetContact(ctx, keptID, LockNone)
		if err != nil {
			return err
		}
		other, err := s.d.Repo.GetContact(ctx, otherID, LockNone)
		if err != nil {
			return err
		}
		if err := domain.CheckMergeable(kept, other); err != nil {
			return err
		}
		if out.Kept, err = s.mergeSide(ctx, kept); err != nil {
			return err
		}
		if out.Other, err = s.mergeSide(ctx, other); err != nil {
			return err
		}
		out.SuggestedKeptID = kept.ID
		if out.Other.Conversations > out.Kept.Conversations {
			out.SuggestedKeptID = other.ID
		}
		out.Picks = domain.ProposePicks(kept, other)
		out.ConflictInboxes, err = s.d.Conversations.ActiveInboxConflicts(ctx, kept.ID, other.ID)
		return err
	})
	if out.ConflictInboxes == nil {
		out.ConflictInboxes = []InboxRef{}
	}
	return out, err
}

func (s *Service) mergeSide(ctx context.Context, c domain.Contact) (MergeSide, error) {
	v, err := s.view(ctx, c)
	if err != nil {
		return MergeSide{}, err
	}
	side := MergeSide{Contact: v}
	if side.Conversations, err = s.d.Conversations.CountForContact(ctx, c.ID); err != nil {
		return MergeSide{}, err
	}
	side.Notes, err = s.d.Repo.CountNotes(ctx, c.ID)
	return side, err
}

// Merge merges in.OtherID into keptID (spec 0037 §4-§6): the kept contact takes the picked
// fields, the conversations, identities, notes and widget sessions of the other, and the
// other stays deleted and pointing to it. One transaction; both rows are locked in id order.
func (s *Service) Merge(ctx context.Context, keptID uuid.UUID, in MergeInput) (ContactView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermMerge)
	if err != nil {
		return ContactView{}, err
	}
	if s.d.Conversations == nil {
		return ContactView{}, ErrMergeUnavailable
	}
	if keptID == in.OtherID {
		return ContactView{}, domain.ErrSameContact
	}
	if !in.Picks.Valid() {
		return ContactView{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "fields", Code: domain.CodeInvalid}}}
	}
	if err := s.allowMerge(ctx, a); err != nil {
		return ContactView{}, err
	}
	var out ContactView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		kept, other, err := s.lockPair(ctx, keptID, in.OtherID)
		if err != nil {
			return err
		}
		// A repeated request: the merge it asked for is already done.
		if other.IsMerged() && *other.MergedIntoID == kept.ID {
			if m, err := s.d.Repo.LatestMergeOf(ctx, other.ID); err == nil && m.KeptID == kept.ID && m.ActorID != nil && *m.ActorID == a.UserID {
				out, err = s.view(ctx, kept)
				return err
			}
		}
		if err := domain.CheckMergeable(kept, other); err != nil {
			return err
		}
		if kept.Version != in.KeptVersion || other.Version != in.OtherVersion {
			return domain.ErrVersionConflict
		}
		conflicts, err := s.d.Conversations.ActiveInboxConflicts(ctx, kept.ID, other.ID)
		if err != nil {
			return err
		}
		if len(conflicts) > 0 {
			ids := make([]uuid.UUID, len(conflicts))
			for i, c := range conflicts {
				ids[i] = c.ID
			}
			return &domain.OpenConversationError{InboxIDs: ids}
		}
		now := s.now()
		actor := a.UserID
		stored, _, changed, err := s.mergeLocked(ctx, &actor, kept, other, in.Picks, now)
		if err != nil {
			return err
		}
		// Names of fields only: a contact's data stays out of the log, which outlives an erasure.
		if err := audit.Record(ctx, audit.Event{Action: "contact.merged", TargetType: audit.TargetContact, TargetID: kept.ID,
			Changes: []audit.Change{{Field: "merged_contact_id", New: other.ID.String()}, {Field: "fields", New: changed}}}); err != nil {
			return err
		}
		out, err = s.view(ctx, stored)
		return err
	})
	if err == nil {
		s.securityEvent(ctx, SecurityEvent{Action: ActionMerge, Result: "ok", TenantID: a.TenantID, Actor: a.UserID, Contact: keptID})
		s.countAction(ctx, ActionMerge)
	}
	return out, err
}

// mergeLocked merges other into kept, both already locked and checked: the moves, the undo
// data, the history and the duplicate pairs (spec 0065). A nil actor is omni.
func (s *Service) mergeLocked(ctx context.Context, actor *uuid.UUID, kept, other domain.Contact, picks domain.MergePicks, now time.Time) (domain.Contact, uuid.UUID, []string, error) {
	fields, changed := domain.MergedFields(kept, other, picks)
	undo := domain.MergeUndo{Kept: domain.StateOf(kept), Merged: domain.StateOf(other)}

	// The other first: it frees its email and phone for the kept one.
	if _, ok, err := s.d.Repo.MergeAway(ctx, other.ID, other.Version, kept.ID, actor, now); err != nil {
		return domain.Contact{}, uuid.Nil, nil, err
	} else if !ok {
		return domain.Contact{}, uuid.Nil, nil, domain.ErrVersionConflict
	}
	values := ContactValues{
		ID: kept.ID, Version: kept.Version, Name: fields.Name, Email: fields.Email, Phone: fields.Phone,
		BlockedAt: kept.BlockedAt, BlockedBy: kept.BlockedBy, BlockReason: kept.BlockReason, Now: now,
	}
	if !kept.IsBlocked() && other.IsBlocked() {
		values.BlockedAt, values.BlockedBy, values.BlockReason = other.BlockedAt, other.BlockedBy, other.BlockReason
		changed = append(changed, "blocked")
	}
	stored, ok, err := s.d.Repo.SetMerged(ctx, values)
	if err != nil {
		return domain.Contact{}, uuid.Nil, nil, err
	}
	if !ok {
		return domain.Contact{}, uuid.Nil, nil, domain.ErrVersionConflict
	}
	if attrs, took := domain.MergedAttributes(kept, other); took {
		if err := s.d.Repo.ReplaceAttributes(ctx, kept.ID, attrs); err != nil {
			return domain.Contact{}, uuid.Nil, nil, err
		}
		stored.CustomAttributes = attrs
		changed = append(changed, "custom_attributes")
	}
	if undo.Identities, err = s.d.Repo.MoveIdentities(ctx, other.ID, kept.ID); err != nil {
		return domain.Contact{}, uuid.Nil, nil, err
	}
	if undo.Notes, err = s.d.Repo.MoveNotes(ctx, other.ID, kept.ID); err != nil {
		return domain.Contact{}, uuid.Nil, nil, err
	}
	if undo.Memories, err = s.d.Repo.MoveMemories(ctx, other.ID, kept.ID); err != nil {
		return domain.Contact{}, uuid.Nil, nil, err
	}
	if undo.Conversations, err = s.d.Conversations.MoveAll(ctx, other.ID, kept.ID); err != nil {
		return domain.Contact{}, uuid.Nil, nil, err
	}
	if s.d.Visitors != nil {
		if undo.Visitors, err = s.d.Visitors.MoveAll(ctx, other.ID, kept.ID); err != nil {
			return domain.Contact{}, uuid.Nil, nil, err
		}
	}
	mergeID := s.d.IDs.New()
	if err := s.d.Repo.InsertMerge(ctx, NewMerge{
		ID: mergeID, KeptID: kept.ID, MergedID: other.ID, ActorID: actor, Undo: undo, Now: now,
	}); err != nil {
		return domain.Contact{}, uuid.Nil, nil, err
	}
	if err := s.mergeEvents(ctx, domain.EventMerged, actor, mergeID, kept.ID, other.ID, changed, now); err != nil {
		return domain.Contact{}, uuid.Nil, nil, err
	}
	// A value the kept contact took keeps the proof it had (spec 0065).
	if err := s.carryProofs(ctx, kept, other); err != nil {
		return domain.Contact{}, uuid.Nil, nil, err
	}
	if err := s.mergePairs(ctx, actor, kept.ID, other.ID, now); err != nil {
		return domain.Contact{}, uuid.Nil, nil, err
	}
	return stored, mergeID, changed, nil
}

// lockPair locks both contacts FOR NO KEY UPDATE in id order, so two merges of the same pair
// (in either direction) take turns instead of deadlocking.
func (s *Service) lockPair(ctx context.Context, keptID, otherID uuid.UUID) (kept, other domain.Contact, err error) {
	first, second := keptID, otherID
	if second.String() < first.String() {
		first, second = second, first
	}
	got := map[uuid.UUID]domain.Contact{}
	for _, id := range []uuid.UUID{first, second} {
		c, err := s.d.Repo.GetContact(ctx, id, LockUpdate)
		if err != nil {
			return domain.Contact{}, domain.Contact{}, err
		}
		got[id] = c
	}
	return got[keptID], got[otherID], nil
}

// mergeEvents writes the history entry on both contacts: the kept one lists the fields that
// changed, the other none. Names only, never values.
func (s *Service) mergeEvents(ctx context.Context, kind domain.EventKind, actor *uuid.UUID, mergeID, keptID, otherID uuid.UUID, fields []string, now time.Time) error {
	if err := s.d.Repo.InsertEvent(ctx, NewEvent{
		ID: s.d.IDs.New(), ContactID: keptID, Event: domain.Event{Kind: kind, Fields: fields},
		ActorID: actor, Now: now, OtherContactID: &otherID, MergeID: &mergeID,
	}); err != nil {
		return err
	}
	return s.d.Repo.InsertEvent(ctx, NewEvent{
		ID: s.d.IDs.New(), ContactID: otherID, Event: domain.Event{Kind: kind},
		ActorID: actor, Now: now, OtherContactID: &keptID, MergeID: &mergeID,
	})
}

// UndoMerge undoes a merge into keptID during its window (spec 0037 §4): the merged contact
// comes back with its fields, block, identities, notes, widget sessions and conversations,
// plus the conversations started since through an identity that goes back with it.
func (s *Service) UndoMerge(ctx context.Context, keptID, mergeID uuid.UUID) (UndoResult, error) {
	a, err := s.d.Auth.Authorize(ctx, PermMerge)
	if err != nil {
		return UndoResult{}, err
	}
	if s.d.Conversations == nil {
		return UndoResult{}, ErrMergeUnavailable
	}
	if err := s.allowMerge(ctx, a); err != nil {
		return UndoResult{}, err
	}
	var out UndoResult
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		m, err := s.d.Repo.GetMergeForUpdate(ctx, mergeID)
		if err != nil {
			return err
		}
		if m.KeptID != keptID {
			return domain.ErrNotFound
		}
		now := s.now()
		if !m.Undoable(now) {
			return domain.ErrMergeNotUndoable
		}
		kept, merged, err := s.lockPair(ctx, m.KeptID, m.MergedID)
		if err != nil {
			return err
		}
		if kept.IsDeleted() || !merged.IsMerged() || *merged.MergedIntoID != kept.ID || merged.IsErased() {
			return domain.ErrMergeNotUndoable
		}
		u := *m.Undo
		undoer := a.UserID
		if ok, err := s.d.Repo.MarkMergeUndone(ctx, m.ID, a.UserID, now.Add(-domain.MergeUndoWindow), now); err != nil {
			return err
		} else if !ok {
			return domain.ErrMergeNotUndoable
		}

		// The kept contact first: it frees the values it took from the merged one.
		fields, block := domain.KeptAfterUndo(kept, u)
		keptStored, ok, err := s.d.Repo.SetMerged(ctx, ContactValues{
			ID: kept.ID, Version: kept.Version, Name: fields.Name, Email: fields.Email, Phone: fields.Phone,
			BlockedAt: block.BlockedAt, BlockedBy: block.BlockedBy, BlockReason: block.BlockReason, Now: now,
		})
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrMergeNotUndoable
		}
		keptAttrs, err := s.definedOnly(ctx, domain.KeptAttributesAfterUndo(kept, u))
		if err != nil {
			return err
		}
		if err := s.d.Repo.ReplaceAttributes(ctx, kept.ID, keptAttrs); err != nil {
			return err
		}
		keptStored.CustomAttributes = keptAttrs
		restoredValues := ContactValues{
			ID: merged.ID, Name: u.Merged.Name, Email: u.Merged.Email, Phone: u.Merged.Phone,
			BlockedAt: u.Merged.BlockedAt, BlockedBy: u.Merged.BlockedBy, BlockReason: u.Merged.BlockReason, Now: now,
		}
		if restoredValues.Email != nil {
			if taken, err := s.d.Repo.HoldsEmail(ctx, *restoredValues.Email, merged.ID); err != nil {
				return err
			} else if taken {
				restoredValues.Email = nil
				out.ClearedFields = append(out.ClearedFields, "email")
			}
		}
		if restoredValues.Phone != nil {
			if taken, err := s.d.Repo.HoldsPhone(ctx, *restoredValues.Phone, merged.ID); err != nil {
				return err
			} else if taken {
				restoredValues.Phone = nil
				out.ClearedFields = append(out.ClearedFields, "phone")
			}
		}
		restored, ok, err := s.d.Repo.Unmerge(ctx, kept.ID, restoredValues)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrMergeNotUndoable
		}
		back, err := s.d.Repo.MoveIdentitiesBack(ctx, u.Identities, kept.ID, merged.ID)
		if err != nil {
			return err
		}
		if err := s.d.Repo.MoveNotesBack(ctx, u.Notes, kept.ID, merged.ID); err != nil {
			return err
		}
		if err := s.d.Repo.MoveMemoriesBack(ctx, u.Memories, kept.ID, merged.ID); err != nil {
			return err
		}
		if err := s.d.Conversations.MoveBack(ctx, u.Conversations, kept.ID, merged.ID); err != nil {
			return err
		}
		if conns := connectionsOf(back); len(conns) > 0 {
			if err := s.d.Conversations.MoveStartedSince(ctx, kept.ID, merged.ID, conns, m.CreatedAt); err != nil {
				return err
			}
		}
		if s.d.Visitors != nil && len(u.Visitors) > 0 {
			if err := s.d.Visitors.MoveBack(ctx, u.Visitors, kept.ID, merged.ID); err != nil {
				return err
			}
		}
		if err := s.mergeEvents(ctx, domain.EventUnmerged, &undoer, m.ID, kept.ID, merged.ID, nil, now); err != nil {
			return err
		}
		// Undoing a merge omni made says they are not the same person: it is not made again
		// (spec 0065 §4). A merge a person made leaves its pair as it was.
		if m.Automatic {
			low, high := domain.Pair(kept.ID, merged.ID)
			if err := s.d.Repo.SetPairState(ctx, low, high, domain.DuplicateDismissed, &undoer, now); err != nil {
				return err
			}
		}
		if err := audit.Record(ctx, audit.Event{Action: "contact.merge_undone", TargetType: audit.TargetContact, TargetID: kept.ID,
			Changes: []audit.Change{{Field: "merged_contact_id", Old: merged.ID.String()}}}); err != nil {
			return err
		}
		if out.Kept, err = s.view(ctx, keptStored); err != nil {
			return err
		}
		out.Restored, err = s.view(ctx, restored)
		return err
	})
	if out.ClearedFields == nil {
		out.ClearedFields = []string{}
	}
	if err == nil {
		s.securityEvent(ctx, SecurityEvent{Action: ActionUnmerge, Result: "ok", TenantID: a.TenantID, Actor: a.UserID, Contact: keptID})
		s.countAction(ctx, ActionUnmerge)
	}
	return out, err
}

func connectionsOf(ids []MovedIdentity) []uuid.UUID {
	var out []uuid.UUID
	for _, i := range ids {
		if !slices.Contains(out, i.ConnectionID) {
			out = append(out, i.ConnectionID)
		}
	}
	return out
}

// Merges lists the merges into a contact that can still be undone, newest first.
func (s *Service) Merges(ctx context.Context, keptID uuid.UUID) ([]MergeView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return nil, err
	}
	out := []MergeView{}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.GetContact(ctx, keptID, LockNone)
		if err != nil {
			return err
		}
		if err := visible(a, c); err != nil {
			return err
		}
		ms, err := s.d.Repo.ListUndoableMerges(ctx, keptID, s.now().Add(-domain.MergeUndoWindow))
		if err != nil || len(ms) == 0 {
			return err
		}
		actors := make([]uuid.UUID, 0, len(ms))
		for _, m := range ms {
			if m.ActorID != nil {
				actors = append(actors, *m.ActorID)
			}
		}
		users, err := s.d.Users.UsersByIDsTx(ctx, actors)
		if err != nil {
			return err
		}
		for _, m := range ms {
			merged, err := s.d.Repo.GetContact(ctx, m.MergedID, LockNone)
			if err != nil {
				return err
			}
			v := MergeView{ID: m.ID, MergedID: m.MergedID, MergedName: merged.Name, ActorID: m.ActorID, Automatic: m.Automatic,
				CreatedAt: m.CreatedAt, UndoUntil: m.CreatedAt.Add(domain.MergeUndoWindow)}
			if m.ActorID != nil {
				v.ActorName = users[*m.ActorID].DisplayName
			}
			out = append(out, v)
		}
		return nil
	})
	return out, err
}

// PurgeMergeUndo empties the undo data of merges older than the window in every company
// (spec 0037 §8) and returns how many merges it emptied. The daily job calls it.
func (s *Service) PurgeMergeUndo(ctx context.Context, global TxGlobal) (int64, error) {
	var tenants []uuid.UUID
	if err := global.WithoutTenant(ctx, "contacts: list companies to purge merge undo data", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	}); err != nil {
		return 0, err
	}
	before := s.now().Add(-domain.MergeUndoWindow)
	var total int64
	for _, t := range tenants {
		err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
			n, err := s.d.Repo.PurgeMergeUndo(ctx, before)
			total += n
			if err != nil {
				return err
			}
			// Decided pairs are kept a year (spec 0065 §8).
			_, err = s.d.Repo.PurgeDecidedDuplicates(ctx, s.now().Add(-domain.DuplicateRetention))
			return err
		})
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

// TxGlobal opens a transaction without a company (*tx.Runner).
type TxGlobal interface {
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}
