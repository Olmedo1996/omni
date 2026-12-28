package app

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

var (
	assistantReplies, _  = meter.Int64Counter("omni.ai.assistant.replies", metric.WithDescription("Replies of the AI assistant to customers, by result."))
	assistantActions, _  = meter.Int64Counter("omni.ai.assistant.actions", metric.WithDescription("Actions of the AI assistant in conversations, by kind and outcome."))
	assistantHandoffs, _ = meter.Int64Counter("omni.ai.assistant.handoffs", metric.WithDescription("Conversations the AI assistant handed to people, by reason."))
)

// Why the assistant hands a conversation over (spec 0048), as the timeline records it.
const (
	ReasonNoAnswer      = "no_answer"
	ReasonAskedHuman    = "asked_human"
	ReasonReplyLimit    = "reply_limit"
	ReasonUnavailable   = "ai_unavailable"
	ReasonWindowClosed  = "window_closed"
	ReasonNoText        = "no_text"
	ReasonTeam          = "team"
	assistantTestFeat   = domain.FeatureAssistant
	assistantAnswerToks = 600
)

// AttendedState is what the assistant reads of a conversation it may attend.
type AttendedState struct {
	Active           bool
	Replies          int
	AnsweredSeq      int64
	LastIncomingSeq  int64
	LastIncomingText bool
}

// Attended is what the assistant needs of the conversations module.
type Attended interface {
	// State reads the conversation in the transaction of ctx.
	State(ctx context.Context, conversation uuid.UUID) (AttendedState, error)
	// Reply sends the reply as the assistant named name, to the messages after fromSeq and
	// up to seq; ErrNotAttended when it no longer may, ErrWindowClosed when the channel takes
	// no free text now.
	Reply(ctx context.Context, name string, conversation uuid.UUID, fromSeq, seq int64, text, clientID string) error
	// Handoff gives the conversation to the people, with message first when set.
	Handoff(ctx context.Context, name string, conversation uuid.UUID, reason, message, clientID string) error
	// Spec 0064. Act takes the permitted actions with the reply to the messages after fromSeq
	// and records the refused ones (ErrNotAttended as for Reply); HandoffTo hands over with a
	// note for the team and, for reason team, the team; Resolve says message and resolves.
	Act(ctx context.Context, name string, conversation uuid.UUID, fromSeq int64, ok []domain.Permitted, refused []domain.ActionRequest) error
	HandoffTo(ctx context.Context, name string, conversation uuid.UUID, reason, message, note string, team uuid.UUID, clientID string) error
	Resolve(ctx context.Context, name string, conversation uuid.UUID, fromSeq, seq int64, message, clientID string) error
	// Spec 0064 §4.3. Ask sends a question with choices as the reply (ErrNotAttended as for
	// Reply); Record puts what came of the external actions on the timeline while it attends.
	Ask(ctx context.Context, name string, conversation uuid.UUID, fromSeq, seq int64, text string, choices []string, clientID string) error
	Record(ctx context.Context, name string, conversation uuid.UUID, records []ActionRecord) error
}

// Teams names the teams the assistant may hand over to (spec 0064), in the transaction of ctx.
type Teams interface {
	NamesOf(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

// Errors of Attended.Reply.
var (
	ErrNotAttended  = errors.New("ai: the assistant does not attend the conversation")
	ErrWindowClosed = errors.New("ai: the reply window is closed")
)

// AssistantJobs enqueues the assistant's reply to the contact's messages up to seq, in the
// transaction of ctx.
type AssistantJobs interface {
	EnqueueAssistantReply(ctx context.Context, tenant, conversation uuid.UUID, seq int64) error
}

// UseTeams connects the teams module (spec 0064).
func (s *Service) UseTeams(t Teams) { s.d.Teams = t }

// UseAssistant connects the conversations module and the jobs, wired after this module.
func (s *Service) UseAssistant(a Attended, j AssistantJobs) {
	s.d.Attended, s.d.AssistantJobs = a, j
}

// GetAssistant reads the company's assistant for its settings.
func (s *Service) GetAssistant(ctx context.Context) (domain.Assistant, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Assistant{}, err
	}
	var out domain.Assistant
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, a.TenantID), func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.Assistant(ctx, a.TenantID)
		return err
	})
	return out, err
}

