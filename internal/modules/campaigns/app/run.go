package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/campaigns/domain"
	"github.com/Olmedo1996/omni/internal/platform/listfilter"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Pace of the sending.
const (
	// BatchEvery is how often a running campaign takes its next batch of rate_per_minute.
	// A little under the minute of the tick, so no tick misses a batch.
	BatchEvery = 50 * time.Second
	// FreezePage is how many contacts of the audience are listed at a time when it starts.
	FreezePage = 500
	// DueLimit is how many due campaigns one tick wakes.
	DueLimit = 500
)

// Tick wakes, every minute, the campaigns whose start or next batch came: each gets its
// advance job, in its company.
func (s *Service) Tick(ctx context.Context) (int, error) {
	var due []Due
	if err := s.d.Tx.WithoutTenant(ctx, "campaigns: find the campaigns whose next step came", func(ctx context.Context) error {
		var err error
		due, err = s.d.Repo.Due(ctx, s.now(), DueLimit)
		return err
	}); err != nil {
		return 0, err
	}
	for _, d := range due {
		if err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, d.TenantID), func(ctx context.Context) error {
			return s.d.Enqueuer.EnqueueAdvance(ctx, d.TenantID, d.ID)
		}); err != nil {
			return 0, err
		}
	}
	return len(due), nil
}

// Advance is the advance job of a campaign: it starts it when its time came (freezing its
// audience), takes the next batch of recipients and queues their sends, and completes it
// once nobody is left. Under the campaign's row lock, so two runs never take the same batch.
func (s *Service) Advance(ctx context.Context, tenant, id uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenant {
		return domain.ErrJobTenantMismatch
	}
	now := s.now()
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Lock(ctx, id)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		switch c.Status {
		case domain.StatusScheduled:
			if c.ScheduledAt != nil && c.ScheduledAt.After(now) {
				return nil
			}
			started, ok, err := s.d.Repo.Start(ctx, id, now)
			if err != nil || !ok {
				return err
			}
			if err := s.freeze(ctx, started, now); err != nil {
				return err
			}
		case domain.StatusRunning:
			if c.NextBatchAt != nil && c.NextBatchAt.After(now) {
				return nil
			}
		default:
			return nil
		}
		provider, archived, err := s.d.Repo.InboxProvider(ctx, c.InboxID)
		if errors.Is(err, domain.ErrNotFound) || (err == nil && (archived || provider != providerOf(c.Channel))) {
			_, err = s.d.Repo.AutoPause(ctx, id, domain.PauseInboxGone, now)
			return err
		}
		if err != nil {
			return err
		}
		if _, err := s.d.Repo.FailStaleSending(ctx, id, now.Add(-domain.SendingTimeout), now); err != nil {
			return err
		}
		taken, err := s.d.Repo.TakePending(ctx, id, c.RatePerMinute, now)
		if err != nil {
			return err
		}
		for _, t := range taken {
			if err := s.d.Enqueuer.EnqueueSend(ctx, tenant, id, t.ID); err != nil {
				return err
			}
		}
		if len(taken) == 0 {
			pending, sending, err := s.d.Repo.CountOpen(ctx, id)
			if err != nil {
				return err
			}
			if pending == 0 && sending == 0 {
				_, err = s.d.Repo.Complete(ctx, id, now)
				return err
			}
		}
		return s.d.Repo.SetNextBatch(ctx, id, now.Add(BatchEvery), now)
	})
}

// freeze lists the audience of a campaign that starts, once: who receives it is pending, who
// does not is skipped with the reason.
func (s *Service) freeze(ctx context.Context, c domain.Campaign, now time.Time) error {
	f, err := listfilter.Parse(c.AudienceFilter)
	if err != nil {
		return err
	}
	after := uuid.Nil
	for {
		page, err := s.d.Contacts.Audience(ctx, f, after, FreezePage)
		if err != nil {
			return err
		}
		for _, ct := range page {
			r := NewRecipient{ID: s.d.IDs.New(), CampaignID: c.ID, ContactID: ct.ID, Status: domain.RecipientPending}
			if why := domain.LeftOut(c.Channel, c.ConsentMode, ct.Consent, ct.Blocked, c.Reachable(ct.Email, ct.Phone)); why != "" {
				r.Status, r.Reason = domain.RecipientSkipped, why
			}
			if _, err := s.d.Repo.InsertRecipient(ctx, r, now); err != nil {
				return err
			}
			after = ct.ID
		}
		if len(page) < FreezePage {
			return nil
		}
	}
}

// providerOf is the provider of the inboxes that send a campaign of the channel.
func providerOf(ch domain.Channel) string {
	if ch == domain.ChannelEmail {
		return EmailProvider
	}
	return TemplateProvider
}

