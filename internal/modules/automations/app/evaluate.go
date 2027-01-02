package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/automations/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Trigger queues the evaluation of an event, in the transaction of ctx (spec 0031 §4.2).
// The conversations module calls it for every change rules may react to.
func (s *Service) Trigger(ctx context.Context, t Trigger) error {
	if t.Event == EventMessageStored {
		return s.arm(ctx, t)
	}
	// The waiting events come only from a due wait (FireWaits), never from a change.
	if !t.Event.Valid() || t.Event.Waits() {
		return nil
	}
	// Most events of most companies have nothing to evaluate: no job for them.
	work, err := s.d.Repo.HasWork(ctx, t.Event, t.Event == domain.EventMessageReceived && t.OriginRule == nil)
	if err != nil || !work {
		return err
	}
	return s.d.Enqueuer.EnqueueEvaluate(ctx, t)
}

// Evaluate runs the automatic replies of the inbox and then the active rules of the event,
// in their order (spec 0031 §4). It is the job: a retry does nothing that was already done,
// because each rule claims (rule, event) in the transaction of its actions.
func (s *Service) Evaluate(ctx context.Context, t Trigger) error {
	// The company comes from the job's metadata (written by InsertTx), never from its args.
	if got, ok := ptenancy.TenantID(ctx); !ok || got != t.TenantID {
		return domain.ErrJobTenantMismatch
	}
	if t.Event == domain.EventMessageReceived && t.OriginRule == nil {
		if err := s.autoReply(ctx, t); err != nil {
			return err
		}
	}
	var rules []domain.Rule
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		rules, err = s.d.Repo.ActiveRules(ctx, t.Event)
		return err
	}); err != nil {
		return err
	}
	for _, r := range rules {
		stop, err := s.evaluateRule(ctx, t, r)
		if err != nil {
			return err
		}
		if stop {
			break
		}
	}
	return nil
}

// evaluateRule evaluates one rule for the event; stop is true when the rule acted and asks
// the next ones not to be evaluated (§5.5).
func (s *Service) evaluateRule(ctx context.Context, t Trigger, r domain.Rule) (stop bool, err error) {
	start := s.now()
	outcome := ""
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		// The conversation row first: two events of one conversation, or a retry, queue here
		// and each sees what the other did (§6).
		if err := s.d.Conversations.Lock(ctx, t.ConversationID); err != nil {
			return err
		}
		prev, err := s.d.Repo.RunOutcome(ctx, r.ID, t.EventID)
		if err != nil {
			return err
		}
		if prev != "" { // a retry: done already
			stop = prev == domain.OutcomeActed && r.StopAfterMatch
			return nil
		}
		rec := RunRecord{
			ID: s.d.IDs.New(), RuleID: r.ID, RuleName: r.Name, RuleVersion: r.Version, EventID: t.EventID, Event: t.Event,
			ConversationID: t.ConversationID, Depth: t.Depth, CreatedAt: s.now(),
		}
		if rec.Snapshot, err = domain.SnapshotOf(r); err != nil {
			return err
		}
		switch {
		case t.OriginRule != nil && *t.OriginRule == r.ID:
			rec.Outcome = domain.OutcomeSkippedLoop
		case t.Depth >= domain.MaxDepth:
			rec.Outcome = domain.OutcomeSkippedDepth
		}
		if rec.Outcome == "" {
			if err := s.decide(ctx, t, r, &rec); err != nil {
				return err
			}
		}
		ok, err := s.d.Repo.InsertRun(ctx, rec)
		if err != nil {
			return err
		}
		if !ok { // impossible under the row lock; never act twice
			return errors.New("automations: run already recorded")
		}
		outcome = rec.Outcome
		stop = rec.Outcome == domain.OutcomeActed && r.StopAfterMatch
		return nil
	})
	if err != nil {
		return false, err
	}
	if outcome != "" {
		recordEvaluated(ctx, t.Event, outcome, s.now().Sub(start))
		if outcome == domain.OutcomeSkippedDepth || outcome == domain.OutcomeSkippedLoop {
			loopCut.Add(ctx, 1)
		}
	}
	return stop, nil
}

