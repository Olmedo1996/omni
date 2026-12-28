package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
	"github.com/Olmedo1996/omni/internal/platform/audit"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Spec 0065: possible duplicates, the contact settings and the merges omni makes alone.

// PolicyDuplicates limits listing and dismissing pairs per person (spec 0065 §7).
const PolicyDuplicates = "contacts_duplicates_user"

// DuplicateContact is one of the two contacts of a pair as the list shows it.
type DuplicateContact struct {
	ID                 uuid.UUID
	Name, Email, Phone *string
}

// DuplicateView is an open pair.
type DuplicateView struct {
	ID        uuid.UUID
	Contacts  [2]DuplicateContact
	Reason    domain.DuplicateReason
	Value     string
	Source    domain.DuplicateSource
	CreatedAt time.Time
}

// DuplicatePage is a page of open pairs, newest first.
type DuplicatePage struct {
	Items      []DuplicateView
	Total      int64
	NextCursor string
}

const (
	duplicatesPage  = 50
	duplicateCursor = "duplicates"
)

func (s *Service) allowDuplicates(ctx context.Context, a Actor) error {
	if s.d.Limiter == nil {
		return nil
	}
	if ok, retry := s.d.Limiter.Allow(ctx, PolicyDuplicates, a.UserID.String()); !ok {
		return &domain.RateLimitedError{RetryAfter: retry}
	}
	return nil
}

func duplicateView(r DuplicateRow) DuplicateView {
	return DuplicateView{
		ID: r.ID, Reason: r.Reason, Value: r.Value, Source: r.Source, CreatedAt: r.CreatedAt,
		Contacts: [2]DuplicateContact{
			{ID: r.Low, Name: r.LowName, Email: r.LowEmail, Phone: r.LowPhone},
			{ID: r.High, Name: r.HighName, Email: r.HighEmail, Phone: r.HighPhone},
		},
	}
}

// ListDuplicates lists the open pairs of the company, newest first.
func (s *Service) ListDuplicates(ctx context.Context, cursor string) (DuplicatePage, error) {
	a, err := s.d.Auth.Authorize(ctx, PermMerge)
	if err != nil {
		return DuplicatePage{}, err
	}
	if err := s.allowDuplicates(ctx, a); err != nil {
		return DuplicatePage{}, err
	}
	after, err := s.pageAfter(a.TenantID, duplicateCursor, cursor)
	if err != nil {
		return DuplicatePage{}, err
	}
	out := DuplicatePage{Items: []DuplicateView{}}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		rows, err := s.d.Repo.ListOpenDuplicates(ctx, after, nil, duplicatesPage+1)
		if err != nil {
			return err
		}
		if len(rows) > duplicatesPage {
			rows = rows[:duplicatesPage]
			last := rows[len(rows)-1]
			out.NextCursor = s.nextCursor(a.TenantID, duplicateCursor, PageAfter{CreatedAt: last.CreatedAt, ID: last.ID})
		}
		for _, r := range rows {
			out.Items = append(out.Items, duplicateView(r))
		}
		out.Total, err = s.d.Repo.CountOpenDuplicates(ctx)
		return err
	})
	return out, err
}

// ContactDuplicates are the open pairs of one contact, for the notice of its page.
func (s *Service) ContactDuplicates(ctx context.Context, contactID uuid.UUID) ([]DuplicateView, error) {
	if _, err := s.d.Auth.Authorize(ctx, PermMerge); err != nil {
		return nil, err
	}
	out := []DuplicateView{}
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.d.Repo.GetContact(ctx, contactID, LockNone); err != nil {
			return err
		}
		rows, err := s.d.Repo.ListOpenDuplicates(ctx, nil, &contactID, duplicatesPage)
		for _, r := range rows {
			out = append(out, duplicateView(r))
		}
		return err
	})
	return out, err
}

// DismissDuplicate marks a pair as "not the same person": it is never suggested again.
func (s *Service) DismissDuplicate(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Authorize(ctx, PermMerge)
	if err != nil {
		return err
	}
	if err := s.allowDuplicates(ctx, a); err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		d, err := s.d.Repo.GetDuplicateForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if d.State != domain.DuplicateOpen {
			return domain.ErrDuplicateClosed
		}
		by := a.UserID
		if _, ok, err := s.d.Repo.DecideDuplicate(ctx, id, domain.DuplicateDismissed, &by, s.now()); err != nil {
			return err
		} else if !ok {
			return domain.ErrDuplicateClosed
		}
		// Ids only: the shared value is personal data.
		return audit.Record(ctx, audit.Event{Action: "contact.duplicate_dismissed", TargetType: audit.TargetContact, TargetID: d.Low,
			Changes: []audit.Change{{Field: "other_contact_id", New: d.High.String()}}})
	})
}