// Send is the send job of one recipient. The contact is checked again right before the
// send (it may have unsubscribed since the start); the message goes with no transaction open,
// with a client id of the campaign and the contact, so a retry finds it instead of sending
// twice.
func (s *Service) Send(ctx context.Context, tenant, campaign, recipient uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenant {
		return domain.ErrJobTenantMismatch
	}
	now := s.now()
	var (
		c    domain.Campaign
		r    Recipient
		vars map[string]string
		mail CampaignEmail
		skip bool
	)
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		// The campaign first, then the recipient, as the advance does: a recipient that
		// finishes sees the others that finished before it, so the last one completes the
		// campaign (two finishing at once each saw the other still sending and left it).
		var err error
		c, err = s.d.Repo.Lock(ctx, campaign)
		if errors.Is(err, domain.ErrNotFound) {
			skip = true
			return nil
		}
		if err != nil {
			return err
		}
		r, err = s.d.Repo.LockRecipient(ctx, recipient)
		if errors.Is(err, domain.ErrNotFound) {
			skip = true
			return nil
		}
		if err != nil {
			return err
		}
		if r.Status != domain.RecipientSending || r.CampaignID != campaign {
			skip = true
			return nil
		}
		switch c.Status {
		case domain.StatusRunning:
		case domain.StatusCancelled, domain.StatusCompleted:
			skip = true
			return s.finish(ctx, campaign, Finish{ID: r.ID, Status: domain.RecipientSkipped, Reason: domain.ReasonCancelled}, now)
		default:
			// Paused: the recipient waits for the resume.
			skip = true
			return s.d.Repo.FinishRecipient(ctx, Finish{ID: r.ID, Status: domain.RecipientPending}, now)
		}
		ct, ok, err := s.d.Contacts.ContactForCampaign(ctx, r.ContactID)
		if err != nil {
			return err
		}
		why := domain.ReasonGone
		if ok {
			why = domain.LeftOut(c.Channel, c.ConsentMode, ct.Consent, ct.Blocked, c.Reachable(ct.Email, ct.Phone))
		}
		rc := domain.Recipient{Name: ct.Name, Email: ct.Email, Phone: ct.Phone, Attributes: ct.Attributes}
		if why == "" && c.Channel == domain.ChannelEmail {
			var missing string
			if mail, missing, err = s.mailFor(ctx, c, r, rc, tenant, now); err != nil {
				return err
			}
			if missing != "" {
				why = domain.ReasonMissingVariable
			}
		} else if why == "" {
			var missing string
			vars, missing = domain.Fill(c.Variables, rc)
			if missing != "" {
				why = domain.ReasonMissingVariable
			}
		}
		if why != "" {
			skip = true
			return s.finish(ctx, campaign, Finish{ID: r.ID, Status: domain.RecipientSkipped, Reason: why}, now)
		}
		return nil
	})
	if err != nil || skip {
		return err
	}
	var (
		sent    Sent
		problem string
	)
	if c.Channel == domain.ChannelEmail {
		sent, problem, err = s.d.Conversations.SendEmail(ctx, mail)
	} else {
		sent, problem, err = s.d.Conversations.SendTemplate(ctx, c.InboxID, r.ContactID, c.TemplateName, c.TemplateLang, vars,
			domain.ClientID(campaign, r.ContactID), c.Name)
	}
	if err != nil {
		return err
	}
	done := s.now()
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.d.Repo.Lock(ctx, campaign); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return nil
			}
			return err
		}
		r, err := s.d.Repo.LockRecipient(ctx, recipient)
		if err != nil {
			return err
		}
		if r.Status != domain.RecipientSending {
			return nil
		}
		if problem != "" {
			f := Finish{ID: r.ID, Status: domain.RecipientFailed, Reason: problem}
			if sent.ConversationID != uuid.Nil {
				f.ConversationID = &sent.ConversationID
			}
			if err := s.finish(ctx, campaign, f, done); err != nil {
				return err
			}
			n, err := s.d.Repo.AddFailure(ctx, campaign, done)
			if err != nil {
				return err
			}
			if n >= domain.FailuresToPause {
				_, err = s.d.Repo.AutoPause(ctx, campaign, domain.PauseTooManyFailures, done)
			}
			return err
		}
		if err := s.finish(ctx, campaign, Finish{ID: r.ID, Status: domain.RecipientSent, ConversationID: &sent.ConversationID,
			MessageID: &sent.MessageID, SentAt: &done}, done); err != nil {
			return err
		}
		return s.d.Repo.ResetFailures(ctx, campaign)
	})
}

// finish records how a recipient ended; the last one completes the campaign at once, so
// the report need not wait for the next advance.
func (s *Service) finish(ctx context.Context, campaign uuid.UUID, f Finish, now time.Time) error {
	if err := s.d.Repo.FinishRecipient(ctx, f, now); err != nil {
		return err
	}
	recipients.Add(ctx, 1, statusAttr(f.Status))
	pending, sending, err := s.d.Repo.CountOpen(ctx, campaign)
	if err != nil || pending > 0 || sending > 0 {
		return err
	}
	_, err = s.d.Repo.Complete(ctx, campaign, now)
	return err
}
