package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/notifications/domain"
)

// ErrNothingToSend means a delivery job found nothing to send (read, no preference, no access).
var ErrNothingToSend = errors.New("notifications: nothing to send")

func (s *Service) conversationLink(id uuid.UUID) string {
	return s.d.PublicURL + "/c/" + url.PathEscape(id.String())
}

// SendEmail is the notifications.email job (§5.8): it claims the email of the notice's
// unread period in a short transaction, then sends it outside any transaction. A notice
// read meanwhile, a person without a verified address, a preference turned off or a
// conversation the person no longer sees sends nothing.
func (s *Service) SendEmail(ctx context.Context, tenant, id uuid.UUID) error {
	if err := jobTenant(ctx, tenant); err != nil {
		return err
	}
	if s.d.Mailer == nil {
		return errors.New("notifications: no mailer")
	}
	var (
		email  Email
		locale string
		result = "sent"
	)
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		n, err := s.d.Repo.Get(ctx, id)
		if errors.Is(err, domain.ErrNotFound) {
			result = "skipped_gone"
			return ErrNothingToSend
		}
		if err != nil {
			return err
		}
		prefs, err := s.preferences(ctx, n.UserID)
		if err != nil {
			return err
		}
		if !prefs[n.Reason].Email {
			result = "skipped_pref"
			return ErrNothingToSend
		}
		a, member, err := s.d.Directory.Access(ctx, n.UserID)
		if err != nil {
			return err
		}
		if !member || !a.Sees(n.InboxID) {
			result = "skipped_access"
			return ErrNothingToSend
		}
		r, err := s.d.Directory.Recipient(ctx, n.UserID)
		if err != nil {
			return err
		}
		if !r.Verified || r.Email == "" {
			result = "skipped_unverified"
			return ErrNothingToSend
		}
		c, err := s.d.Directory.Conversation(ctx, n.ConversationID)
		if err != nil {
			return err
		}
		briefs, err := s.d.Directory.Briefs(ctx, []uuid.UUID{n.ConversationID})
		if err != nil {
			return err
		}
		b := briefs[n.ConversationID]
		contact, err := s.d.Directory.ContactName(ctx, b.ContactID)
		if err != nil {
			return err
		}
		inbox, err := s.d.Directory.InboxName(ctx, c.InboxID)
		if err != nil {
			return err
		}
		company, err := s.d.Directory.TenantName(ctx, tenant)
		if err != nil {
			return err
		}
		// Claimed last, so a failure above leaves the email to the retry.
		n, ok, err := s.d.Repo.MarkEmailed(ctx, id, s.d.Clock.Now())
		if err != nil {
			return err
		}
		if !ok {
			result = "skipped_read"
			return ErrNothingToSend
		}
		locale = r.Locale
		email = Email{
			To: r.Email, Name: r.Name, TenantName: company, InboxName: inbox, ContactName: contact, Reason: n.Reason,
			Count: n.Count, ConversationNumber: b.Number, Link: s.conversationLink(n.ConversationID),
		}
		return nil
	})
	if errors.Is(err, ErrNothingToSend) {
		countDelivery(ctx, emailsTotal, result)
		return nil
	}
	if err != nil {
		return err
	}
	// The email is claimed: a failure here is not retried, so one email never goes twice
	// (spec 0030 §6). The notice stays in the panel.
	if err := s.d.Mailer.SendNotification(ctx, locale, email); err != nil {
		countDelivery(ctx, emailsTotal, "failed")
		s.d.Logger.WarnContext(ctx, "notification email not sent", "notification_id", id.String(), "error", err.Error())
		return nil
	}
	countDelivery(ctx, emailsTotal, result)
	return nil
}

// pushTarget is a browser to push to, already decrypted.
type pushTarget struct {
	id  uuid.UUID
	sub domain.Subscription
}

