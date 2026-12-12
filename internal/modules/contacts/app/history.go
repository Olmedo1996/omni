package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
)

// EventView is a history entry with the name of who did it ("" when the system did).
type EventView struct {
	domain.HistoryEntry
	ActorName string
}

// EventPage is a page of history and the cursor of the next one ("" on the last).
type EventPage struct {
	Items      []EventView
	NextCursor string
}

// History returns the history of a contact, newest first. It is read only and names the
// changed fields, never their values.
func (s *Service) History(ctx context.Context, contactID uuid.UUID, cursor string) (EventPage, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return EventPage{}, err
	}
	after, err := s.pageAfter(a.TenantID, domain.SortHistory+":"+contactID.String(), cursor)
	if err != nil {
		return EventPage{}, err
	}
	var page EventPage
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.GetContact(ctx, contactID, LockNone)
		if err != nil {
			return err
		}
		if err := visible(a, c); err != nil {
			return err
		}
		events, err := s.d.Repo.ListEvents(ctx, contactID, after, DefaultLimit+1)
		if err != nil {
			return err
		}
		if len(events) > DefaultLimit {
			events = events[:DefaultLimit]
			last := events[len(events)-1]
			page.NextCursor = s.nextCursor(a.TenantID, domain.SortHistory+":"+contactID.String(), PageAfter{CreatedAt: last.CreatedAt, ID: last.ID})
		}
		var actors []uuid.UUID
		for _, e := range events {
			if e.ActorID != nil {
				actors = append(actors, *e.ActorID)
			}
		}
		names, err := s.names(ctx, actors)
		if err != nil {
			return err
		}
		page.Items = make([]EventView, len(events))
		for i, e := range events {
			v := EventView{HistoryEntry: e}
			if e.ActorID != nil {
				v.ActorName = names[*e.ActorID]
			}
			page.Items[i] = v
		}
		return nil
	})
	return page, err
}