// Settings are the contact settings of the company.
func (s *Service) Settings(ctx context.Context) (domain.Settings, error) {
	if _, err := s.d.Auth.Authorize(ctx, PermRead); err != nil {
		return domain.Settings{}, err
	}
	var out domain.Settings
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.ContactSettings(ctx)
		return err
	})
	return out, err
}

// SaveSettings turns the automatic merge of proved pairs on or off, at version.
func (s *Service) SaveSettings(ctx context.Context, autoMerge bool, version int) (domain.Settings, error) {
	a, err := s.d.Auth.Authorize(ctx, PermSettings)
	if err != nil {
		return domain.Settings{}, err
	}
	var out domain.Settings
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		before, err := s.d.Repo.ContactSettings(ctx)
		if err != nil {
			return err
		}
		// Version 0 until saved once: no row takes any other version.
		if before.Version == 0 && version != 0 {
			return domain.ErrVersionConflict
		}
		st, ok, err := s.d.Repo.SaveContactSettings(ctx, autoMerge, version, a.UserID, s.now())
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrVersionConflict
		}
		out = st
		if before.AutoMerge == autoMerge {
			return nil
		}
		return audit.Record(ctx, audit.Event{Action: "contact.auto_merge_changed", TargetType: audit.TargetCompany, TargetID: a.TenantID,
			Changes: []audit.Change{{Field: "auto_merge", Old: before.AutoMerge, New: autoMerge}}})
	})
	return out, err
}

// noteDuplicate records that contact and other share value, in the transaction of ctx. A pair
// that exists already keeps its state, so a dismissed one never comes back. With the setting
// on and the value proved on both, it queues the merge omni makes alone.
func (s *Service) noteDuplicate(ctx context.Context, contact, other domain.Contact, reason domain.DuplicateReason, value string, src domain.DuplicateSource, provedBy string) error {
	if contact.ID == other.ID || other.IsErased() || other.IsMerged() {
		return nil
	}
	low, high := domain.Pair(contact.ID, other.ID)
	d, found, inserted, err := s.d.Repo.InsertDuplicate(ctx, NewDuplicate{
		Low: low, High: high, Reason: reason, Value: value, Source: src, ProvedBy: provedBy, Now: s.now(),
	})
	if err != nil || !found {
		return err
	}
	if inserted {
		s.countDuplicate(ctx, reason, src)
	}
	if d.ValueProvedBy == "" {
		return nil
	}
	return s.maybeAutoMerge(ctx, d)
}

func (s *Service) maybeAutoMerge(ctx context.Context, d domain.Duplicate) error {
	if s.d.AutoMerges == nil {
		return nil
	}
	st, err := s.d.Repo.ContactSettings(ctx)
	if err != nil || !st.AutoMerge {
		return err
	}
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	return s.d.AutoMerges.EnqueueAutoMerge(ctx, tenant, d.ID)
}

// noteHolder records the pair of contact with whoever holds value, read without a lock.
func (s *Service) noteHolder(ctx context.Context, contact domain.Contact, reason domain.DuplicateReason, value string, src domain.DuplicateSource, provedBy string) error {
	var holder domain.Contact
	var err error
	if reason == domain.DuplicateByPhone {
		holder, err = s.d.Repo.LookupByPhone(ctx, value)
	} else {
		holder, err = s.d.Repo.LookupByEmail(ctx, value)
	}
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.noteDuplicate(ctx, contact, holder, reason, value, src, provedBy)
}

// mergePairs keeps the pairs right after other is merged into kept: their own pair is merged,
// and the open pairs of other pass to kept (a pair kept has already wins).
func (s *Service) mergePairs(ctx context.Context, actor *uuid.UUID, kept, other uuid.UUID, now time.Time) error {
	low, high := domain.Pair(kept, other)
	if err := s.d.Repo.SetPairState(ctx, low, high, domain.DuplicateMerged, actor, now); err != nil {
		return err
	}
	pairs, err := s.d.Repo.DuplicatesOfContact(ctx, other, kept)
	if err != nil {
		return err
	}
	for _, d := range pairs {
		if d.State == domain.DuplicateOpen {
			l, h := domain.Pair(kept, d.Other(other))
			if _, _, _, err := s.d.Repo.InsertDuplicate(ctx, NewDuplicate{
				Low: l, High: h, Reason: d.Reason, Value: d.Value, Source: d.Source, ProvedBy: d.ValueProvedBy, Now: d.CreatedAt,
			}); err != nil {
				return err
			}
		}
		if err := s.d.Repo.DeleteDuplicate(ctx, d.ID); err != nil {
			return err
		}
	}
	return nil
}

