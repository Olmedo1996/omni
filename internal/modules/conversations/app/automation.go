package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// Automation is an automation rule acting on conversations (spec 0031). Depth is the depth
// of the event that made it act: what it does produces events of depth Depth+1 (§5.4).
type Automation struct {
	TenantID uuid.UUID
	RuleID   uuid.UUID
	RuleName string
	Depth    int
	// FilesOf is the person whose uploads a note of omni carries: the agent of a recorded call
	// (spec 0069 part 3). uuid.Nil for a rule, which carries none.
	FilesOf uuid.UUID
}

type automationKey struct{}

// WithAutomation returns a context in which the use cases act as the rule, with the rights
// of an administrator of its company, and name the rule as the actor of what they do. Only
// the automations module creates it, from a job of that company.
func WithAutomation(ctx context.Context, r Automation) context.Context {
	return context.WithValue(ctx, automationKey{}, r)
}

// AutomationOf returns the rule acting in ctx, if any.
func AutomationOf(ctx context.Context) (Automation, bool) {
	r, ok := ctx.Value(automationKey{}).(Automation)
	return r, ok
}

// actorRef is who did something, as the timeline and messages record it.
type actorRef struct {
	Type  string
	ID    *uuid.UUID
	Label *string
}

// who is the actor of a change made by a: the person, or the rule.
func (a Actor) who() actorRef {
	if a.Assistant != nil {
		name := a.Assistant.Name
		return actorRef{Type: domain.ActorAssistant, Label: &name}
	}
	if a.Rule != nil {
		name := a.Rule.RuleName
		ref := actorRef{Type: domain.ActorAutomation, Label: &name}
		if a.Rule.RuleID != uuid.Nil { // uuid.Nil: an automatic reply of the inbox, labelled by its kind
			id := a.Rule.RuleID
			ref.ID = &id
		}
		return ref
	}
	uid := a.UserID
	return actorRef{Type: domain.ActorUser, ID: &uid}
}

// stamp sets the actor of e.
func (a Actor) stamp(e domain.Event) domain.Event {
	w := a.who()
	e.ActorType, e.ActorID, e.ActorLabel = w.Type, w.ID, w.Label
	return e
}

// AutomationEvent is a change automation rules may react to (spec 0031 §5.1). It carries
// ids, never text.
type AutomationEvent struct {
	// Kind is one of the Trigger* events.
	Kind           string
	ConversationID uuid.UUID
	// EventID is the timeline event or the message.
	EventID uuid.UUID
	// MessageID is the message of a message_received event.
	MessageID *uuid.UUID
	// OriginRule is the rule that caused the change; nil when a person, a contact or the
	// system did.
	OriginRule *uuid.UUID
	Depth      int
	At         time.Time
	// SLATarget is the missed target of an sla_missed event (spec 0034).
	SLATarget string
	// CSATRating is the rating (1 to 5) of a csat_received event (spec 0042).
	CSATRating int
	// SenderType is who wrote the message of a message_stored event (spec 0052).
	SenderType string
}

// TriggerMessageStored is no event of a rule: it tells the automator about every message to
// or from the contact (not notes), so rules that wait arm their waits (spec 0052).
const TriggerMessageStored = "message_stored"

// WaitEpisodes is where the open episodes of rules that wait start in a conversation, and
// whether it is resolved (spec 0052 §5), in the transaction of ctx.
type WaitEpisodes struct {
	NoTeamReply, NoCustomerReply int64
	Resolved                     bool
}

// WaitEpisodesOf reads them in the transaction of ctx.
func (s *Service) WaitEpisodesOf(ctx context.Context, id uuid.UUID) (WaitEpisodes, error) {
	c, err := s.d.Repo.Get(ctx, id)
	if err != nil {
		return WaitEpisodes{}, err
	}
	t, cr, err := s.d.Messages.WaitEpisodes(ctx, id)
	if err != nil {
		return WaitEpisodes{}, err
	}
	return WaitEpisodes{NoTeamReply: t, NoCustomerReply: cr, Resolved: c.Status == domain.StatusResolved}, nil
}

// The events of spec 0031 §5.1.
const (
	TriggerConversationCreated  = "conversation_created"
	TriggerMessageReceived      = "message_received"
	TriggerConversationAssigned = "conversation_assigned"
	TriggerConversationResolved = "conversation_resolved"
	TriggerConversationReopened = "conversation_reopened"
)