// SaveAssistant stores the company's assistant. version is the one read (0 the first time).
func (s *Service) SaveAssistant(ctx context.Context, in domain.Assistant, version int32) (domain.Assistant, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Assistant{}, err
	}
	in.Name, in.HandoffMessage = strings.TrimSpace(in.Name), strings.TrimSpace(in.HandoffMessage)
	in.Guidelines, in.Guardrails = strings.TrimSpace(in.Guidelines), strings.TrimSpace(in.Guardrails)
	in.MemoryAvoid = strings.TrimSpace(in.MemoryAvoid)
	in.Actions = in.Actions.Normalize()
	if err := in.Validate(); err != nil {
		return domain.Assistant{}, err
	}
	var out domain.Assistant
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, a.TenantID), func(ctx context.Context) error {
		// Every team it may hand over to is a team of the company (spec 0064).
		if len(in.Actions.Teams.Allowed) > 0 && s.d.Teams != nil {
			ids := make([]uuid.UUID, len(in.Actions.Teams.Allowed))
			for i, t := range in.Actions.Teams.Allowed {
				ids[i] = t.TeamID
			}
			names, err := s.d.Teams.NamesOf(ctx, ids)
			if err != nil {
				return err
			}
			if len(names) != len(ids) {
				return &domain.ValidationError{Fields: []domain.FieldError{{Field: "actions.teams", Code: "not_found"}}}
			}
		}
		if in.ModelID != nil {
			m, err := s.d.Repo.GetModel(ctx, *in.ModelID)
			if errors.Is(err, domain.ErrNotFound) {
				return &domain.ValidationError{Fields: []domain.FieldError{{Field: "model_id", Code: "not_found"}}}
			}
			if err != nil {
				return err
			}
			if m.Purpose != domain.PurposeChat {
				return domain.ErrModelPurpose
			}
		}
		before, err := s.d.Repo.Assistant(ctx, a.TenantID)
		if err != nil {
			return err
		}
		if out, err = s.d.Repo.SaveAssistant(ctx, a.TenantID, in, version, a.UserID, s.d.Clock.Now()); err != nil {
			return err
		}
		if ch := audit.DiffValues(before, out, []string{"version", "updated_at", "updated_by"}); len(ch) > 0 {
			return audit.Record(ctx, audit.Event{Action: "ai.assistant_changed", TargetType: audit.TargetCompany, TargetID: a.TenantID, TargetLabel: out.Name, Changes: ch})
		}
		return nil
	})
	if err != nil {
		return domain.Assistant{}, err
	}
	s.audit(ctx, a, "ai.assistant_saved", slog.Bool("enabled", out.Enabled), slog.Int("max_replies", out.MaxReplies), slog.String("memory_source", out.MemorySource))
	return out, nil
}

// Ready is the assistant's name, or why it cannot attend a conversation now, in the
// transaction of ctx (a rule's job of the company).
func (s *Service) Ready(ctx context.Context) (string, string, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return "", "", ptenancy.ErrNoTenant
	}
	if s.d.Attended == nil || s.d.AssistantJobs == nil {
		return "", "ai_not_configured", nil
	}
	a, err := s.d.Repo.Assistant(ctx, tenant)
	if err != nil {
		return "", "", err
	}
	st, err := s.d.Repo.Settings(ctx, tenant)
	if err != nil {
		return "", "", err
	}
	switch {
	case !a.Configured:
		return "", "ai_not_configured", nil
	case !a.Enabled || !st.Enabled:
		return "", "ai_disabled", nil
	}
	return a.Name, "", nil
}

// Queue enqueues the reply to the contact's messages up to seq, in the transaction of ctx.
func (s *Service) Queue(ctx context.Context, conversation uuid.UUID, seq int64) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	if s.d.AssistantJobs == nil {
		return nil
	}
	return s.d.AssistantJobs.EnqueueAssistantReply(ctx, tenant, conversation, seq)
}

