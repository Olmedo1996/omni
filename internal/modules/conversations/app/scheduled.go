package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// Spec 0083: replies scheduled to go at a later time, sent by a job as the person who wrote
// them.

// ScheduledRepository keeps the scheduled messages. It runs in the transaction of ctx.
type ScheduledRepository interface {
	InsertScheduled(ctx context.Context, m domain.Scheduled) (domain.Scheduled, bool, error)
	ScheduledByClientID(ctx context.Context, conversation uuid.UUID, clientID string) (domain.Scheduled, error)
	GetScheduled(ctx context.Context, id uuid.UUID) (domain.Scheduled, error)
	LockScheduled(ctx context.Context, id uuid.UUID) (domain.Scheduled, error)
	ListScheduled(ctx context.Context, conversation uuid.UUID, since time.Time) ([]domain.Scheduled, error)
	CountPendingScheduled(ctx context.Context, conversation uuid.UUID) (int, error)
	UpdateScheduled(ctx context.Context, id uuid.UUID, in domain.ScheduleInput, version int32, now time.Time) (domain.Scheduled, error)
	FinishScheduled(ctx context.Context, id uuid.UUID, status domain.ScheduledStatus, reason string, message *uuid.UUID, now time.Time) (domain.Scheduled, error)
	DueScheduled(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error)
	RepliedSince(ctx context.Context, conversation uuid.UUID, since time.Time) (bool, error)
}

// ActAs looks up the member user of the company tenant and returns what makes a context act
// as them, with the rights of their role today; ok=false when they are no longer a member.
// The tenancy module implements it; only the job that sends scheduled messages uses it.
type ActAs func(ctx context.Context, tenant, user uuid.UUID) (as func(context.Context) context.Context, ok bool, err error)

// ListScheduled are the scheduled messages of a conversation the person may see: those
// waiting and those that did not go in the last week.
func (s *Service) ListScheduled(ctx context.Context, conversation uuid.UUID) ([]domain.Scheduled, error) {
	a, err := s.d.Auth.Read(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.Scheduled
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, err := s.d.Repo.Get(ctx, conversation)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		out, err = s.d.Scheduled.ListScheduled(ctx, conversation, s.d.Clock.Now().Add(-domain.ScheduledKeep))
		return err
	})
	return out, err
}

// Schedule keeps a message to send at in.SendAt as the person of ctx. It is idempotent per
// (conversation, clientID): a retry returns the first one with created=false.
func (s *Service) Schedule(ctx context.Context, conversation uuid.UUID, in domain.ScheduleInput, clientID string) (domain.Scheduled, bool, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return domain.Scheduled{}, false, err
	}
	if a.UserID == uuid.Nil {
		return domain.Scheduled{}, false, domain.ErrForbidden // a person schedules, never a rule
	}
	if domain.ValidateClientID(clientID) != nil {
		return domain.Scheduled{}, false, domain.ErrInvalidMessage
	}
	now := s.d.Clock.Now()
	if err := in.Validate(now); err != nil {
		return domain.Scheduled{}, false, err
	}
	in.Format = in.Format.OrText()
	var (
		out     domain.Scheduled
		created bool
	)
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, err := s.d.Repo.Lock(ctx, conversation)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		prev, err := s.d.Scheduled.ScheduledByClientID(ctx, conversation, clientID)
		switch {
		case err == nil:
			out = prev
			return nil
		case !errors.Is(err, domain.ErrNotFound):
			return err
		}
		if !c.Status.Active() {
			return domain.ErrConversationResolved
		}
		n, err := s.d.Scheduled.CountPendingScheduled(ctx, conversation)
		if err != nil {
			return err
		}
		if n >= domain.MaxPendingScheduled {
			return domain.ErrTooManyScheduled
		}
		out, created, err = s.d.Scheduled.InsertScheduled(ctx, domain.Scheduled{
			ID: s.d.IDs.New(), ConversationID: conversation, AuthorID: a.UserID, Body: in.Body, Format: in.Format,
			SendAt: in.SendAt, CancelOnReply: in.CancelOnReply, Status: domain.ScheduledPending, ClientID: clientID,
			CreatedAt: now, UpdatedAt: now,
		})
		if err != nil {
			return err
		}
		return s.announce(ctx, NoticeConversationUpdated, c, nil)
	})
	return out, created, err
}