// triggerOf maps a timeline kind to the event rules hear, or "".
func triggerOf(kind string) string {
	switch kind {
	case domain.EventCreated:
		return TriggerConversationCreated
	case domain.EventClaimed, domain.EventAssigned, domain.EventTransferred, domain.EventUnassigned,
		domain.EventTeamChanged, domain.EventAutoAssigned, domain.EventReturnedToQueue:
		return TriggerConversationAssigned
	case domain.EventResolved:
		return TriggerConversationResolved
	case domain.EventReopened:
		return TriggerConversationReopened
	}
	return ""
}

// Automator is the automations module (spec 0031), set late with UseAutomator. Trigger runs
// in the transaction of ctx and queues the evaluation, which exists only if it commits.
type Automator interface {
	Trigger(ctx context.Context, e AutomationEvent) error
}

// UseAutomator connects the automations module.
func (s *Service) UseAutomator(a Automator) { s.d.Automator = a }

// automate tells the automator about e, with the origin and depth of ctx.
func (s *Service) automate(ctx context.Context, e AutomationEvent) error {
	if s.d.Automator == nil || automationOff(ctx) {
		return nil
	}
	if r, ok := AutomationOf(ctx); ok {
		rule := r.RuleID
		e.OriginRule, e.Depth = &rule, r.Depth+1
	}
	return s.d.Automator.Trigger(ctx, e)
}

// Facts is what the conditions of a rule read about a conversation (spec 0031 §5.2).
type Facts struct {
	Conversation domain.Conversation
	Tags         []string
	// The message of a message_received event (or the last one from the contact, for a
	// test): its text and whether it holds files. Empty without one.
	MessageBody     string
	MessageHasFiles bool
	// ChosenOption is the title of the option the message chose (spec 0062), "" for none.
	ChosenOption string
	// FirstForContact: the contact has no other conversation in the company.
	FirstForContact bool
	// LastTeamMessageAt is when somebody of the team last wrote to the contact, or nil.
	LastTeamMessageAt *time.Time
}

// FactsOf reads the facts of a conversation, in the transaction of ctx, without checking any
// permission: the automations module only asks about conversations of its own events or,
// for a test, of the company. message nil takes the last message of the contact.
func (s *Service) FactsOf(ctx context.Context, id uuid.UUID, message *uuid.UUID) (Facts, error) {
	c, err := s.d.Repo.Get(ctx, id)
	if err != nil {
		return Facts{}, err
	}
	tags, err := s.d.Repo.TagsFor(ctx, []uuid.UUID{id})
	if err != nil {
		return Facts{}, err
	}
	f := Facts{Conversation: c, Tags: tags[id]}
	var m domain.Message
	switch {
	case message != nil:
		m, err = s.d.Messages.Get(ctx, *message)
	default:
		m, err = s.d.Messages.LastIncoming(ctx, id)
	}
	switch {
	case err == nil:
		f.MessageBody, f.MessageHasFiles = m.Body, domain.HasMedia(m.ContentType)
		if m.ChosenOption != nil {
			f.ChosenOption = m.ChosenOption.Title
		}
	case !errors.Is(err, domain.ErrNotFound):
		return Facts{}, err
	}
	n, err := s.d.Repo.CountForContact(ctx, c.ContactID)
	if err != nil {
		return Facts{}, err
	}
	f.FirstForContact = n <= 1
	if f.LastTeamMessageAt, err = s.d.Messages.LastTeamMessageAt(ctx, id); err != nil {
		return Facts{}, err
	}
	return f, nil
}

// CompanyTags are the most used tags of the company of ctx, over every inbox, in the
// transaction of ctx (spec 0040: the tags AI classification may choose from).
func (s *Service) CompanyTags(ctx context.Context, limit int) ([]string, error) {
	return s.d.Repo.CompanyTags(ctx, limit)
}

// RecentIDs are the latest conversations of the company of ctx by activity, for testing a
// rule (spec 0031 §4).
func (s *Service) RecentIDs(ctx context.Context, limit int) ([]uuid.UUID, error) {
	return s.d.Repo.RecentIDs(ctx, limit)
}

// LockForAutomation takes the row lock of a conversation of the company, in the transaction
// of ctx, before a rule evaluates and acts (spec 0031 §6).
func (s *Service) LockForAutomation(ctx context.Context, id uuid.UUID) error {
	_, err := s.d.Repo.Lock(ctx, id)
	return err
}

