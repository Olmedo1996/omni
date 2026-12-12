package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// NoteView is a note with the name of its author.
type NoteView struct {
	domain.Note
	AuthorName string
}

// NotePage is a page of notes and the cursor of the next one ("" on the last).
type NotePage struct {
	Items      []NoteView
	NextCursor string
}

// names returns the display name of each person, in the transaction of ctx.
func (s *Service) names(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return out, nil
	}
	users, err := s.d.Users.UsersByIDsTx(ctx, ids)
	if err != nil {
		return nil, err
	}
	for id, u := range users {
		out[id] = u.DisplayName
	}
	return out, nil
}

// pageAfter decodes the cursor of a notes or history page.
func (s *Service) pageAfter(tenant uuid.UUID, sort, cursor string) (*PageAfter, error) {
	if cursor == "" {
		return nil, nil
	}
	c, err := domain.DecodeCursor(s.d.CursorSecret, tenant, sort, cursor)
	if err != nil {
		return nil, err
	}
	return &PageAfter{CreatedAt: c.CreatedAt, ID: c.ID}, nil
}

func (s *Service) nextCursor(tenant uuid.UUID, sort string, at PageAfter) string {
	return domain.EncodeCursor(s.d.CursorSecret, tenant, domain.Cursor{Sort: sort, CreatedAt: at.CreatedAt, ID: at.ID})
}

// ListNotes returns the notes of a contact, newest first. A deleted contact's notes are
// for people with contacts.delete.
func (s *Service) ListNotes(ctx context.Context, contactID uuid.UUID, cursor string) (NotePage, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return NotePage{}, err
	}
	after, err := s.pageAfter(a.TenantID, domain.SortNotes+":"+contactID.String(), cursor)
	if err != nil {
		return NotePage{}, err
	}
	var page NotePage
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.GetContact(ctx, contactID, LockNone)
		if err != nil {
			return err
		}
		if err := visible(a, c); err != nil {
			return err
		}
		notes, err := s.d.Repo.ListNotes(ctx, contactID, after, DefaultLimit+1)
		if err != nil {
			return err
		}
		if len(notes) > DefaultLimit {
			notes = notes[:DefaultLimit]
			last := notes[len(notes)-1]
			page.NextCursor = s.nextCursor(a.TenantID, domain.SortNotes+":"+contactID.String(), PageAfter{CreatedAt: last.CreatedAt, ID: last.ID})
		}
		authors := make([]uuid.UUID, len(notes))
		for i, n := range notes {
			authors[i] = n.AuthorID
		}
		names, err := s.names(ctx, authors)
		if err != nil {
			return err
		}
		page.Items = make([]NoteView, len(notes))
		for i, n := range notes {
			page.Items[i] = NoteView{Note: n, AuthorName: names[n.AuthorID]}
		}
		return nil
	})
	return page, err
}

// activeContactForNotes reads a contact to add or edit a note: it must exist for the
// person and be neither deleted nor erased (409). It takes FOR SHARE, so erasing the
// contact (FOR NO KEY UPDATE) and adding a note take turns instead of racing.
func (s *Service) activeContactForNotes(ctx context.Context, a Actor, id uuid.UUID) error {
	c, err := s.d.Repo.GetContact(ctx, id, LockShare)
	if err != nil {
		return err
	}
	if err := visible(a, c); err != nil {
		return err
	}
	if c.IsDeleted() {
		return domain.ErrContactDeleted
	}
	return nil
}

// CreateNote adds a note written by the person of the request.
func (s *Service) CreateNote(ctx context.Context, contactID uuid.UUID, body string) (NoteView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermWrite)
	if err != nil {
		return NoteView{}, err
	}
	if ok, retry := s.d.Limiter.Allow(ctx, PolicyNote, a.UserID.String()); !ok {
		return NoteView{}, &domain.RateLimitedError{RetryAfter: retry}
	}
	text, err := domain.NormalizeNoteBody(body)
	if err != nil {
		return NoteView{}, &domain.ValidationError{Fields: []domain.FieldError{err.(domain.FieldError)}} //nolint:errorlint,forcetypeassert // NormalizeNoteBody returns a FieldError
	}
	var out NoteView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.activeContactForNotes(ctx, a, contactID); err != nil {
			return err
		}
		n, err := s.d.Repo.InsertNote(ctx, NewNote{ID: s.d.IDs.New(), ContactID: contactID, AuthorID: a.UserID, Body: text, Now: s.now()})
		if err != nil {
			return err
		}
		names, err := s.names(ctx, []uuid.UUID{a.UserID})
		if err != nil {
			return err
		}
		out = NoteView{Note: n, AuthorName: names[a.UserID]}
		return nil
	})
	return out, err
}

// UpdateNote edits a note; only its author may.
func (s *Service) UpdateNote(ctx context.Context, contactID, noteID uuid.UUID, body string) (NoteView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermWrite)
	if err != nil {
		return NoteView{}, err
	}
	text, err := domain.NormalizeNoteBody(body)
	if err != nil {
		return NoteView{}, &domain.ValidationError{Fields: []domain.FieldError{err.(domain.FieldError)}} //nolint:errorlint,forcetypeassert // NormalizeNoteBody returns a FieldError
	}
	var out NoteView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.activeContactForNotes(ctx, a, contactID); err != nil {
			return err
		}
		n, err := s.d.Repo.GetNote(ctx, contactID, noteID)
		if err != nil {
			return err
		}
		if !domain.CanEditNote(n.AuthorID, a.UserID) {
			return httpx.Forbidden()
		}
		n, err = s.d.Repo.UpdateNote(ctx, contactID, noteID, text, s.now())
		if err != nil {
			return err
		}
		names, err := s.names(ctx, []uuid.UUID{n.AuthorID})
		if err != nil {
			return err
		}
		out = NoteView{Note: n, AuthorName: names[n.AuthorID]}
		return nil
	})
	return out, err
}

// DeleteNote deletes a note for good: its author or whoever may delete contacts.
func (s *Service) DeleteNote(ctx context.Context, contactID, noteID uuid.UUID) error {
	a, err := s.d.Auth.Authorize(ctx, PermWrite)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		// The contact may be deleted: whoever sees it can still clean its notes.
		c, err := s.d.Repo.GetContact(ctx, contactID, LockShare)
		if err != nil {
			return err
		}
		if err := visible(a, c); err != nil {
			return err
		}
		n, err := s.d.Repo.GetNote(ctx, contactID, noteID)
		if err != nil {
			return err
		}
		if !domain.CanDeleteNote(n.AuthorID, a.UserID, a.CanSeeDeleted) {
			return httpx.Forbidden()
		}
		if _, err := s.d.Repo.DeleteNote(ctx, contactID, noteID); err != nil {
			return err
		}
		return nil
	})
}