// AssistantTurn is the work of the reply job (spec 0048): it answers the contact's messages
// the assistant has not answered yet, or hands the conversation to the people. It runs with
// the company of ctx; the provider is called outside any transaction.
func (s *Service) AssistantTurn(ctx context.Context, tenant, conversation uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenant {
		return domain.ErrJobTenantMismatch
	}
	if s.d.Attended == nil {
		return nil
	}
	// Two jobs may answer at once (the contact wrote while one waited on the provider); the
	// one that loses reads the conversation again and answers what is still unanswered.
	for range assistantTurns {
		again, err := s.assistantTurn(ctx, tenant, conversation)
		if err != nil || !again {
			return err
		}
	}
	return nil
}

// assistantTurns is how many times a job answers again when another reply came first.
const assistantTurns = 3

func (s *Service) assistantTurn(ctx context.Context, tenant, conversation uuid.UUID) (bool, error) {
	var (
		st      AttendedState
		a       domain.Assistant
		p       plan
		t       domain.Transcript
		profile domain.Profile
		teams   map[uuid.UUID]string
		reason  string
		wait    bool
		ident   domain.Identity
		pending *domain.Confirmation
	)
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		if st, err = s.d.Attended.State(ctx, conversation); err != nil || !st.Active || st.LastIncomingSeq <= st.AnsweredSeq {
			return err
		}
		if a, err = s.d.Repo.Assistant(ctx, tenant); err != nil {
			return err
		}
		switch {
		case !a.Configured || !a.Enabled:
			reason = ReasonUnavailable
			return nil
		case st.Replies >= a.MaxReplies:
			reason = ReasonReplyLimit
			return nil
		}
		// A voice note or a picture (spec 0054): the assistant answers what the AI read from
		// it, waiting a moment for a reading under way; anything else goes to the people.
		if !st.LastIncomingText {
			if t, err = s.transcript(ctx, conversation, domain.MaxContextMessages*2); err != nil {
				return err
			}
			switch s.lastFileState(ctx, tenant, conversation, t) {
			case fileRead:
			case fileReading:
				wait = true
				return nil
			default:
				reason = ReasonNoText
				return nil
			}
		}
		c := call{Feature: domain.FeatureAssistant, TenantID: tenant, ConversationID: &conversation, Model: a.ModelID}
		p, err = s.prepare(ctx, c, nil)
		if errors.Is(err, domain.ErrDisabled) || errors.Is(err, domain.ErrNotConfigured) || errors.Is(err, domain.ErrBudgetReached) {
			reason = ReasonUnavailable
			return nil
		}
		if err != nil {
			return err
		}
		if t, err = s.transcript(ctx, conversation, domain.MaxContextMessages*2); err != nil {
			return err
		}
		if profile, err = s.profile(ctx, tenant, conversation); err != nil {
			return err
		}
		if teams, err = s.teamNames(ctx, a.Actions); err != nil {
			return err
		}
		// Spec 0064 §4.3: the external actions this channel can use, and a question that
		// waits for the customer's yes.
		if s.d.External == nil {
			return nil
		}
		if s.d.Identities != nil {
			if ident, err = s.d.Identities.Identity(ctx, conversation); err != nil {
				return err
			}
		}
		if a.External, err = s.offered(ctx, tenant, ident); err != nil {
			return err
		}
		conf, err := s.d.External.PendingConfirmation(ctx, tenant, conversation)
		switch {
		case err == nil:
			pending = &conf
		case !errors.Is(err, domain.ErrNotFound):
			return err
		}
		return nil
	})
	if err == nil && wait {
		return false, domain.ErrAssistantWait
	}
	if err != nil || !st.Active || st.LastIncomingSeq <= st.AnsweredSeq {
		return false, err
	}
	if a.Name == "" {
		a = domain.DefaultAssistant()
	}
	seq := strconv.FormatInt(st.LastIncomingSeq, 10)
	if reason != "" {
		return false, s.handoff(ctx, a, conversation, reason, seq)
	}
	key := "assistant:" + conversation.String() + ":" + seq
	// The customer's answer to a question for their yes comes first (spec 0064 §4.3).
	var ext externalTurn
	if pending != nil {
		if ext, err = s.confirmPending(ctx, tenant, conversation, *pending, a.External, ident, t); err != nil {
			return false, err
		}
	}
	sources, snippets := s.retrieve(ctx, domain.CustomerQuestion(t), key)
	a.Actions = withTeams(a.Actions, teams)
	msgs := domain.AssistantMessagesWith(a, profile, t, snippets, func(id uuid.UUID) string { return teams[id] })
	c := call{Feature: domain.FeatureAssistant, TenantID: tenant, ConversationID: &conversation, IdempotencyKey: key}
	ask := func(msgs []domain.Message, key string) (domain.Decision, error) {
		c.IdempotencyKey = key
		ans, err := s.run(ctx, c, p, chatText(msgs), func(ctx context.Context, tg Target) (Answer, error) {
			return s.d.LLM.Chat(ctx, tg, msgs, assistantAnswerToks)
		})
		if err != nil {
			return domain.Decision{}, err
		}
		return domain.ParseDecision(ans.Text), nil
	}
	var d domain.Decision
	if len(ext.results) > 0 {
		d, err = ask(domain.WithResults(msgs, ext.results), key+":results")
	} else {
		d, err = ask(msgs, key)
		if err == nil && len(d.Calls) > 0 {
			if ext, err = s.runCalls(ctx, a, tenant, conversation, st, d.Calls, ident); err == nil {
				switch {
				case ext.retry:
					return true, nil
				case ext.closed:
					return false, s.handoff(ctx, a, conversation, ReasonWindowClosed, seq)
				case ext.asked:
					s.record(ctx, a, conversation, ext.records)
					return false, nil
				case ext.failures >= domain.MaxExternalFailures:
					s.record(ctx, a, conversation, ext.records)
					return false, s.handoff(ctx, a, conversation, domain.ReasonActionFailed, seq)
				}
				d, err = ask(domain.WithResults(msgs, ext.results), key+":results")
			}
		}
	}
	var pe *domain.ProviderError
	if errors.As(err, &pe) {
		s.record(ctx, a, conversation, ext.records)
		return false, s.handoff(ctx, a, conversation, ReasonUnavailable, seq)
	}
	if err != nil {
		return false, err
	}
	s.record(ctx, a, conversation, ext.records)
	if len(d.Calls) > 0 {
		// It asked again after the results: what it could not settle goes to the people.
		d = domain.Decision{Handoff: true, Reason: ReasonNoAnswer}
	}
	if d.Resolve {
		if !a.Actions.Resolve.Enabled {
			return false, s.handoff(ctx, a, conversation, ReasonNoAnswer, seq)
		}
		err := s.d.Attended.Resolve(ctx, a.Name, conversation, st.AnsweredSeq, st.LastIncomingSeq, a.Actions.Resolve.Message, "assistant:"+seq)
		if errors.Is(err, ErrNotAttended) {
			return true, nil
		}
		return false, err
	}
	if d.Handoff {
		return false, s.handoffWith(ctx, a, conversation, d, seq)
	}
	text := domain.FilterLinks(d.Text, snippets)
	if text == "" {
		return false, s.handoff(ctx, a, conversation, ReasonNoAnswer, seq)
	}
	if len(d.Actions) > 0 {
		err := s.act(ctx, a, conversation, st.AnsweredSeq, d.Actions)
		if errors.Is(err, ErrNotAttended) {
			return true, nil
		}
		if err != nil {
			return false, err
		}
	}
	err = s.d.Attended.Reply(ctx, a.Name, conversation, st.AnsweredSeq, st.LastIncomingSeq, text, "assistant:"+seq)
	switch {
	case errors.Is(err, ErrNotAttended):
		return true, nil // a person took it (the next turn ends), or another job answered first
	case errors.Is(err, ErrWindowClosed):
		return false, s.handoff(ctx, a, conversation, ReasonWindowClosed, seq)
	case err != nil:
		return false, err
	}
	assistantReplies.Add(ctx, 1, metric.WithAttributes(attribute.Int("sources", len(sources))))
	return false, nil
}