// ApplyAutomation runs the steps of a rule acting in ctx (WithAutomation), in order, in the
// transaction of ctx, through the use cases a person uses. Unlike a macro, a step that
// cannot be applied in this conversation is skipped with its reason and the others still
// run (spec 0031 §4); any other error is returned and rolls everything back. When at least
// one step changed something, the automation_applied event names the rule.
func (s *Service) ApplyAutomation(ctx context.Context, id uuid.UUID, steps []Step) ([]StepResult, error) {
	r, ok := AutomationOf(ctx)
	if !ok {
		return nil, domain.ErrForbidden
	}
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]StepResult, len(steps))
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		changed := false
		for i, st := range steps {
			applied, err := s.step(ctx, a, id, st)
			if reason := stepProblem(err); reason != "" {
				out[i] = StepResult{Problem: reason}
				continue
			}
			if err != nil {
				return err
			}
			out[i] = StepResult{Applied: applied}
			changed = changed || applied
		}
		if !changed || r.RuleID == uuid.Nil {
			return nil
		}
		rule := r.RuleID
		return s.d.Repo.InsertEvent(ctx, a.stamp(domain.Event{
			ID: s.d.IDs.New(), ConversationID: id, Kind: domain.EventAutomationApplied, TargetID: &rule, CreatedAt: s.d.Clock.Now(),
		}))
	})
	return out, err
}

// Snooze puts an active conversation aside until a time (spec 0031 §5.3); a message of the
// contact or the time coming opens it again.
func (s *Service) snooze(ctx context.Context, a Actor, id uuid.UUID, until time.Time) (bool, error) {
	c, err := s.d.Repo.Lock(ctx, id)
	if err != nil {
		return false, err
	}
	if !c.Status.Active() {
		return false, domain.ErrConversationResolved
	}
	now := s.d.Clock.Now()
	if !until.After(now) {
		return false, domain.ErrInvalidSnooze
	}
	if c.Status == domain.StatusSnoozed && c.SnoozedUntil != nil && c.SnoozedUntil.Equal(until) {
		return false, nil
	}
	if c, err = s.leaveFlow(ctx, a, c, domain.FlowClosed); err != nil {
		return false, err
	}
	if c, err = s.d.Repo.Snooze(ctx, id, &until, now); err != nil {
		return false, err
	}
	if err := s.d.Repo.InsertEvent(ctx, a.stamp(domain.Event{ID: s.d.IDs.New(), ConversationID: id, Kind: domain.EventSnoozed, CreatedAt: now})); err != nil {
		return false, err
	}
	return true, s.announce(ctx, NoticeConversationUpdated, c, nil)
}

// WakeSnoozed opens again, company by company, the snoozed conversations whose time came,
// at most limit per company each run (spec 0031 §5.3). It is a periodic job.
func (s *Service) WakeSnoozed(ctx context.Context, limit int) (int, error) {
	g, ok := s.d.Tx.(TxGlobal)
	if !ok {
		return 0, errors.New("conversations: the transaction runner cannot run without a company")
	}
	now := s.d.Clock.Now()
	var tenants []uuid.UUID
	err := g.WithoutTenant(ctx, "conversations: list companies to wake snoozed conversations", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantsToWake(ctx)
		return err
	})
	if err != nil {
		return 0, err
	}
	total := 0
	for _, t := range tenants {
		tctx := ctxTenant(ctx, Actor{TenantID: t})
		err := s.d.Tx.WithTenant(tctx, func(ctx context.Context) error {
			ids, err := s.d.Repo.DueSnoozed(ctx, now, limit)
			if err != nil {
				return err
			}
			for _, id := range ids {
				c, err := s.d.Repo.Lock(ctx, id)
				if err != nil {
					return err
				}
				if c.Status != domain.StatusSnoozed || c.SnoozedUntil == nil || c.SnoozedUntil.After(now) {
					continue // a message opened it meanwhile
				}
				if c, err = s.d.Repo.SetStatus(ctx, id, domain.StatusOpen, 0, true, now); err != nil {
					return err
				}
				if err := s.event(ctx, id, domain.EventReopened, domain.ActorSystem, nil, now); err != nil {
					return err
				}
				if c.AssigneeID == nil {
					if err := s.trigger(ctx, c.InboxID, nil); err != nil {
						return err
					}
				}
				if err := s.announce(ctx, NoticeConversationUpdated, c, nil); err != nil {
					return err
				}
				total++
			}
			return nil
		})
		if err != nil {
			return total, err
		}
	}
	return total, nil
}