// UpdateScheduled changes the text, time or reply rule of a waiting scheduled message: its
// author, a supervisor or an administrator may.
func (s *Service) UpdateScheduled(ctx context.Context, conversation, id uuid.UUID, in domain.ScheduleInput, version int32) (domain.Scheduled, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return domain.Scheduled{}, err
	}
	now := s.d.Clock.Now()
	if err := in.Validate(now); err != nil {
		return domain.Scheduled{}, err
	}
	in.Format = in.Format.OrText()
	var out domain.Scheduled
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, m, err := s.ownScheduled(ctx, a, conversation, id, true)
		if err != nil {
			return err
		}
		if m.Status != domain.ScheduledPending {
			return domain.ErrScheduleDone
		}
		if m.Version != version {
			return domain.ErrVersionConflict
		}
		if out, err = s.d.Scheduled.UpdateScheduled(ctx, id, in, version, now); err != nil {
			return err
		}
		return s.announce(ctx, NoticeConversationUpdated, c, nil)
	})
	return out, err
}

// CancelScheduled cancels a waiting scheduled message (its author, a supervisor or an
// administrator), or takes one that did not go off the list (anyone who writes here).
func (s *Service) CancelScheduled(ctx context.Context, conversation, id uuid.UUID) error {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, m, err := s.ownScheduled(ctx, a, conversation, id, false)
		if err != nil {
			return err
		}
		switch m.Status {
		case domain.ScheduledPending:
			if !a.Manager && m.AuthorID != a.UserID {
				return domain.ErrForbidden
			}
		case domain.ScheduledSkipped, domain.ScheduledFailed:
		default:
			return nil // already gone from the list
		}
		if _, err := s.d.Scheduled.FinishScheduled(ctx, id, domain.ScheduledCancelled, "", nil, s.d.Clock.Now()); err != nil {
			return err
		}
		return s.announce(ctx, NoticeConversationUpdated, c, nil)
	})
}

// ownScheduled locks a scheduled message of a conversation the person sees; with author,
// only its author or a manager may have it.
func (s *Service) ownScheduled(ctx context.Context, a Actor, conversation, id uuid.UUID, author bool) (domain.Conversation, domain.Scheduled, error) {
	c, err := s.d.Repo.Get(ctx, conversation)
	if err != nil {
		return c, domain.Scheduled{}, err
	}
	if err := s.visible(ctx, a, c); err != nil {
		return c, domain.Scheduled{}, err
	}
	m, err := s.d.Scheduled.LockScheduled(ctx, id)
	if err != nil {
		return c, m, err
	}
	if m.ConversationID != conversation {
		return c, m, domain.ErrNotFound
	}
	if author && !a.Manager && m.AuthorID != a.UserID {
		return c, m, domain.ErrForbidden
	}
	return c, m, nil
}

// SendDueScheduled sends the scheduled messages whose time came, company by company (spec
// 0083 §6), as their authors. Each one is locked and checked again before it goes; its
// message carries a client id of its own, so a retry never sends it twice.
func (s *Service) SendDueScheduled(ctx context.Context, limit int) (int, error) {
	g, ok := s.d.Tx.(TxGlobal)
	if !ok || s.d.ActAs == nil {
		return 0, errors.New("conversations: cannot send scheduled messages in this process")
	}
	var tenants []uuid.UUID
	if err := g.WithoutTenant(ctx, "conversations: list companies for scheduled messages", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantsToWake(ctx)
		return err
	}); err != nil {
		return 0, err
	}
	sent := 0
	var errs []error
	for _, t := range tenants {
		n, err := s.sendDue(ctxTenant(ctx, Actor{TenantID: t}), t, limit)
		sent += n
		if err != nil {
			errs = append(errs, err)
		}
	}
	return sent, errors.Join(errs...)
}

