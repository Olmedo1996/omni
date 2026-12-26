package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/notifications/domain"
)

// ReminderInput is a new reminder (spec 0052 §7).
type ReminderInput struct {
	DueAt         time.Time
	Note          string
	UserID        *uuid.UUID // nil: the person who sets it
	OnlyIfNoReply bool
	ClientID      string
}

// ReminderChange changes a reminder; nil leaves a field as it is.
type ReminderChange struct {
	DueAt  *time.Time
	Note   *string
	Status *domain.ReminderStatus // done or pending
}

// ReminderItem is a reminder with what "My reminders" shows of its conversation.
type ReminderItem struct {
	domain.Reminder
	ConversationNumber int64
	ContactID, InboxID uuid.UUID
}

// ReminderPage is a page of "My reminders".
type ReminderPage struct {
	Items []ReminderItem
	Next  *Cursor
}

func invalid(fields ...*domain.FieldError) error {
	var out []domain.FieldError
	for _, f := range fields {
		if f != nil {
			out = append(out, *f)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return &domain.ValidationError{Fields: out}
}

// seeConversation returns the conversation when the person is a member who sees it;
// domain.ErrNotFound otherwise, so a conversation of an inbox they cannot see stays unknown.
func (s *Service) seeConversation(ctx context.Context, user, id uuid.UUID) (domain.Conversation, error) {
	c, err := s.d.Directory.Conversation(ctx, id)
	if err != nil {
		return domain.Conversation{}, err
	}
	a, member, err := s.d.Directory.Access(ctx, user)
	if err != nil {
		return domain.Conversation{}, err
	}
	if !member || !a.Sees(c.InboxID) {
		return domain.Conversation{}, domain.ErrNotFound
	}
	return c, nil
}

// ConversationReminders lists the reminders of a conversation that are the person's or that
// the person set (§7).
func (s *Service) ConversationReminders(ctx context.Context, conversation uuid.UUID) ([]domain.Reminder, error) {
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.Reminder
	err = s.d.Tx.WithTenant(withTenant(ctx, a.TenantID), func(ctx context.Context) error {
		if _, err := s.seeConversation(ctx, a.UserID, conversation); err != nil {
			return err
		}
		out, err = s.d.Repo.ConversationReminders(ctx, conversation, a.UserID)
		return err
	})
	return out, err
}

// CreateReminder sets a reminder about a conversation for the person or for another member
// who sees it (§4, §5).
func (s *Service) CreateReminder(ctx context.Context, conversation uuid.UUID, in ReminderInput) (domain.Reminder, error) {
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return domain.Reminder{}, err
	}
	now := s.d.Clock.Now()
	note, nerr := domain.CleanNote(in.Note)
	var cerr *domain.FieldError
	if len(in.ClientID) > domain.ReminderClientIDMax {
		cerr = &domain.FieldError{Field: "client_id", Code: "too_long"}
	}
	if err := invalid(domain.CheckDue(in.DueAt, now), nerr, cerr); err != nil {
		return domain.Reminder{}, err
	}
	person := a.UserID
	if in.UserID != nil {
		person = *in.UserID
	}
	var out domain.Reminder
	err = s.d.Tx.WithTenant(withTenant(ctx, a.TenantID), func(ctx context.Context) error {
		if in.ClientID != "" {
			prev, err := s.d.Repo.ReminderByClientID(ctx, person, in.ClientID)
			if err == nil {
				out = prev // a retry of the browser
				return nil
			}
			if !errors.Is(err, domain.ErrNotFound) {
				return err
			}
		}
		c, err := s.seeConversation(ctx, a.UserID, conversation)
		if err != nil {
			return err
		}
		if person != a.UserID {
			pa, member, err := s.d.Directory.Access(ctx, person)
			if err != nil {
				return err
			}
			if !member { // not a person of this company: unknown here, like any foreign id
				return domain.ErrNotFound
			}
			if !pa.Sees(c.InboxID) {
				return domain.ErrReminderPerson
			}
		}
		total, here, err := s.d.Repo.CountPendingReminders(ctx, person, conversation)
		if err != nil {
			return err
		}
		if total >= domain.RemindersPerPerson || here >= domain.RemindersPerConversation {
			return domain.ErrReminderLimit
		}
		r := domain.Reminder{
			ID: s.d.IDs.New(), TenantID: a.TenantID, ConversationID: conversation, UserID: person, CreatedBy: &a.UserID,
			DueAt: in.DueAt.UTC(), Note: note, OnlyIfNoReply: in.OnlyIfNoReply, Status: domain.ReminderPending,
			ArmedAt: now, ArmedSeq: c.LastIncomingSeq, CreatedAt: now, UpdatedAt: now,
		}
		if in.ClientID != "" {
			id := in.ClientID
			r.ClientID = &id
		}
		var ok bool
		if out, ok, err = s.d.Repo.InsertReminder(ctx, r); err != nil {
			return err
		}
		if !ok { // the same client id in parallel: the first one wins
			out, err = s.d.Repo.ReminderByClientID(ctx, person, in.ClientID)
			return err
		}
		remindersCreated.Add(ctx, 1)
		return s.remindersChanged(ctx, a.TenantID, out)
	})
	return out, err
}

// UpdateReminder moves, rewrites, completes or reopens a reminder of the person or that the
// person set (§4).
func (s *Service) UpdateReminder(ctx context.Context, id uuid.UUID, ch ReminderChange) (domain.Reminder, error) {
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return domain.Reminder{}, err
	}
	now := s.d.Clock.Now()
	var fields []*domain.FieldError
	if ch.DueAt != nil {
		fields = append(fields, domain.CheckDue(*ch.DueAt, now))
	}
	var note string
	if ch.Note != nil {
		n, f := domain.CleanNote(*ch.Note)
		note, fields = n, append(fields, f)
	}
	if ch.Status != nil && *ch.Status != domain.ReminderDone && *ch.Status != domain.ReminderPending {
		fields = append(fields, &domain.FieldError{Field: "status", Code: "invalid"})
	}
	if err := invalid(fields...); err != nil {
		return domain.Reminder{}, err
	}
	var out domain.Reminder
	err = s.d.Tx.WithTenant(withTenant(ctx, a.TenantID), func(ctx context.Context) error {
		r, err := s.d.Repo.LockReminder(ctx, id)
		if err != nil {
			return err
		}
		if !r.Visible(a.UserID) {
			return domain.ErrNotFound
		}
		c, err := s.seeConversation(ctx, a.UserID, r.ConversationID)
		if err != nil {
			return err
		}
		if ch.Note != nil {
			r.Note = note
		}
		switch {
		case ch.DueAt != nil:
			r = r.Moved(ch.DueAt.UTC(), now, c.LastIncomingSeq)
		case ch.Status != nil && *ch.Status == domain.ReminderPending && r.Status != domain.ReminderPending:
			// Reopened without a new time: one already past waits for a new time.
			if err := invalid(domain.CheckDue(r.DueAt, now)); err != nil {
				return err
			}
			r = r.Moved(r.DueAt, now, c.LastIncomingSeq)
		}
		if ch.Status != nil && *ch.Status == domain.ReminderDone && r.Status != domain.ReminderDone {
			r.Status, r.DoneAt = domain.ReminderDone, &now
		}
		if out, err = s.d.Repo.UpdateReminder(ctx, r, now); err != nil {
			return err
		}
		return s.remindersChanged(ctx, a.TenantID, out)
	})
	return out, err
}