// record puts what came of the external actions on the timeline; a failure to record is
// logged, as the reply matters more.
func (s *Service) record(ctx context.Context, a domain.Assistant, conversation uuid.UUID, records []ActionRecord) {
	if len(records) == 0 {
		return
	}
	if err := s.d.Attended.Record(ctx, a.Name, conversation, records); err != nil && !errors.Is(err, ErrNotAttended) {
		s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "ai assistant: record actions failed", slog.String("conversation_id", conversation.String()), slog.String("error", err.Error()))
	}
}

// teamNames reads the names of the teams the assistant may hand over to, in the transaction
// of ctx; nil when the action is off.
func (s *Service) teamNames(ctx context.Context, acts domain.Actions) (map[uuid.UUID]string, error) {
	if !acts.Teams.Enabled || s.d.Teams == nil {
		return nil, nil
	}
	ids := make([]uuid.UUID, len(acts.Teams.Allowed))
	for i, t := range acts.Teams.Allowed {
		ids[i] = t.TeamID
	}
	return s.d.Teams.NamesOf(ctx, ids)
}

// withTeams keeps the teams that still exist; with none left, the action is off.
func withTeams(acts domain.Actions, names map[uuid.UUID]string) domain.Actions {
	if !acts.Teams.Enabled {
		return acts
	}
	kept := make([]domain.TeamChoice, 0, len(acts.Teams.Allowed))
	for _, t := range acts.Teams.Allowed {
		if _, ok := names[t.TeamID]; ok {
			kept = append(kept, t)
		}
	}
	acts.Teams.Allowed = kept
	acts.Teams.Enabled = len(kept) > 0
	return acts
}