// decide evaluates the conditions of r and, when they hold and the hourly limit allows it,
// applies its actions; rec gets the outcome and the result of each action.
func (s *Service) decide(ctx context.Context, t Trigger, r domain.Rule, rec *RunRecord) error {
	cf, err := s.d.Conversations.Facts(ctx, t.ConversationID, t.MessageID)
	if err != nil {
		return err
	}
	if t.MessageID == nil {
		cf.HasMessage, cf.MessageText, cf.MessageHasFiles = false, "", false
	}
	f, err := s.facts(ctx, cf, r)
	if err != nil {
		return err
	}
	f.SLATarget, f.DealStage = t.SLATarget, t.DealStageID
	if t.CSATRating > 0 {
		f.CSATRating = strconv.Itoa(t.CSATRating)
	}
	if !r.Conditions.Matches(f) {
		rec.Outcome = domain.OutcomeNoMatch
		return nil
	}
	n, err := s.d.Repo.ActedSince(ctx, r.ID, t.ConversationID, s.now().Add(-time.Hour))
	if err != nil {
		return err
	}
	if n >= domain.MaxRunsPerHour {
		rec.Outcome = domain.OutcomeSkippedRate
		return nil
	}
	details, err := s.act(ctx, t, r, cf, rec.ID)
	if err != nil {
		return err
	}
	rec.Outcome, rec.Details = domain.OutcomeActed, details
	return nil
}

// facts completes what the conditions of r read: the channel always, the contact and the
// business hours only when a condition uses them, and the references that are gone.
func (s *Service) facts(ctx context.Context, cf ConversationFacts, r domain.Rule) (domain.Facts, error) {
	f := domain.Facts{
		InboxID: cf.InboxID, Status: cf.Status, Priority: cf.Priority, Tags: cf.Tags, AssigneeID: cf.AssigneeID,
		TeamID: cf.TeamID, HasMessage: cf.HasMessage, MessageText: cf.MessageText, MessageHasFiles: cf.MessageHasFiles,
		ChosenOption:    cf.ChosenOption,
		FirstForContact: cf.FirstForContact,
		Tone:            cf.Tone, ToneUrgent: cf.ToneUrgent,
	}
	var err error
	if f.Channel, err = s.d.Directory.InboxChannel(ctx, cf.InboxID); err != nil {
		return domain.Facts{}, err
	}
	if r.Conditions.UsesContact() {
		if f.ContactName, f.ContactEmail, f.ContactPhone, err = s.d.Directory.Contact(ctx, cf.ContactID); err != nil {
			return domain.Facts{}, err
		}
	}
	if r.Conditions.UsesHours() {
		sched, loc, err := s.schedule(ctx, cf.InboxID)
		if err != nil {
			return domain.Facts{}, err
		}
		f.InsideHours = sched.Hours.Inside(s.now(), loc)
	}
	if refs := r.Conditions.Refs(); len(refs.Inboxes)+len(refs.Users)+len(refs.Teams) > 0 {
		if f.Missing, err = s.d.References.Missing(ctx, refs); err != nil {
			return domain.Facts{}, err
		}
	}
	return f, nil
}

