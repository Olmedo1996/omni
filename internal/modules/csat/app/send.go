package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/csat/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Resolved is called in the transaction of a conversation's resolution: when an inbox of the
// company sends surveys, it queues the decision, which exists only if the resolution commits.
func (s *Service) Resolved(ctx context.Context, conversation, event uuid.UUID) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	// Most companies send no survey: no job for their resolutions.
	any, err := s.d.Repo.AnyEnabled(ctx)
	if err != nil || !any {
		return err
	}
	return s.d.Enqueuer.EnqueueSend(ctx, SendJob{TenantID: tenant, ConversationID: conversation, EventID: event})
}

// Send is the job: it decides whether the resolution gets a survey (§5.1) and sends it. A
// retry does nothing that was already done: the survey of the cycle is unique and the
// message carries a client id of the survey.
func (s *Service) Send(ctx context.Context, j SendJob) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != j.TenantID {
		return domain.ErrJobTenantMismatch
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		r, err := s.d.Repo.Resolution(ctx, j.ConversationID)
		if err != nil {
			if err == domain.ErrNotFound {
				return nil // deleted meanwhile
			}
			return err
		}
		st, err := s.settings(ctx, r.InboxID)
		if err != nil {
			return err
		}
		now := s.now()
		send, why := domain.Decide(st, r, now)
		if !send {
			skipped.Add(ctx, 1, reasonAttr(why))
			return nil
		}
		raw, tok, err := domain.NewToken(s.d.Random, j.TenantID)
		if err != nil {
			return err
		}
		id := s.d.IDs.New()
		created, err := s.d.Repo.InsertSurvey(ctx, NewSurvey{
			ID: id, ConversationID: r.ConversationID, InboxID: r.InboxID, CycleStartedAt: *r.CycleStartedAt,
			TeamID: r.TeamID, AssigneeID: r.AssigneeID, TokenHash: tok.Hash, SentAt: now,
			ExpiresAt: now.Add(time.Duration(st.WindowDays) * 24 * time.Hour),
		})
		if err != nil || !created {
			return err
		}
		text := st.Message
		if text == "" {
			loc, err := s.d.Repo.TenantLocale(ctx, j.TenantID)
			if err != nil {
				return err
			}
			text = domain.DefaultMessage(loc)
		}
		sent, problem, err := s.d.Conversations.Send(ctx, r.ConversationID, text+"\n"+s.link(raw), "csat:"+id.String())
		if err != nil {
			return err
		}
		if !sent {
			// Nothing reached the customer: the cycle keeps no survey, its history says why.
			if err := s.d.Repo.DeleteSurvey(ctx, id); err != nil {
				return err
			}
			skipped.Add(ctx, 1, reasonAttr(notSentReason(problem)))
			return s.d.Conversations.Line(ctx, Line{Conversation: r.ConversationID, Kind: LineNotSent, Survey: id,
				Reason: notSentReason(problem), At: now})
		}
		sentCount.Add(ctx, 1)
		return s.d.Conversations.Line(ctx, Line{Conversation: r.ConversationID, Kind: LineSent, Survey: id, At: now})
	})
}

// notSentReason names why the message could not go, as the history shows it.
func notSentReason(problem string) string {
	if strings.Contains(problem, "window") {
		return domain.SkipWindow
	}
	return domain.SkipUndeliver
}

// link is the survey's public page.
func (s *Service) link(token string) string {
	return fmt.Sprintf("%s/survey/%s", strings.TrimRight(s.d.PublicURL, "/"), token)
}

// Purge deletes, in every company, the surveys never answered after domain.PurgeAfter.
func (s *Service) Purge(ctx context.Context) (int64, error) {
	var tenants []uuid.UUID
	if err := s.d.Tx.WithoutTenant(ctx, "csat: list companies to purge unanswered surveys", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	}); err != nil {
		return 0, err
	}
	before := s.now().Add(-domain.PurgeAfter)
	var total int64
	for _, t := range tenants {
		if err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
			n, err := s.d.Repo.PurgeUnanswered(ctx, before)
			total += n
			return err
		}); err != nil {
			return total, err
		}
	}
	return total, nil
}