// handoffWith hands over as the decision says: to the team it chose when that is allowed,
// with its note for the team unless the company turned the note off (spec 0064).
func (s *Service) handoffWith(ctx context.Context, a domain.Assistant, conversation uuid.UUID, d domain.Decision, seq string) error {
	reason, team := d.Reason, uuid.Nil
	if reason == domain.HandoffTeam {
		reason = ReasonNoAnswer
		if a.Actions.Teams.Enabled && d.Team >= 1 && d.Team <= len(a.Actions.Teams.Allowed) {
			reason, team = ReasonTeam, a.Actions.Teams.Allowed[d.Team-1].TeamID
		}
	}
	note := ""
	if !a.Actions.HandoffNote.Off {
		note = d.Note
	}
	if note == "" && team == uuid.Nil {
		return s.handoff(ctx, a, conversation, reason, seq)
	}
	if err := s.d.Attended.HandoffTo(ctx, a.Name, conversation, reason, a.HandoffMessage, note, team, "assistant-handoff:"+seq); err != nil {
		return err
	}
	assistantHandoffs.Add(ctx, 1, metric.WithAttributes(attribute.String("reason", reason)))
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "ai assistant handoff", slog.String("conversation_id", conversation.String()), slog.String("reason", reason))
	return nil
}

// act takes the actions the model asked for with its reply, checked against the settings:
// contact details first (only the empty ones are filled), then the conversation's.
func (s *Service) act(ctx context.Context, a domain.Assistant, conversation uuid.UUID, fromSeq int64, asked []domain.ActionRequest) error {
	ok, refused := domain.Permit(a.Actions, asked)
	conv := make([]domain.Permitted, 0, len(ok))
	for _, p := range ok {
		if p.Kind != domain.ActionContact {
			conv = append(conv, p)
			continue
		}
		filled := false
		err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
			if s.d.Profiles == nil {
				return nil
			}
			contact, err := s.d.Profiles.ContactOf(ctx, conversation)
			if err != nil {
				return err
			}
			filled, err = s.d.Profiles.FillContact(ctx, contact, p.Field, p.Text())
			return err
		})
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if !filled {
			refused = append(refused, p.ActionRequest)
		}
	}
	for _, p := range conv {
		assistantActions.Add(ctx, 1, metric.WithAttributes(attribute.String("kind", p.Kind), attribute.String("outcome", "done")))
	}
	for _, r := range refused {
		assistantActions.Add(ctx, 1, metric.WithAttributes(attribute.String("kind", r.Kind), attribute.String("outcome", "refused")))
	}
	return s.d.Attended.Act(ctx, a.Name, conversation, fromSeq, conv, refused)
}