// act renders the actions of r and applies them as the rule; a snooze until the next opening
// of an inbox that never opens is skipped here.
func (s *Service) act(ctx context.Context, t Trigger, r domain.Rule, cf ConversationFacts, run uuid.UUID) ([]domain.ActionResult, error) {
	results := make([]domain.ActionResult, len(r.Actions))
	steps := make([]Step, 0, len(r.Actions))
	index := make([]int, 0, len(r.Actions))
	var vals *Values
	for i, a := range r.Actions {
		results[i] = domain.ActionResult{Index: i, Type: a.Type}
		st := Step{Kind: stepKind(a)}
		switch a.Type {
		case domain.ActionSendMessage, domain.ActionAddNote:
			if vals == nil {
				v, err := s.values(ctx, cf, a.Body)
				if err != nil {
					return nil, err
				}
				vals = &v
			}
			st.Body = s.d.Texts.Render(a.Body, *vals)
			st.ClientMessageID = clientID(r.ID, t.EventID, i)
			st.Options = a.Options
		case domain.ActionAddTags, domain.ActionRemoveTags:
			st.Tags = a.Tags
		case domain.ActionSetPriority:
			st.Priority = a.Priority
		case domain.ActionSetTeam:
			if a.TeamID != nil {
				st.Team = *a.TeamID
			}
		case domain.ActionAssign:
			st.User = *a.UserID
		case domain.ActionApplySLA:
			res, err := s.applySLA(ctx, t, r, *a.PolicyID)
			if err != nil {
				return nil, err
			}
			results[i].Result, results[i].Reason = res.Result, res.Reason
			actionsApplied.Add(ctx, 1, metricAttrs(string(a.Type), res.Result))
			continue
		case domain.ActionAIClassify:
			// The AI is called by a job of its own after this transaction: a provider call
			// never runs inside one (spec 0040 §6).
			results[i].Result = domain.ResultQueued
			if s.d.Classifier == nil {
				results[i].Result, results[i].Reason = domain.ResultSkipped, domain.ReasonAINotConfigured
			} else if err := s.d.Enqueuer.EnqueueClassify(ctx, ClassifyJob{
				TenantID: t.TenantID, RunID: run, Index: i, ConversationID: t.ConversationID,
				RuleID: r.ID, RuleName: r.Name, Depth: t.Depth,
			}); err != nil {
				return nil, err
			}
			actionsApplied.Add(ctx, 1, metricAttrs(string(a.Type), results[i].Result))
			continue
		case domain.ActionSnooze:
			until, ok, err := s.snoozeUntil(ctx, a, cf.InboxID)
			if err != nil {
				return nil, err
			}
			if !ok {
				results[i].Result, results[i].Reason = domain.ResultSkipped, domain.ReasonNoOpeningScheduled
				continue
			}
			st.Until = until
		case domain.ActionStartFlow:
			st.Flow = *a.FlowID
		}
		steps = append(steps, st)
		index = append(index, i)
	}
	if len(steps) > 0 {
		out, err := s.d.Conversations.Apply(ctx, Run{RuleID: r.ID, RuleName: r.Name, Depth: t.Depth}, t.ConversationID, steps)
		if err != nil {
			return nil, err
		}
		for k, sr := range out {
			res := &results[index[k]]
			switch {
			case sr.Problem != "":
				res.Result, res.Reason = domain.ResultSkipped, sr.Problem
			case sr.Applied:
				res.Result = domain.ResultApplied
			default:
				res.Result = domain.ResultUnchanged
			}
			actionsApplied.Add(ctx, 1, metricAttrs(string(res.Type), res.Result))
		}
	}
	return results, nil
}

// applySLA applies a policy as the rule (spec 0034); it runs before the steps, so a resolve
// at the end of the rule closes the SLA it just applied.
func (s *Service) applySLA(ctx context.Context, t Trigger, r domain.Rule, policy uuid.UUID) (domain.ActionResult, error) {
	if s.d.SLA == nil {
		return domain.ActionResult{Result: domain.ResultSkipped, Reason: domain.ReasonInvalid}, nil
	}
	applied, problem, err := s.d.SLA.ApplyByRule(ctx, t.ConversationID, policy, r.ID, r.Name)
	switch {
	case err != nil:
		return domain.ActionResult{}, err
	case problem != "":
		return domain.ActionResult{Result: domain.ResultSkipped, Reason: problem}, nil
	case applied:
		return domain.ActionResult{Result: domain.ResultApplied}, nil
	}
	return domain.ActionResult{Result: domain.ResultUnchanged}, nil
}

func stepKind(a domain.Action) string {
	switch a.Type {
	case domain.ActionAssign:
		return StepAssignUser
	case domain.ActionUnassign:
		return StepAssignNobody
	}
	return string(a.Type) // the other names are the same
}

