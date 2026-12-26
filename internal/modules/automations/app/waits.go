package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/automations/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// EventMessageStored is no event of a rule: a message to or from the contact, which arms the
// waits of rules (spec 0052). The conversations module sends it for every such message.
const EventMessageStored domain.Event = "message_stored"

// The writers of a message that arm a wait.
const (
	senderContact = "contact"
	senderUser    = "user"
)

// arm arms, in the transaction of the message, the waits its message starts or moves (spec
// 0052 §5): a message of the contact the no_team_reply rules, a message of a person the
// no_customer_reply ones.
func (s *Service) arm(ctx context.Context, t Trigger) error {
	var kind domain.Event
	switch t.SenderType {
	case senderContact:
		kind = domain.EventNoTeamReply
	case senderUser:
		kind = domain.EventNoCustomerReply
	default:
		return nil
	}
	// Most companies have no rule that waits: nothing more to read for their messages.
	work, err := s.d.Repo.HasWork(ctx, kind, false)
	if err != nil || !work {
		return err
	}
	eps, err := s.d.Conversations.Episodes(ctx, t.ConversationID)
	if err != nil {
		return err
	}
	seq := eps.Of(kind)
	if eps.Resolved || seq == 0 {
		return nil
	}
	rules, err := s.d.Repo.ActiveRules(ctx, kind)
	if err != nil {
		return err
	}
	now := s.now()
	for _, r := range rules {
		if r.WaitMinutes == nil {
			continue
		}
		w := domain.Wait{
			ID: s.d.IDs.New(), TenantID: t.TenantID, RuleID: r.ID, ConversationID: t.ConversationID, Kind: kind,
			EpisodeSeq: seq, DueAt: now.Add(time.Duration(*r.WaitMinutes) * time.Minute),
		}
		if err := s.d.Repo.ArmWait(ctx, w, now); err != nil {
			return err
		}
	}
	return nil
}

// FireWaits evaluates the rules of the due waits, company by company (spec 0052 §6). It is
// the periodic job: each wait is taken by one job only, and its rule claims (rule, wait) as
// any evaluation does, so a retry never acts twice.
func (s *Service) FireWaits(ctx context.Context) error {
	var tenants []uuid.UUID
	err := s.d.Tx.WithoutTenant(ctx, "automations: list companies with due waits", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantsWithDueWaits(ctx, s.now())
		return err
	})
	if err != nil {
		return err
	}
	var errs []error
	for _, t := range tenants {
		if err := s.fireWaits(ptenancy.WithTenantID(ctx, t), t); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Service) fireWaits(ctx context.Context, tenant uuid.UUID) error {
	var due []domain.Wait
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		due, err = s.d.Repo.ClaimDueWaits(ctx, s.now(), domain.WaitBatch)
		return err
	}); err != nil {
		return err
	}
	for _, w := range due {
		outcome, err := s.fireWait(ctx, tenant, w)
		if err != nil {
			// Left executing: never taken again, so it never acts twice (§6).
			waitsStranded.Add(ctx, 1)
			s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "automation wait failed",
				slog.String("wait_id", w.ID.String()), slog.String("error", err.Error()))
			continue
		}
		recordWait(ctx, outcome)
	}
	return nil
}

// fireWait decides one due wait and, when it still holds, evaluates its rule. outcome is
// executed or the reason it was skipped.
func (s *Service) fireWait(ctx context.Context, tenant uuid.UUID, w domain.Wait) (string, error) {
	var rule domain.Rule
	verdict := ""
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.d.Conversations.Lock(ctx, w.ConversationID); err != nil {
			return err
		}
		var err error
		if rule, err = s.d.Repo.GetRule(ctx, w.RuleID); err != nil {
			return err
		}
		eps, err := s.d.Conversations.Episodes(ctx, w.ConversationID)
		if err != nil {
			return err
		}
		verdict = domain.WaitVerdict(w, rule, eps, s.now())
		if verdict != "" {
			return s.d.Repo.FinishWait(ctx, w.ID, "skipped", verdict, s.now())
		}
		return nil
	})
	if errors.Is(err, domain.ErrNotFound) { // the rule or the conversation is gone, and the wait with it
		return "gone", nil
	}
	if err != nil || verdict != "" {
		return verdict, err
	}
	t := Trigger{TenantID: tenant, Event: w.Kind, ConversationID: w.ConversationID, EventID: domain.WaitID(w.ID)}
	if _, err := s.evaluateRule(ctx, t, rule); err != nil {
		return "", err
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		return s.d.Repo.FinishWait(ctx, w.ID, "executed", "", s.now())
	})
	return "executed", err
}

// discardWaits drops the armed waits of a rule that no longer waits the same way, in the
// transaction of ctx.
func (s *Service) discardWaits(ctx context.Context, before, after domain.Rule) error {
	if !before.Event.Waits() {
		return nil
	}
	same := after.Active && after.Event == before.Event && after.WaitMinutes != nil && before.WaitMinutes != nil &&
		*after.WaitMinutes == *before.WaitMinutes
	if same {
		return nil
	}
	return s.d.Repo.DiscardRuleWaits(ctx, before.ID, s.now())
}