func (s *Service) handoff(ctx context.Context, a domain.Assistant, conversation uuid.UUID, reason, seq string) error {
	if err := s.d.Attended.Handoff(ctx, a.Name, conversation, reason, a.HandoffMessage, "assistant-handoff:"+seq); err != nil {
		return err
	}
	assistantHandoffs.Add(ctx, 1, metric.WithAttributes(attribute.String("reason", reason)))
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "ai assistant handoff", slog.String("conversation_id", conversation.String()), slog.String("reason", reason))
	return nil
}

// AssistantTest is one turn of the test chat of the settings.
type AssistantTest struct {
	Decision domain.Decision
	Sources  []Source
	CostE8   int64
	// Actions are what it would do besides answering (spec 0064); nothing changes.
	Actions []TestAction
}

// TestAction is an action of the test chat: simulated, or refused by the settings.
type TestAction struct {
	Kind, Name, Outcome string
	// Result is what the AI read of an external action that was called (spec 0064 §4.3).
	Result string
}

// TestAssistant answers the test chat with the settings as given, without saving them; it
// counts as usage of the assistant, within the budget. memories are what the AI would
// remember of the customer (spec 0064).
func (s *Service) TestAssistant(ctx context.Context, in domain.Assistant, turns []domain.TestTurn, memories []string, requestID string) (AssistantTest, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return AssistantTest{}, err
	}
	def := domain.DefaultAssistant()
	if in.Name = strings.TrimSpace(in.Name); in.Name == "" {
		in.Name = def.Name
	}
	if in.HandoffMessage = strings.TrimSpace(in.HandoffMessage); in.HandoffMessage == "" {
		in.HandoffMessage = def.HandoffMessage
	}
	if in.MaxReplies == 0 {
		in.MaxReplies = def.MaxReplies
	}
	if in.MemorySource == "" {
		in.MemorySource = domain.MemoryNone
	}
	if err := in.Validate(); err != nil {
		return AssistantTest{}, err
	}
	profile, err := domain.TestProfile(memories)
	if err != nil {
		return AssistantTest{}, err
	}
	t, err := domain.TestTranscript(turns)
	if err != nil {
		return AssistantTest{}, err
	}
	key := s.requestKey(assistantTestFeat, a.UserID, requestID)
	c := call{Feature: domain.FeatureAssistant, TenantID: a.TenantID, UserID: &a.UserID, IdempotencyKey: key, Model: in.ModelID}
	var (
		p        plan
		teams    map[uuid.UUID]string
		external []domain.ExternalAction
	)
	if err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, a.TenantID), func(ctx context.Context) error {
		var err error
		if p, err = s.prepare(ctx, c, nil); err != nil {
			return err
		}
		if teams, err = s.teamNames(ctx, in.Actions); err != nil {
			return err
		}
		// Like saving: a team that is not of the company is an invalid field.
		if in.Actions.Teams.Enabled && len(teams) != len(in.Actions.Teams.Allowed) {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "actions.teams", Code: "not_found"}}}
		}
		// The test chat has no channel: an action that needs the customer's identity is left out.
		external, err = s.offered(ctx, a.TenantID, domain.Identity{})
		return err
	}); err != nil {
		return AssistantTest{}, err
	}
	in.Actions = withTeams(in.Actions, teams)
	in.External = external
	sources, snippets := s.retrieve(ptenancy.WithTenantID(ctx, a.TenantID), domain.CustomerQuestion(t), key)
	msgs := domain.AssistantMessagesWith(in, profile, t, snippets, func(id uuid.UUID) string { return teams[id] })
	ans, err := s.run(ctx, c, p, chatText(msgs), func(ctx context.Context, tg Target) (Answer, error) {
		return s.d.LLM.Chat(ctx, tg, msgs, assistantAnswerToks)
	})
	if err != nil {
		return AssistantTest{}, err
	}
	cost := domain.CostE8(estimatedIn(ans, msgs), estimatedOut(ans), p.model.InputPriceMicros, p.model.OutputPriceMicros)
	d := domain.ParseDecision(ans.Text)
	var acts []TestAction
	// Spec 0064 §4.3: the reads are called for real, a change is only simulated.
	if len(d.Calls) > 0 {
		var results []domain.ExternalResult
		results, acts, d = s.testCalls(ctx, a.TenantID, in, d)
		if len(results) > 0 {
			msgs2 := domain.WithResults(msgs, results)
			c.IdempotencyKey = key + ":results"
			ans2, err := s.run(ctx, c, p, chatText(msgs2), func(ctx context.Context, tg Target) (Answer, error) {
				return s.d.LLM.Chat(ctx, tg, msgs2, assistantAnswerToks)
			})
			if err != nil {
				return AssistantTest{}, err
			}
			cost += domain.CostE8(estimatedIn(ans2, msgs2), estimatedOut(ans2), p.model.InputPriceMicros, p.model.OutputPriceMicros)
			if d = domain.ParseDecision(ans2.Text); len(d.Calls) > 0 {
				d = domain.Decision{Handoff: true, Reason: ReasonNoAnswer}
			}
		}
	}
	switch {
	case d.Resolve && in.Actions.Resolve.Enabled:
		d = domain.Decision{Text: in.Actions.Resolve.Message}
		acts = append(acts, TestAction{Kind: "resolve", Outcome: "simulated"})
	case d.Resolve:
		d = domain.Decision{Handoff: true, Reason: ReasonNoAnswer}
	case d.Handoff:
		if d.Reason == domain.HandoffTeam {
			if in.Actions.Teams.Enabled && d.Team >= 1 && d.Team <= len(in.Actions.Teams.Allowed) {
				acts = append(acts, TestAction{Kind: "team", Name: teams[in.Actions.Teams.Allowed[d.Team-1].TeamID], Outcome: "simulated"})
			} else {
				d.Reason = ReasonNoAnswer
			}
		}
		if d.Note != "" && !in.Actions.HandoffNote.Off {
			acts = append(acts, TestAction{Kind: "note", Name: d.Note, Outcome: "simulated"})
		}
	default:
		d.Text = domain.FilterLinks(d.Text, snippets)
		if d.Text == "" {
			d = domain.Decision{Handoff: true, Reason: ReasonNoAnswer}
			break
		}
		ok, refused := domain.Permit(in.Actions, d.Actions)
		for _, p := range ok {
			acts = append(acts, TestAction{Kind: p.Kind, Name: p.Name(), Outcome: "simulated"})
		}
		for _, r := range refused {
			kind := r.Kind
			switch kind {
			case domain.ActionLabel, domain.ActionPriority, domain.ActionContact, domain.ActionAttribute:
			default:
				kind = domain.ActionLabel // an unknown kind shows as refused under the nearest one
			}
			acts = append(acts, TestAction{Kind: kind, Name: r.Name(), Outcome: "refused"})
		}
	}
	if len(acts) > 8 {
		acts = acts[:8]
	}
	return AssistantTest{Decision: d, Actions: acts, Sources: refs(sources), CostE8: cost}, nil
}