// SendPush is the notifications.push job (§5.9): one push to every browser of the person in
// the company. Calls to the push services happen outside any transaction; a browser that no
// longer takes pushes is forgotten.
func (s *Service) SendPush(ctx context.Context, tenant, id uuid.UUID) error {
	if err := jobTenant(ctx, tenant); err != nil {
		return err
	}
	if s.d.Pusher == nil || s.d.Sealer == nil {
		return nil // push off: nothing to do
	}
	var (
		targets []pushTarget
		p       Push
	)
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		n, err := s.d.Repo.Get(ctx, id)
		if errors.Is(err, domain.ErrNotFound) {
			return ErrNothingToSend
		}
		if err != nil {
			return err
		}
		prefs, err := s.preferences(ctx, n.UserID)
		if err != nil {
			return err
		}
		if !prefs[n.Reason].Push {
			return ErrNothingToSend
		}
		a, member, err := s.d.Directory.Access(ctx, n.UserID)
		if err != nil {
			return err
		}
		if !member || !a.Sees(n.InboxID) {
			return ErrNothingToSend
		}
		subs, err := s.d.Repo.Subscriptions(ctx, n.UserID)
		if err != nil {
			return err
		}
		for _, st := range subs {
			plain, err := s.d.Sealer.Open(st.Secret, subscriptionAAD(tenant, st.ID), st.KeyID)
			if err != nil {
				s.d.Logger.WarnContext(ctx, "push subscription unreadable", "subscription_id", st.ID.String())
				continue
			}
			var sub domain.Subscription
			if json.Unmarshal(plain, &sub) != nil {
				continue
			}
			targets = append(targets, pushTarget{id: st.ID, sub: sub})
		}
		if len(targets) == 0 {
			return ErrNothingToSend
		}
		briefs, err := s.d.Directory.Briefs(ctx, []uuid.UUID{n.ConversationID})
		if err != nil {
			return err
		}
		b := briefs[n.ConversationID]
		contact, err := s.d.Directory.ContactName(ctx, b.ContactID)
		if err != nil {
			return err
		}
		r, err := s.d.Directory.Recipient(ctx, n.UserID)
		if err != nil {
			return err
		}
		p = Push{
			Title: fmt.Sprintf("#%d %s", b.Number, contact), Body: pushText(r.Locale, n.Reason, n.Count),
			Tag: "conversation:" + n.ConversationID.String(), URL: "/c/" + url.PathEscape(n.ConversationID.String()),
		}
		return nil
	})
	if errors.Is(err, ErrNothingToSend) {
		return nil
	}
	if err != nil {
		return err
	}
	var failed error
	for _, t := range targets {
		err := s.d.Pusher.Send(ctx, t.sub, p)
		switch {
		case errors.Is(err, domain.ErrSubscriptionExpired):
			countDelivery(ctx, pushesTotal, "expired")
			if err := s.forgetSubscription(ctx, tenant, t.id); err != nil {
				return err
			}
		case err != nil:
			countDelivery(ctx, pushesTotal, "failed")
			failed = err
		default:
			countDelivery(ctx, pushesTotal, "sent")
			_ = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
				return s.d.Repo.TouchSubscription(ctx, t.id, s.d.Clock.Now())
			})
		}
	}
	return failed // River retries; browsers that took it get it again only if they missed it
}

func (s *Service) forgetSubscription(ctx context.Context, tenant, id uuid.UUID) error {
	return s.d.Tx.WithTenant(withTenant(ctx, tenant), func(ctx context.Context) error {
		return s.d.Repo.DeleteSubscription(ctx, id)
	})
}

// Sweep deletes old notices and keeps at most KeptPerPerson per person, company by company
// (the daily job, §5.11).
func (s *Service) Sweep(ctx context.Context) (int64, error) {
	g, ok := s.d.Tx.(TxGlobal)
	if !ok {
		return 0, errors.New("notifications: the transaction runner cannot run without a company")
	}
	var tenants []uuid.UUID
	err := g.WithoutTenant(ctx, "notifications: list companies for the retention", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	})
	if err != nil {
		return 0, err
	}
	before := s.d.Clock.Now().Add(-domain.KeptDays * 24 * time.Hour)
	var total int64
	for _, t := range tenants {
		err := s.d.Tx.WithTenant(withTenant(ctx, t), func(ctx context.Context) error {
			n, err := s.d.Repo.DeleteOld(ctx, before)
			if err != nil {
				return err
			}
			m, err := s.d.Repo.Trim(ctx, domain.KeptPerPerson)
			if err != nil {
				return err
			}
			r, err := s.sweepReminders(ctx)
			total += n + m + r
			return err
		})
		if err != nil {
			return total, err
		}
	}
	countSwept(ctx, total)
	return total, nil
}
