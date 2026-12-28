package app

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
)

// AssistantRefusal is an action the AI assistant asked for that its settings do not allow
// (spec 0064 §5.3): the timeline says so, with the kind and what it named.
type AssistantRefusal struct {
	Kind, Name string
}

// AssistantActions takes the steps the AI assistant decided with its reply to the contact's
// messages after fromSeq, as the assistant, while it still attends the conversation and
// nothing answered them meanwhile (ErrNotAttended otherwise). A step that cannot be taken here
// counts as refused, like one the settings do not allow, and the others still run: the reply
// goes out either way. Each refusal leaves an assistant_action event.
func (s *Service) AssistantActions(ctx context.Context, id uuid.UUID, fromSeq int64, steps []Step, refused []AssistantRefusal) ([]StepResult, error) {
	if _, ok := AssistantOf(ctx); !ok {
		return nil, domain.ErrForbidden
	}
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]StepResult, len(steps))
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if c.AssistantSince == nil || c.AssistantSeq != fromSeq {
			return domain.ErrNotAttended
		}
		for i, st := range steps {
			switch st.Kind {
			case StepAddTags, StepSetPriority, StepSetAttributes:
			default:
				return domain.ErrForbidden // the assistant takes only these steps here
			}
			applied, err := s.step(ctx, a, id, st)
			if reason := stepProblem(err); reason != "" || attributeProblem(err) {
				out[i] = StepResult{Problem: "refused"}
				refused = append(refused, AssistantRefusal{Kind: st.Kind, Name: stepName(st)})
				continue
			}
			if err != nil {
				return err
			}
			out[i] = StepResult{Applied: applied}
		}
		return s.refusals(ctx, a, id, refused)
	})
	return out, err
}

// refusals records what the assistant could not do, in the transaction of ctx.
func (s *Service) refusals(ctx context.Context, a Actor, id uuid.UUID, refused []AssistantRefusal) error {
	for _, r := range refused {
		fields := []string{clip(r.Kind, 32)}
		if n := clip(strings.TrimSpace(r.Name), 64); n != "" {
			fields = append(fields, n)
		}
		if err := s.d.Repo.InsertEvent(ctx, a.stamp(domain.Event{
			ID: s.d.IDs.New(), ConversationID: id, Kind: domain.EventAssistantAction,
			Reason: domain.AssistantActionRefused, Fields: fields, CreatedAt: s.d.Clock.Now(),
		})); err != nil {
			return err
		}
	}
	return nil
}

// attributeProblem: a value the attributes refuse, which the assistant cannot fix either.
func attributeProblem(err error) bool {
	var (
		invalid *customattrs.InvalidValueError
		unknown *customattrs.UnknownAttributeError
		many    *customattrs.TooManyChangesError
	)
	return errors.As(err, &invalid) || errors.As(err, &unknown) || errors.As(err, &many)
}

func stepName(st Step) string {
	switch st.Kind {
	case StepAddTags:
		return strings.Join(st.Tags, ", ")
	case StepSetPriority:
		return st.Priority
	case StepSetAttributes:
		for k := range st.Attributes.Set {
			return k
		}
	}
	return ""
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// AssistantHandoffTo is AssistantHandoff with a note for the team, written before the
// conversation opens, and, for reason team, the team that takes it (spec 0064). A team that
// no longer exists hands over without one.
func (s *Service) AssistantHandoffTo(ctx context.Context, id uuid.UUID, reason, message, note string, team uuid.UUID, clientID string) error {
	if _, ok := AssistantOf(ctx); !ok {
		return domain.ErrForbidden
	}
	if !domain.ValidAssistantReason(reason) {
		return domain.ErrInvalidMessage
	}
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if c.AssistantSince == nil {
			return nil
		}
		if strings.TrimSpace(note) != "" {
			if _, _, err := s.Send(ctx, id, SendInput{Kind: domain.KindNote, Body: note, ClientMessageID: clientID + ":note"}); err != nil && stepProblem(err) == "" {
				return err
			}
		}
		if team != uuid.Nil {
			_, err := s.step(ctx, a, id, Step{Kind: StepSetTeam, Team: team})
			if err != nil && stepProblem(err) == "" {
				return err
			}
		}
		if strings.TrimSpace(message) != "" && reason != domain.AssistantWindowClosed {
			_, _, err := s.Send(ctx, id, SendInput{Kind: domain.KindMessage, Body: message, ClientMessageID: clientID})
			if err != nil && stepProblem(err) == "" {
				return err
			}
		}
		if c, err = s.d.Repo.Get(ctx, id); err != nil {
			return err
		}
		c, err = s.endAssistant(ctx, a, c, domain.EventAssistantHandoff, reason)
		if err != nil {
			return err
		}
		return s.trigger(ctx, c.InboxID, nil)
	})
}