// testCalls runs the calls of the test chat: reads for real, at most 3; a change is simulated
// and its question becomes the reply. A decision is returned when the turn ends here.
func (s *Service) testCalls(ctx context.Context, tenant uuid.UUID, in domain.Assistant, d domain.Decision) ([]domain.ExternalResult, []TestAction, domain.Decision) {
	var (
		results []domain.ExternalResult
		acts    []TestAction
	)
	for _, c := range d.Calls {
		if c.Action < 1 || c.Action > len(in.External) || !in.External[c.Action-1].Changes() {
			continue
		}
		act := in.External[c.Action-1]
		q := strings.TrimSpace(c.Confirm)
		if q == "" {
			q = "¿Confirmas que use «" + act.Name + "»?"
		}
		if _, err := act.CheckInput(c.Input); err != nil {
			acts = append(acts, TestAction{Kind: domain.ActionExternal, Name: act.Name, Outcome: domain.OutcomeFailed})
			return []domain.ExternalResult{{Name: act.Name, Failed: true}}, acts, d
		}
		acts = append(acts, TestAction{Kind: domain.ActionExternal, Name: act.Name, Outcome: domain.OutcomeSimulated, Result: q})
		return nil, acts, domain.Decision{Text: q + " (" + strings.Join(domain.ConfirmChoices, " / ") + ")"}
	}
	tctx := ptenancy.WithTenantID(ctx, tenant)
	for i, c := range d.Calls {
		if i >= domain.MaxExternalCallsTurn || c.Action < 1 || c.Action > len(in.External) {
			continue
		}
		act := in.External[c.Action-1]
		input, err := act.CheckInput(c.Input)
		var sealed domain.ExternalSealed
		if err == nil {
			err = s.d.Tx.WithTenant(tctx, func(ctx context.Context) error {
				_, sealed, err = s.d.External.GetExternal(ctx, tenant, act.ID)
				return err
			})
		}
		ok, text := false, ""
		if err == nil {
			_, text, ok = s.callExternal(tctx, tenant, act, sealed, input, domain.Identity{}, "test:"+s.d.IDs.New().String())
		}
		if !ok {
			results = append(results, domain.ExternalResult{Name: act.Name, Failed: true})
			acts = append(acts, TestAction{Kind: domain.ActionExternal, Name: act.Name, Outcome: domain.OutcomeFailed})
			continue
		}
		results = append(results, domain.ExternalResult{Name: act.Name, Text: text})
		acts = append(acts, TestAction{Kind: domain.ActionExternal, Name: act.Name, Outcome: domain.OutcomeDone, Result: text})
	}
	return results, acts, d
}