// carryProofs keeps on kept the proofs of the values it took from other. It runs after the
// merge wrote the values: a mark is set only where the value is now the kept one.
func (s *Service) carryProofs(ctx context.Context, kept, other domain.Contact) error {
	for _, by := range other.ProvedBy {
		if other.PhoneProved() {
			if err := s.d.Repo.SetProvedPhone(ctx, kept.ID, *other.Phone, by); err != nil {
				return err
			}
		}
		if other.EmailProved() {
			if err := s.d.Repo.SetProvedEmail(ctx, kept.ID, *other.Email, by); err != nil {
				return err
			}
		}
	}
	return nil
}

// Why AutoMerge left a pair for a person (metrics, spec 0065 §10).
const (
	skipClosed   = "closed"
	skipSetting  = "setting"
	skipInactive = "inactive"
	skipBlocked  = "blocked"
	skipUnproved = "unproved"
	skipField    = "field_conflict"
	skipOpen     = "open_conversation"
	skipRate     = "rate"
)

// AutoMerge merges a pair without a person (spec 0065 §4.4): only with the setting on, the
// shared value proved on both, nothing a person must choose and under the hourly bound.
// Otherwise the pair waits in the list. The job calls it in the company of ctx.
func (s *Service) AutoMerge(ctx context.Context, duplicateID uuid.UUID) error {
	if s.d.Conversations == nil {
		return ErrMergeUnavailable
	}
	skipped := ""
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		d, err := s.d.Repo.GetDuplicateForUpdate(ctx, duplicateID)
		if errors.Is(err, domain.ErrNotFound) {
			skipped = skipClosed
			return nil
		}
		if err != nil {
			return err
		}
		if d.State != domain.DuplicateOpen {
			skipped = skipClosed
			return nil
		}
		st, err := s.d.Repo.ContactSettings(ctx)
		if err != nil {
			return err
		}
		if !st.AutoMerge {
			skipped = skipSetting
			return nil
		}
		low, high, err := s.lockPair(ctx, d.Low, d.High)
		if err != nil {
			return err
		}
		kept, other := low, high
		if high.CreatedAt.Before(low.CreatedAt) {
			kept, other = high, low
		}
		switch {
		case kept.IsDeleted() || other.IsDeleted():
			skipped = skipInactive
			return nil
		case kept.IsBlocked() || other.IsBlocked():
			skipped = skipBlocked
			return nil
		}
		holder, found, err := s.holder(ctx, d, kept, other)
		if err != nil {
			return err
		}
		if !found || !d.ProvedOnBoth(holder) {
			skipped = skipUnproved
			return nil
		}
		picks, ok := domain.AutoMergePicks(kept, other, d.Reason)
		if !ok {
			skipped = skipField
			return nil
		}
		conflicts, err := s.d.Conversations.ActiveInboxConflicts(ctx, kept.ID, other.ID)
		if err != nil {
			return err
		}
		if len(conflicts) > 0 {
			skipped = skipOpen
			return nil
		}
		now := s.now()
		if n, err := s.d.Repo.CountAutoMergesSince(ctx, now.Add(-time.Hour)); err != nil {
			return err
		} else if n >= domain.AutoMergesPerHour {
			skipped = skipRate
			return nil
		}
		ctx = audit.WithActor(ctx, audit.System)
		_, _, changed, err := s.mergeLocked(ctx, nil, kept, other, picks, now)
		if err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "contact.merged", TargetType: audit.TargetContact, TargetID: kept.ID,
			Changes: []audit.Change{{Field: "merged_contact_id", New: other.ID.String()}, {Field: "fields", New: changed},
				{Field: "automatic", New: true}, {Field: "reason", New: string(d.Reason)}}})
	})
	if err == nil {
		if skipped == "" {
			s.countAutoMerge(ctx, "")
		} else if skipped != skipClosed {
			s.countAutoMerge(ctx, skipped)
		}
	}
	return err
}

// holder is the contact of the pair that has the shared value. found is false when neither
// has it any more.
func (s *Service) holder(ctx context.Context, d domain.Duplicate, a, b domain.Contact) (domain.Contact, bool, error) {
	if d.Reason == domain.DuplicateByEmail {
		for _, c := range []domain.Contact{a, b} {
			if c.Email != nil && *c.Email == d.Value {
				return c, true, nil
			}
		}
		return domain.Contact{}, false, nil
	}
	// The phone may be written in another form: the database knows the key.
	othersThanA, err := s.d.Repo.HoldsPhone(ctx, d.Value, a.ID)
	if err != nil {
		return domain.Contact{}, false, err
	}
	othersThanB, err := s.d.Repo.HoldsPhone(ctx, d.Value, b.ID)
	if err != nil {
		return domain.Contact{}, false, err
	}
	switch {
	case !othersThanA && othersThanB:
		return a, true, nil
	case !othersThanB && othersThanA:
		return b, true, nil
	}
	return domain.Contact{}, false, nil
}