// snoozeUntil is the time a snooze action sets.
func (s *Service) snoozeUntil(ctx context.Context, a domain.Action, inbox uuid.UUID) (time.Time, bool, error) {
	if a.Until != domain.SnoozeNextOpening {
		return s.now().Add(time.Duration(a.Hours) * time.Hour), true, nil
	}
	sched, loc, err := s.schedule(ctx, inbox)
	if err != nil {
		return time.Time{}, false, err
	}
	next, ok := sched.Hours.NextOpening(s.now(), loc)
	if !ok || !next.After(s.now()) {
		return time.Time{}, false, nil
	}
	return next, true, nil
}

// values reads only what the text uses.
func (s *Service) values(ctx context.Context, cf ConversationFacts, text string) (Values, error) {
	v := Values{Number: strconv.FormatInt(cf.Number, 10)}
	used := map[string]bool{}
	for _, name := range s.d.Texts.UsedVariables(text) {
		used[name] = true
	}
	var err error
	if used["contact.name"] || used["contact.first_name"] || used["contact.last_name"] || used["contact.email"] || used["contact.phone"] {
		if v.ContactName, v.ContactEmail, v.ContactPhone, err = s.d.Directory.Contact(ctx, cf.ContactID); err != nil {
			return Values{}, err
		}
	}
	if (used["agent.name"] || used["agent.first_name"]) && cf.AssigneeID != nil {
		if v.AgentName, err = s.d.Directory.UserName(ctx, *cf.AssigneeID); err != nil {
			return Values{}, err
		}
	}
	if used["inbox.name"] {
		if v.InboxName, err = s.d.Directory.InboxName(ctx, cf.InboxID); err != nil {
			return Values{}, err
		}
	}
	return v, nil
}

// InboxHours returns the business hours of the inbox (Sunday first; empty is always open)
// and their time zone, in the transaction of ctx (spec 0069: the hours of its calls).
func (s *Service) InboxHours(ctx context.Context, inbox uuid.UUID) (domain.Schedule, *time.Location, error) {
	a, loc, err := s.schedule(ctx, inbox)
	if err != nil {
		return nil, nil, err
	}
	return a.Hours, loc, nil
}

// schedule returns the auto replies of the inbox and the time zone to read them in.
func (s *Service) schedule(ctx context.Context, inbox uuid.UUID) (domain.AutoReplies, *time.Location, error) {
	a, err := s.d.Repo.AutoReplies(ctx, inbox)
	if err != nil {
		return domain.AutoReplies{}, nil, err
	}
	zone := a.TimeZone
	if zone == "" {
		if zone, err = s.d.Tenants.TimeZone(ctx); err != nil {
			return domain.AutoReplies{}, nil, err
		}
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.UTC
	}
	return a, loc, nil
}

// clientID derives the client message id of a rule's message from the rule, the event and
// the action, so that a retry never sends twice.
func clientID(rule, event uuid.UUID, index int) string {
	h := sha256.Sum256([]byte(rule.String() + "/" + event.String() + "/" + strconv.Itoa(index)))
	return "auto-" + hex.EncodeToString(h[:16])
}

// Purge deletes, company by company, the history older than the retention (§8). It is the
// daily job.
func (s *Service) Purge(ctx context.Context) (int64, error) {
	var tenants []uuid.UUID
	err := s.d.Tx.WithoutTenant(ctx, "automations: list companies to purge runs", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	})
	if err != nil {
		return 0, err
	}
	before := s.now().Add(-domain.RunsKeptForDays * 24 * time.Hour)
	var total int64
	for _, t := range tenants {
		err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
			n, err := s.d.Repo.PurgeRuns(ctx, before)
			total += n
			if err != nil {
				return err
			}
			n, err = s.d.Repo.PurgeWaits(ctx, s.now().Add(-domain.WaitsKeptForDays*24*time.Hour))
			total += n
			return err
		})
		if err != nil {
			return total, err
		}
	}
	if total > 0 {
		s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "automation runs purged", slog.Int64("deleted", total))
	}
	return total, nil
}