func estimatedIn(ans Answer, msgs []domain.Message) int {
	if ans.Reported {
		return ans.InputTokens
	}
	return domain.EstimateTokens(chatText(msgs))
}

func estimatedOut(ans Answer) int {
	if ans.Reported {
		return ans.OutputTokens
	}
	return domain.EstimateTokens(ans.Text)
}

// What the assistant can do with the newest message of the customer when it has no text.
const (
	fileNone    = iota // nothing the AI could read: it goes to the people
	fileReading        // a reading is under way and the message is recent: wait
	fileRead           // the AI read it: answer that
)

// AssistantReadingWait is how long the assistant waits for the reading of a voice note or a
// picture before it hands the conversation to the people (spec 0054 §4.6).
const AssistantReadingWait = 60 * time.Second

// lastFileState says whether the newest line of the customer can be answered from what the
// AI read from its files, in the transaction of ctx.
func (s *Service) lastFileState(ctx context.Context, tenant, conversation uuid.UUID, t domain.Transcript) int {
	var last *domain.Line
	for i := len(t.Lines) - 1; i >= 0; i-- {
		if t.Lines[i].Author == "customer" {
			last = &t.Lines[i]
			break
		}
	}
	if last == nil || len(last.Files) == 0 {
		return fileNone
	}
	if strings.TrimSpace(last.Text) != "" {
		return fileRead
	}
	if s.d.Readings == nil || s.d.Clock.Now().Sub(last.At) > AssistantReadingWait {
		return fileNone
	}
	rs, err := s.d.Readings.ConversationReadings(ctx, tenant, conversation)
	if err != nil {
		return fileNone
	}
	for _, r := range rs {
		if (r.Status == domain.ReadingPending || r.Status == domain.ReadingRunning) && slices.Contains(last.Files, r.AttachmentID) {
			return fileReading
		}
	}
	return fileNone
}
