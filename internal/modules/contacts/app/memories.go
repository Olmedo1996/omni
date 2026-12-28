package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
	"github.com/Olmedo1996/omni/internal/platform/audit"
)

// MemoryView is a memory with the name of the person who wrote or last edited it.
type MemoryView struct {
	domain.Memory
	// UpdatedByName is "" for the AI's own.
	UpdatedByName string
}

func (s *Service) memoryViews(ctx context.Context, ms []domain.Memory) ([]MemoryView, error) {
	var ids []uuid.UUID
	for _, m := range ms {
		if m.UpdatedBy != nil {
			ids = append(ids, *m.UpdatedBy)
		}
	}
	names, err := s.names(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]MemoryView, len(ms))
	for i, m := range ms {
		out[i] = MemoryView{Memory: m}
		if m.UpdatedBy != nil {
			out[i].UpdatedByName = names[*m.UpdatedBy]
		}
	}
	return out, nil
}

func memoryInvalid(err error) error {
	return &domain.ValidationError{Fields: []domain.FieldError{err.(domain.FieldError)}} //nolint:errorlint,forcetypeassert // NormalizeMemoryText returns a FieldError
}

// ListMemories returns what the AI remembers of a contact, oldest first (spec 0064).
func (s *Service) ListMemories(ctx context.Context, contactID uuid.UUID) ([]MemoryView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return nil, err
	}
	var out []MemoryView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.GetContact(ctx, contactID, LockNone)
		if err != nil {
			return err
		}
		if err := visible(a, c); err != nil {
			return err
		}
		ms, err := s.d.Repo.ListMemories(ctx, contactID)
		if err != nil {
			return err
		}
		out, err = s.memoryViews(ctx, ms)
		return err
	})
	return out, err
}

// CreateMemory adds a memory written by the person of the request; the AI never changes it.
func (s *Service) CreateMemory(ctx context.Context, contactID uuid.UUID, text string) (MemoryView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermWrite)
	if err != nil {
		return MemoryView{}, err
	}
	if ok, retry := s.d.Limiter.Allow(ctx, PolicyNote, a.UserID.String()); !ok {
		return MemoryView{}, &domain.RateLimitedError{RetryAfter: retry}
	}
	clean, err := domain.NormalizeMemoryText(text)
	if err != nil {
		return MemoryView{}, memoryInvalid(err)
	}
	var out MemoryView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.activeContactForNotes(ctx, a, contactID); err != nil {
			return err
		}
		if err := s.redact(ctx, &clean); err != nil {
			return err
		}
		m, err := s.d.Repo.InsertMemory(ctx, NewMemory{
			ID: s.d.IDs.New(), ContactID: contactID, Text: clean, Source: domain.MemoryPerson, UpdatedBy: &a.UserID, Now: s.now(),
		})
		if err != nil {
			return err
		}
		vs, err := s.memoryViews(ctx, []domain.Memory{m})
		if err != nil {
			return err
		}
		out = vs[0]
		return audit.Record(ctx, audit.Event{Action: "contact.memory_added", TargetType: audit.TargetContact, TargetID: contactID})
	})
	return out, err
}

// UpdateMemory changes the text of a memory at the version read (409 when it moved). Any
// person who may edit the contact may: the memory becomes theirs, and the AI no longer
// changes it.
func (s *Service) UpdateMemory(ctx context.Context, contactID, id uuid.UUID, version int32, text string) (MemoryView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermWrite)
	if err != nil {
		return MemoryView{}, err
	}
	clean, err := domain.NormalizeMemoryText(text)
	if err != nil {
		return MemoryView{}, memoryInvalid(err)
	}
	var out MemoryView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.activeContactForNotes(ctx, a, contactID); err != nil {
			return err
		}
		if _, err := s.d.Repo.GetMemory(ctx, contactID, id); err != nil {
			return err
		}
		if err := s.redact(ctx, &clean); err != nil {
			return err
		}
		m, ok, err := s.d.Repo.UpdateMemory(ctx, contactID, id, version, clean, domain.MemoryPerson, &a.UserID, s.now())
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrVersionConflict
		}
		vs, err := s.memoryViews(ctx, []domain.Memory{m})
		if err != nil {
			return err
		}
		out = vs[0]
		return audit.Record(ctx, audit.Event{Action: "contact.memory_changed", TargetType: audit.TargetContact, TargetID: contactID})
	})
	return out, err
}