// DeleteReminder removes a reminder of the person or that the person set.
func (s *Service) DeleteReminder(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(withTenant(ctx, a.TenantID), func(ctx context.Context) error {
		r, err := s.d.Repo.LockReminder(ctx, id)
		if err != nil {
			return err
		}
		if !r.Visible(a.UserID) {
			return domain.ErrNotFound
		}
		if err := s.d.Repo.DeleteReminder(ctx, id); err != nil {
			return err
		}
		return s.remindersChanged(ctx, a.TenantID, r)
	})
}

// MyReminders is a page of the person's reminders in one status, of the conversations they
// still see (§9).
func (s *Service) MyReminders(ctx context.Context, status domain.ReminderStatus, after *Cursor) (ReminderPage, error) {
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return ReminderPage{}, err
	}
	if !status.Valid() || status == domain.ReminderCancelled {
		return ReminderPage{}, invalid(&domain.FieldError{Field: "status", Code: "invalid"})
	}
	var out ReminderPage
	err = s.d.Tx.WithTenant(withTenant(ctx, a.TenantID), func(ctx context.Context) error {
		access, member, err := s.d.Directory.Access(ctx, a.UserID)
		if err != nil || !member {
			return err
		}
		rows, err := s.d.Repo.PersonReminders(ctx, a.UserID, status, after, domain.ReminderPageSize+1)
		if err != nil {
			return err
		}
		if len(rows) > domain.ReminderPageSize {
			rows = rows[:domain.ReminderPageSize]
			last := rows[len(rows)-1]
			at := last.DueAt
			if status == domain.ReminderDone && last.DoneAt != nil {
				at = *last.DoneAt
			}
			out.Next = &Cursor{At: at, ID: last.ID}
		}
		ids := make([]uuid.UUID, len(rows))
		for i, r := range rows {
			ids[i] = r.ConversationID
		}
		briefs, err := s.d.Directory.Briefs(ctx, ids)
		if err != nil {
			return err
		}
		for _, r := range rows {
			b, ok := briefs[r.ConversationID]
			if !ok || !access.Sees(b.InboxID) {
				continue // the conversation went away, or the person no longer sees it
			}
			out.Items = append(out.Items, ReminderItem{Reminder: r, ConversationNumber: b.Number, ContactID: b.ContactID, InboxID: b.InboxID})
		}
		return nil
	})
	return out, err
}

