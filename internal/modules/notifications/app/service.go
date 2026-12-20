package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/notifications/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// DefaultEmailDelay is how long a notice waits unread before its email (§5.8).
const DefaultEmailDelay = 5 * time.Minute

// Deps are what the service needs.
type Deps struct {
	Auth      Auth
	Tx        TxRunner
	Repo      Repository
	Directory Directory
	Jobs      Enqueuer
	Publisher Publisher
	// Mailer and Pusher are nil where no email or push is sent (the api role, or push
	// without VAPID keys).
	Mailer Mailer
	Pusher Pusher
	Sealer Sealer
	// PublicURL is the address of the panel, for links in emails and pushes.
	PublicURL string
	// EmailDelay is NOTIFY_EMAIL_DELAY (DefaultEmailDelay when zero).
	EmailDelay time.Duration
	// AnyPushHost accepts any push endpoint (PUSH_ALLOW_ANY_ENDPOINT, local trials and E2E).
	AnyPushHost bool
	// PushConfigured is whether VAPID keys exist (subscriptions are refused otherwise).
	PushConfigured bool
	PublicKey      string
	Clock          clock.Clock
	IDs            interface{ New() uuid.UUID }
	Logger         *slog.Logger
}

// Service is the notifications use cases.
type Service struct{ d Deps }

// NewService returns the service.
func NewService(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.EmailDelay <= 0 {
		d.EmailDelay = DefaultEmailDelay
	}
	return &Service{d: d}
}

// UseDirectory sets the reads of other modules (bootstrap, once they exist).
func (s *Service) UseDirectory(d Directory) { s.d.Directory = d }

func withTenant(ctx context.Context, tenant uuid.UUID) context.Context {
	return ptenancy.WithTenantID(ctx, tenant)
}

// jobTenant checks that a job runs in the company it names.
func jobTenant(ctx context.Context, tenant uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenant {
		return domain.ErrJobTenantMismatch
	}
	return nil
}

// Enqueue queues the fan-out of an event in the transaction of ctx (the conversations module
// calls it when something happens).
func (s *Service) Enqueue(ctx context.Context, e domain.Event) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	return s.d.Jobs.Fanout(ctx, tenant, e)
}

// Mentionable reports, in the transaction of ctx, whether the person may be mentioned in a
// conversation of the inbox: a member of the company who sees the inbox.
func (s *Service) Mentionable(ctx context.Context, inbox, user uuid.UUID) (bool, error) {
	a, member, err := s.d.Directory.Access(ctx, user)
	if err != nil || !member {
		return false, err
	}
	return a.Sees(inbox), nil
}

// ConversationRead marks the person's notice of the conversation read up to seq, in the
// transaction of ctx, and tells their panels when it changed (§5.7).
func (s *Service) ConversationRead(ctx context.Context, conversation, user uuid.UUID, seq int64) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	n, err := s.d.Repo.ConversationRead(ctx, user, conversation, seq, s.d.Clock.Now())
	if err != nil || n == 0 {
		return err
	}
	return s.d.Publisher.NotificationsChanged(ctx, tenant, user)
}

// preferences returns the media of the person, defaults included.
func (s *Service) preferences(ctx context.Context, user uuid.UUID) (domain.Preferences, error) {
	stored, err := s.d.Repo.Preferences(ctx, user)
	if err != nil {
		return nil, err
	}
	return domain.MergePreferences(stored), nil
}

// Fanout turns one event into notices (the notifications.fanout job). It reads the
// conversation as it is now, checks each person's access and preferences, and upserts
// their notice; email and push jobs are queued in the same transaction.
func (s *Service) Fanout(ctx context.Context, tenant uuid.UUID, e domain.Event) error {
	if err := jobTenant(ctx, tenant); err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Directory.Conversation(ctx, e.ConversationID)
		if errors.Is(err, domain.ErrNotFound) {
			return nil // deleted meanwhile: nothing to tell
		}
		if err != nil {
			return err
		}
		var members []uuid.UUID
		switch {
		case e.Kind == domain.EventCreated && c.AssigneeID == nil:
			if members, err = s.d.Directory.InboxMembers(ctx, c.InboxID); err != nil {
				return err
			}
		case e.Kind == domain.EventSLAMissed && c.AssigneeID == nil:
			if members, err = s.d.Directory.InboxLeads(ctx, c.InboxID); err != nil {
				return err
			}
		}
		for _, t := range domain.Targets(e, c, members) {
			if err := s.notify(ctx, tenant, e, c, t); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) notify(ctx context.Context, tenant uuid.UUID, e domain.Event, c domain.Conversation, t domain.Target) error {
	a, member, err := s.d.Directory.Access(ctx, t.UserID)
	if err != nil {
		return err
	}
	if !member || !a.Sees(c.InboxID) {
		return nil // §5.10: never about a conversation the person cannot see
	}
	prefs, err := s.preferences(ctx, t.UserID)
	if err != nil {
		return err
	}
	media := prefs[t.Reason]
	if !media.Any() {
		return nil // §5.6
	}
	at := e.At
	if at.IsZero() {
		at = s.d.Clock.Now()
	}
	n, changed, err := s.d.Repo.Upsert(ctx, s.d.IDs.New(), domain.Change{
		TenantID: tenant, UserID: t.UserID, ConversationID: c.ID, InboxID: c.InboxID, Reason: t.Reason,
		ActorType: e.ActorType, ActorID: e.ActorID, EventID: e.EventID, Seq: e.Seq, At: at, Read: !media.InApp,
	})
	if err != nil || !changed {
		return err
	}
	count(ctx, notificationsChanged, n.Reason, n.Count == 1)
	if media.InApp {
		if err := s.d.Publisher.NotificationsChanged(ctx, tenant, t.UserID); err != nil {
			return err
		}
	}
	// The reason that counts for email and push is the one of this event: a "new message"
	// under an unread "assigned" still follows the "new message" preferences.
	if media.Email && (n.EmailedAt == nil || n.EmailedAt.Before(n.UnreadSince)) {
		if err := s.d.Jobs.Email(ctx, tenant, n.ID, n.UnreadSince, s.d.EmailDelay); err != nil {
			return err
		}
	}
	if media.Push && s.d.PushConfigured {
		if err := s.d.Jobs.Push(ctx, tenant, n.ID, e.EventID); err != nil {
			return err
		}
	}
	return nil
}
