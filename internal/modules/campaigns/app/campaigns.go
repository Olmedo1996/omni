package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/campaigns/domain"
	"github.com/Olmedo1996/omni/internal/platform/listfilter"
)

// Limits of the use cases.
const (
	MaxPage = 100
	// MaxScheduleAhead is how far ahead a campaign may be scheduled.
	MaxScheduleAhead = 90 * 24 * time.Hour
	// TemplateProvider is the only provider whose inboxes send templates (spec 0059 PR 1).
	TemplateProvider = "whatsapp"
	// EmailProvider is the provider of the inboxes that send email campaigns (spec 0059 PR 2).
	EmailProvider = "email"
)

// checkDraft normalizes and checks a draft, its filter and its inbox, in the transaction of ctx.
func (s *Service) checkDraft(ctx context.Context, d domain.Draft) (domain.Draft, error) {
	d = d.Normalize()
	verr := &domain.ValidationError{}
	if err := d.Validate(); err != nil && !errors.As(err, &verr) {
		return d, err
	}
	if _, err := listfilter.Parse(d.AudienceFilter); err != nil {
		verr.Fields = append(verr.Fields, domain.FieldError{Field: "audience_filter", Code: "invalid"})
	}
	if d.InboxID != uuid.Nil {
		provider, archived, err := s.d.Repo.InboxProvider(ctx, d.InboxID)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			verr.Fields = append(verr.Fields, domain.FieldError{Field: "inbox_id", Code: "not_found"})
		case err != nil:
			return d, err
		case archived:
			verr.Fields = append(verr.Fields, domain.FieldError{Field: "inbox_id", Code: "archived"})
		case d.Channel == domain.ChannelEmail && provider != EmailProvider:
			verr.Fields = append(verr.Fields, domain.FieldError{Field: "inbox_id", Code: "not_email"})
		case d.Channel != domain.ChannelEmail && provider != TemplateProvider:
			verr.Fields = append(verr.Fields, domain.FieldError{Field: "inbox_id", Code: "no_templates"})
		}
	}
	if len(verr.Fields) > 0 {
		return d, verr
	}
	return d, nil
}

// Create writes a draft.
func (s *Service) Create(ctx context.Context, d domain.Draft) (domain.Campaign, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Campaign{}, err
	}
	var out domain.Campaign
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		d, err := s.checkDraft(ctx, d)
		if err != nil {
			return err
		}
		by := a.UserID
		out, err = s.d.Repo.Insert(ctx, domain.Campaign{
			ID: s.d.IDs.New(), TenantID: a.TenantID, Name: d.Name, InboxID: d.InboxID, Channel: d.Channel,
			TemplateName: d.TemplateName, TemplateLang: d.TemplateLang, EmailSubject: d.EmailSubject, EmailBody: d.EmailBody, Variables: d.Variables, AudienceFilter: d.AudienceFilter,
			AudienceViewID: d.AudienceViewID, ConsentMode: d.ConsentMode, RatePerMinute: d.RatePerMinute,
			Status: domain.StatusDraft, CreatedBy: &by, CreatedAt: s.now(),
		})
		return err
	})
	return out, err
}

// Get reads one campaign.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (domain.Campaign, error) {
	if _, err := s.d.Auth.Read(ctx); err != nil {
		return domain.Campaign{}, err
	}
	var out domain.Campaign
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.Get(ctx, id)
		return err
	})
	return out, err
}

// List returns a page of campaigns, newest first, and whether more follow.
func (s *Service) List(ctx context.Context, after *Cursor, limit int) ([]domain.Campaign, bool, error) {
	if _, err := s.d.Auth.Read(ctx); err != nil {
		return nil, false, err
	}
	if limit <= 0 || limit > MaxPage {
		limit = MaxPage
	}
	var out []domain.Campaign
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.List(ctx, after, limit+1)
		return err
	})
	more := len(out) > limit
	if more {
		out = out[:limit]
	}
	return out, more, err
}

// Update changes a draft at the version read.
func (s *Service) Update(ctx context.Context, id uuid.UUID, d domain.Draft, version int) (domain.Campaign, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return domain.Campaign{}, err
	}
	var out domain.Campaign
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if c.Status != domain.StatusDraft {
			return domain.ErrNotEditable
		}
		if c.Version != version {
			return domain.ErrVersionConflict
		}
		if d, err = s.checkDraft(ctx, d); err != nil {
			return err
		}
		out, err = s.d.Repo.UpdateDraft(ctx, id, d, version, s.now())
		return err
	})
	return out, err
}