// DeleteMemory forgets a memory for good.
func (s *Service) DeleteMemory(ctx context.Context, contactID, id uuid.UUID) error {
	a, err := s.d.Auth.Authorize(ctx, PermWrite)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		// The contact may be deleted: whoever sees it can still clean what the AI remembers.
		c, err := s.d.Repo.GetContact(ctx, contactID, LockShare)
		if err != nil {
			return err
		}
		if err := visible(a, c); err != nil {
			return err
		}
		ok, err := s.d.Repo.DeleteMemory(ctx, contactID, id)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrNotFound
		}
		return audit.Record(ctx, audit.Event{Action: "contact.memory_deleted", TargetType: audit.TargetContact, TargetID: contactID})
	})
}

// AIMemories are the memories of a contact for the AI, in the transaction of ctx (a job of
// the company): none for a deleted or erased contact.
func (s *Service) AIMemories(ctx context.Context, contactID uuid.UUID) ([]domain.Memory, error) {
	c, err := s.d.Repo.GetContact(ctx, contactID, LockNone)
	if err != nil {
		return nil, err
	}
	if c.IsDeleted() {
		return nil, nil
	}
	return s.d.Repo.ListMemories(ctx, contactID)
}

// ApplyAIMemories stores what the AI learned of a contact from a conversation, in the
// transaction of ctx. It only changes the AI's own memories at the versions it read: a
// person's edit made meanwhile wins. It returns how many changes it made.
func (s *Service) ApplyAIMemories(ctx context.Context, contactID uuid.UUID, ch domain.MemoryChange) (int, error) {
	// FOR SHARE: an erasure (FOR NO KEY UPDATE) and the AI's write take turns.
	c, err := s.d.Repo.GetContact(ctx, contactID, LockShare)
	if err != nil {
		return 0, err
	}
	if c.IsDeleted() || ch.Empty() {
		return 0, nil
	}
	now, n := s.now(), 0
	for _, r := range ch.Remove {
		ok, err := s.d.Repo.DeleteAIMemory(ctx, contactID, r.ID, r.Version)
		if err != nil {
			return n, err
		}
		if ok {
			n++
		}
	}
	for _, u := range ch.Update {
		text, err := domain.NormalizeMemoryText(u.Text)
		if err != nil {
			continue
		}
		m, err := s.d.Repo.GetMemory(ctx, contactID, u.ID)
		if err != nil || m.Source != domain.MemoryAI {
			continue // gone, or a person's: the AI never changes theirs
		}
		if err := s.redact(ctx, &text); err != nil {
			return n, err
		}
		_, ok, err := s.d.Repo.UpdateMemory(ctx, contactID, u.ID, u.Version, text, domain.MemoryAI, nil, now)
		if err != nil {
			return n, err
		}
		if ok {
			n++
		}
	}
	conv := ch.ConversationID
	for _, t := range ch.Add {
		text, err := domain.NormalizeMemoryText(t)
		if err != nil {
			continue
		}
		if err := s.redact(ctx, &text); err != nil {
			return n, err
		}
		if _, err := s.d.Repo.InsertMemory(ctx, NewMemory{
			ID: s.d.IDs.New(), ContactID: contactID, Text: text, Source: domain.MemoryAI, ConversationID: &conv, Now: now,
		}); err != nil {
			return n, err
		}
		n++
	}
	if _, err := s.d.Repo.TrimAIMemories(ctx, contactID, domain.MaxMemories); err != nil {
		return n, err
	}
	return n, nil
}