// AssistantResolve resolves a conversation the assistant attends, when the contact said the
// matter is settled (spec 0064), after sending message to the contact's messages up to seq.
// ErrNotAttended as for AssistantReply; a conversation that cannot be resolved (a required
// attribute is empty, spec 0053) is handed to the people instead.
func (s *Service) AssistantResolve(ctx context.Context, id uuid.UUID, fromSeq, seq int64, message, clientID string) error {
	if _, ok := AssistantOf(ctx); !ok {
		return domain.ErrForbidden
	}
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if c.AssistantSince == nil || c.AssistantSeq != fromSeq {
			return domain.ErrNotAttended
		}
		if strings.TrimSpace(message) != "" {
			if _, _, err := s.Send(ctx, id, SendInput{Kind: domain.KindMessage, Body: message, ClientMessageID: clientID}); err != nil && stepProblem(err) == "" {
				return err
			}
		}
		if _, err := s.d.Repo.AssistantReplied(ctx, id, seq, s.d.Clock.Now()); err != nil {
			return err
		}
		_, err = s.step(ctx, a, id, Step{Kind: StepResolve})
		if err == nil {
			return nil
		}
		var missing *customattrs.MissingError
		if stepProblem(err) == "" && !errors.As(err, &missing) {
			return err
		}
		if c, err = s.d.Repo.Get(ctx, id); err != nil {
			return err
		}
		if c.AssistantSince == nil {
			return nil
		}
		if c, err = s.endAssistant(ctx, a, c, domain.EventAssistantHandoff, domain.AssistantNoAnswer); err != nil {
			return err
		}
		return s.trigger(ctx, c.InboxID, nil)
	})
}

// AssistantOutcome is what came of an external action of the AI assistant (spec 0064 §4.3):
// done, confirmed, failed or unconfirmed.
type AssistantOutcome struct {
	Name, Outcome string
}

// AssistantRecord puts what came of the external actions on the timeline, as the assistant,
// while it attends the conversation (ErrNotAttended otherwise).
func (s *Service) AssistantRecord(ctx context.Context, id uuid.UUID, outcomes []AssistantOutcome) error {
	if _, ok := AssistantOf(ctx); !ok {
		return domain.ErrForbidden
	}
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if c.AssistantSince == nil {
			return domain.ErrNotAttended
		}
		for _, o := range outcomes {
			if !domain.ValidAssistantOutcome(o.Outcome) {
				return domain.ErrInvalidMessage
			}
			fields := []string{"external"}
			if n := clip(strings.TrimSpace(o.Name), 64); n != "" {
				fields = append(fields, n)
			}
			if err := s.d.Repo.InsertEvent(ctx, a.stamp(domain.Event{
				ID: s.d.IDs.New(), ConversationID: id, Kind: domain.EventAssistantAction,
				Reason: o.Outcome, Fields: fields, CreatedAt: s.d.Clock.Now(),
			})); err != nil {
				return err
			}
		}
		return nil
	})
}

// AssistantAsk sends the assistant's question with choices (spec 0064 §4.3: Sí and No) as the
// reply to the contact's messages after fromSeq and up to seq, like AssistantReply. A channel
// that shows no choices gets the question with fallback after it.
func (s *Service) AssistantAsk(ctx context.Context, id uuid.UUID, fromSeq, seq int64, body string, choices []string, fallback, clientID string) error {
	if _, ok := AssistantOf(ctx); !ok {
		return domain.ErrForbidden
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if c.AssistantSince == nil || c.AssistantSeq != fromSeq {
			return domain.ErrNotAttended
		}
		items := make([]domain.OptionInput, len(choices))
		for i, t := range choices {
			items[i] = domain.OptionInput{Title: t}
		}
		in := SendInput{Kind: domain.KindMessage, Body: body, ClientMessageID: clientID, Options: &domain.OptionsInput{Items: items}}
		_, _, err = s.Send(ctx, id, in)
		if errors.Is(err, domain.ErrOptionsNotAllowed) {
			in.Options, in.Body = nil, strings.TrimSpace(body)+"\n\n"+fallback
			_, _, err = s.Send(ctx, id, in)
		}
		if err != nil {
			return err
		}
		_, err = s.d.Repo.AssistantReplied(ctx, id, seq, s.d.Clock.Now())
		return err
	})
}