// Delete removes a draft; a campaign that ran is cancelled instead, to keep its report.
func (s *Service) Delete(ctx context.Context, id uuid.UUID, version int) error {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if c.Status != domain.StatusDraft {
			return domain.ErrNotEditable
		}
		if c.Version != version {
			return domain.ErrVersionConflict
		}
		_, err = s.d.Repo.DeleteDraft(ctx, id, version)
		return err
	})
}

// Schedule sends a draft at the time given, or now when at is nil or past. A campaign whose
// audience receives nothing cannot be scheduled.
func (s *Service) Schedule(ctx context.Context, id uuid.UUID, at *time.Time, version int) (domain.Campaign, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Campaign{}, err
	}
	now := s.now()
	when := now
	if at != nil && at.After(now) {
		if at.Sub(now) > MaxScheduleAhead {
			return domain.Campaign{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "scheduled_at", Code: "too_far"}}}
		}
		when = *at
	}
	var out domain.Campaign
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.locked(ctx, id, version)
		if err != nil {
			return err
		}
		if c.Status != domain.StatusDraft {
			return domain.ErrInvalidTransition
		}
		d := draftOf(c)
		if _, err := s.checkDraft(ctx, d); err != nil {
			return err
		}
		f, _ := listfilter.Parse(c.AudienceFilter)
		n, err := s.d.Contacts.CountAudience(ctx, f)
		if err != nil {
			return err
		}
		if receivers(n, c.Channel, c.ConsentMode) == 0 {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "audience_filter", Code: "audience_empty"}}}
		}
		c.Status, c.ScheduledAt = domain.StatusScheduled, &when
		if out, err = s.d.Repo.SetStatus(ctx, c, version, now); err != nil {
			return err
		}
		if !when.After(now) {
			return s.d.Enqueuer.EnqueueAdvance(ctx, a.TenantID, id)
		}
		return nil
	})
	return out, err
}

// Pause stops a scheduled or running campaign; what is being sent finishes.
func (s *Service) Pause(ctx context.Context, id uuid.UUID, version int) (domain.Campaign, error) {
	return s.transition(ctx, id, version, func(c *domain.Campaign, _ time.Time) error {
		if !c.Status.CanPause() {
			return domain.ErrInvalidTransition
		}
		c.Status, c.PauseReason, c.NextBatchAt = domain.StatusPaused, nil, nil
		return nil
	})
}

// Resume goes on with a paused campaign: from where it stopped, or at its time when it never
// started.
func (s *Service) Resume(ctx context.Context, id uuid.UUID, version int) (domain.Campaign, error) {
	return s.transition(ctx, id, version, func(c *domain.Campaign, now time.Time) error {
		if !c.Status.CanResume() {
			return domain.ErrInvalidTransition
		}
		c.PauseReason = nil
		if c.StartedAt == nil {
			c.Status = domain.StatusScheduled
			return nil
		}
		c.Status, c.NextBatchAt = domain.StatusRunning, &now
		return nil
	})
}

// Cancel ends a campaign for good: whoever was not sent to yet is left out.
func (s *Service) Cancel(ctx context.Context, id uuid.UUID, version int) (domain.Campaign, error) {
	return s.transition(ctx, id, version, func(c *domain.Campaign, now time.Time) error {
		if !c.Status.CanCancel() {
			return domain.ErrInvalidTransition
		}
		c.Status, c.FinishedAt, c.NextBatchAt = domain.StatusCancelled, &now, nil
		return nil
	})
}

func (s *Service) transition(ctx context.Context, id uuid.UUID, version int, change func(*domain.Campaign, time.Time) error) (domain.Campaign, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Campaign{}, err
	}
	now := s.now()
	var out domain.Campaign
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.locked(ctx, id, version)
		if err != nil {
			return err
		}
		if err := change(&c, now); err != nil {
			return err
		}
		if out, err = s.d.Repo.SetStatus(ctx, c, version, now); err != nil {
			return err
		}
		switch out.Status {
		case domain.StatusCancelled:
			_, err = s.d.Repo.SkipPending(ctx, id, domain.ReasonCancelled, now)
			return err
		case domain.StatusRunning:
			return s.d.Enqueuer.EnqueueAdvance(ctx, a.TenantID, id)
		case domain.StatusScheduled:
			if out.ScheduledAt != nil && !out.ScheduledAt.After(now) {
				return s.d.Enqueuer.EnqueueAdvance(ctx, a.TenantID, id)
			}
		}
		return nil
	})
	return out, err
}