// remindersChanged tells the open panels of the reminder's person, and of who set it, that
// their reminders changed. It rides on the notices event: the panel reloads both.
func (s *Service) remindersChanged(ctx context.Context, tenant uuid.UUID, r domain.Reminder) error {
	if err := s.d.Publisher.NotificationsChanged(ctx, tenant, r.UserID); err != nil {
		return err
	}
	if r.CreatedBy != nil && *r.CreatedBy != r.UserID {
		return s.d.Publisher.NotificationsChanged(ctx, tenant, *r.CreatedBy)
	}
	return nil
}

// FireReminders turns, company by company, the reminders whose time came into notices
// (the periodic job, §6). Each company's batch runs in its own transaction.
func (s *Service) FireReminders(ctx context.Context) (int, error) {
	g, ok := s.d.Tx.(TxGlobal)
	if !ok {
		return 0, errors.New("notifications: the transaction runner cannot run without a company")
	}
	var tenants []uuid.UUID
	err := g.WithoutTenant(ctx, "notifications: list companies for due reminders", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	})
	if err != nil {
		return 0, err
	}
	total := 0
	for _, t := range tenants {
		n, err := s.fireReminders(ctx, t)
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func (s *Service) fireReminders(ctx context.Context, tenant uuid.UUID) (int, error) {
	now := s.d.Clock.Now()
	fired := 0
	err := s.d.Tx.WithTenant(withTenant(ctx, tenant), func(ctx context.Context) error {
		due, err := s.d.Repo.ClaimDueReminders(ctx, now, domain.ReminderDueBatch)
		if err != nil {
			return err
		}
		for _, r := range due {
			c, err := s.d.Directory.Conversation(ctx, r.ConversationID)
			if errors.Is(err, domain.ErrNotFound) {
				continue // the conversation is being deleted: its reminders go with it
			}
			if err != nil {
				return err
			}
			if r.OnlyIfNoReply && r.RepliedSince(c.LastIncomingSeq) {
				r.Status = domain.ReminderCancelled
				remindersCancelled.Add(ctx, 1)
			} else {
				// The fan-out checks the person's access and preferences, like any notice.
				target := r.UserID
				if err := s.d.Jobs.Fanout(ctx, tenant, domain.Event{
					Kind: domain.EventReminder, ConversationID: r.ConversationID, EventID: r.FireID(),
					ActorType: domain.ActorSystem, TargetID: &target, At: r.DueAt,
				}); err != nil {
					return err
				}
				r.Status, r.NotifiedAt = domain.ReminderDue, &now
				remindersDue.Add(ctx, 1)
				fired++
			}
			if r, err = s.d.Repo.UpdateReminder(ctx, r, now); err != nil {
				return err
			}
			if err := s.remindersChanged(ctx, tenant, r); err != nil {
				return err
			}
		}
		return nil
	})
	return fired, err
}

// sweepReminders deletes the done and cancelled reminders past their retention, in the
// transaction of ctx (the daily sweep).
func (s *Service) sweepReminders(ctx context.Context) (int64, error) {
	return s.d.Repo.DeleteOldReminders(ctx, s.d.Clock.Now().Add(-domain.ReminderKeptDays*24*time.Hour))
}