func (s *Service) sendDue(ctx context.Context, tenant uuid.UUID, limit int) (int, error) {
	var due []domain.Scheduled
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		ids, err := s.d.Scheduled.DueScheduled(ctx, s.d.Clock.Now(), limit)
		for _, id := range ids {
			m, err := s.d.Scheduled.GetScheduled(ctx, id)
			if err != nil {
				return err
			}
			due = append(due, m)
		}
		return err
	}); err != nil {
		return 0, err
	}
	sent := 0
	for _, m := range due {
		ok, err := s.sendScheduled(ctx, tenant, m)
		if err != nil {
			// Left pending: the next run tries again; its client id keeps it from going twice.
			s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "scheduled message failed",
				slog.String("scheduled_id", m.ID.String()), slog.String("error", err.Error()))
			continue
		}
		if ok {
			sent++
		}
	}
	return sent, nil
}

// sendScheduled sends one due scheduled message as its author, or marks why it did not go.
func (s *Service) sendScheduled(ctx context.Context, tenant uuid.UUID, m domain.Scheduled) (bool, error) {
	as, member, err := s.d.ActAs(ctx, tenant, m.AuthorID)
	if err != nil {
		return false, err
	}
	sent := false
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Scheduled.LockScheduled(ctx, m.ID)
		if err != nil {
			return err
		}
		if cur.Status != domain.ScheduledPending || cur.SendAt.After(s.d.Clock.Now()) {
			return nil // cancelled or moved meanwhile
		}
		finish := func(status domain.ScheduledStatus, reason string, msg *uuid.UUID) error {
			if _, err := s.d.Scheduled.FinishScheduled(ctx, m.ID, status, reason, msg, s.d.Clock.Now()); err != nil {
				return err
			}
			c, err := s.d.Repo.Get(ctx, m.ConversationID)
			if err != nil {
				return err
			}
			return s.announce(ctx, NoticeConversationUpdated, c, nil)
		}
		if !member {
			return finish(domain.ScheduledFailed, "author_gone", nil)
		}
		c, err := s.d.Repo.Lock(ctx, m.ConversationID)
		if err != nil {
			return err
		}
		if !c.Status.Active() {
			return finish(domain.ScheduledSkipped, domain.ReasonResolved, nil)
		}
		if cur.CancelOnReply {
			replied, err := s.d.Scheduled.RepliedSince(ctx, m.ConversationID, cur.UpdatedAt)
			if err != nil {
				return err
			}
			if replied {
				return finish(domain.ScheduledSkipped, domain.ReasonContactReplied, nil)
			}
		}
		msg, _, err := s.Send(as(ctx), m.ConversationID, SendInput{
			Kind: domain.KindMessage, Body: cur.Body, Format: cur.Format, ClientMessageID: "scheduled:" + m.ID.String(),
		})
		if reason := scheduledProblem(err); reason != "" {
			return finish(domain.ScheduledFailed, reason, nil)
		}
		if err != nil {
			return err
		}
		sent = true
		id := msg.ID
		return finish(domain.ScheduledSent, "", &id)
	})
	return sent, err
}

// scheduledProblem is why a scheduled message could not go, for the reasons a person can
// act on; "" for any other error, which is retried.
func scheduledProblem(err error) string {
	for _, p := range []struct {
		err  error
		code string
	}{
		{domain.ErrReplyWindowClosed, "reply_window_closed"},
		{domain.ErrContactBlocked, "contact_not_writable"},
		{domain.ErrConversationResolved, domain.ReasonResolved},
		{domain.ErrNotAssignee, "not_assignee"},
		{domain.ErrNotConnected, "not_connected"},
		{domain.ErrCredentialsInvalid, "credentials_invalid"},
		{domain.ErrCapabilityUnsupported, "capability_unsupported"},
		{domain.ErrForbidden, "author_no_access"},
		{domain.ErrNotFound, "author_no_access"},
		{domain.ErrInvalidMessage, "invalid_message"},
	} {
		if errors.Is(err, p.err) {
			return p.code
		}
	}
	return ""
}