func (s *Service) locked(ctx context.Context, id uuid.UUID, version int) (domain.Campaign, error) {
	c, err := s.d.Repo.Lock(ctx, id)
	if err != nil {
		return c, err
	}
	if c.Version != version {
		return c, domain.ErrVersionConflict
	}
	return c, nil
}

func draftOf(c domain.Campaign) domain.Draft {
	return domain.Draft{Name: c.Name, InboxID: c.InboxID, Channel: c.Channel, TemplateName: c.TemplateName,
		TemplateLang: c.TemplateLang, EmailSubject: c.EmailSubject, EmailBody: c.EmailBody, Variables: c.Variables, AudienceFilter: c.AudienceFilter, AudienceViewID: c.AudienceViewID,
		ConsentMode: c.ConsentMode, RatePerMinute: c.RatePerMinute}
}

// receivers is how many of the audience would receive it by the channel in the consent mode.
func receivers(n AudienceCounts, ch domain.Channel, mode domain.ConsentMode) int {
	switch {
	case ch == domain.ChannelEmail && mode == domain.ConsentNotRevoked:
		return n.EmailNotRevoked
	case ch == domain.ChannelEmail:
		return n.EmailGranted
	case mode == domain.ConsentNotRevoked:
		return n.PhoneNotRevoked
	}
	return n.PhoneGranted
}

// Preview is how the audience of a filter stands before a campaign is scheduled.
type Preview struct {
	Counts AudienceCounts
	// Receivers is how many would receive it in the consent mode asked.
	Receivers int
}

// AudiencePreview counts the contacts of a filter for a campaign.
func (s *Service) AudiencePreview(ctx context.Context, filter string, ch domain.Channel, mode domain.ConsentMode) (Preview, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return Preview{}, err
	}
	if strings.TrimSpace(filter) == "" {
		filter = `{"conditions":[]}`
	}
	if mode == "" {
		mode = domain.ConsentGranted
	}
	if ch == "" {
		ch = domain.ChannelWhatsApp
	}
	if mode != domain.ConsentGranted && mode != domain.ConsentNotRevoked {
		return Preview{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "consent_mode", Code: "invalid"}}}
	}
	f, err := listfilter.Parse(filter)
	if err != nil {
		return Preview{}, err
	}
	var out Preview
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		n, err := s.d.Contacts.CountAudience(ctx, f)
		out = Preview{Counts: n, Receivers: receivers(n, ch, mode)}
		return err
	})
	return out, err
}

// Report returns the numbers of a campaign.
func (s *Service) Report(ctx context.Context, id uuid.UUID) (domain.Campaign, domain.Report, error) {
	if _, err := s.d.Auth.Read(ctx); err != nil {
		return domain.Campaign{}, domain.Report{}, err
	}
	var c domain.Campaign
	var r domain.Report
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		if c, err = s.d.Repo.Get(ctx, id); err != nil {
			return err
		}
		r, err = s.d.Repo.Report(ctx, id)
		return err
	})
	return c, r, err
}

// RecipientStates are the filters of the recipients list.
var RecipientStates = map[string]bool{"": true, "pending": true, "sent": true, "failed": true, "skipped": true,
	"delivered": true, "read": true, "replied": true}

// Recipients returns a page of a campaign's recipients in id order, and whether more follow.
func (s *Service) Recipients(ctx context.Context, id, after uuid.UUID, state string, limit int) ([]RecipientLine, bool, error) {
	if _, err := s.d.Auth.Read(ctx); err != nil {
		return nil, false, err
	}
	if !RecipientStates[state] {
		return nil, false, &domain.ValidationError{Fields: []domain.FieldError{{Field: "state", Code: "invalid"}}}
	}
	if limit <= 0 || limit > MaxPage {
		limit = MaxPage
	}
	var out []RecipientLine
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.d.Repo.Get(ctx, id); err != nil {
			return err
		}
		var err error
		out, err = s.d.Repo.Recipients(ctx, id, after, state, limit+1)
		return err
	})
	more := len(out) > limit
	if more {
		out = out[:limit]
	}
	return out, more, err
}
