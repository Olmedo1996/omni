package app

import (
	"context"
	"errors"
	"log/slog"
	"strconv"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Spec 0058: the AI reads the tone of what the customer writes and may raise the priority.

// ToneState is what a tone reading needs of a conversation.
type ToneState struct {
	// LastIncomingSeq is the newest message of the contact; ToneSeq the last one read.
	LastIncomingSeq, ToneSeq int64
}

// Toned is what the tone needs of the conversations module, in the transaction of ctx.
type Toned interface {
	ToneState(ctx context.Context, conversation uuid.UUID) (ToneState, error)
	// SetTone keeps the reading of the contact's messages up to seq and, with raise, raises
	// the priority it asks for. A reading older than the one kept changes nothing.
	SetTone(ctx context.Context, conversation uuid.UUID, r domain.ToneReading, seq int64, raise bool) error
}

// ToneJobs enqueues the reading of a conversation's tone after the contact's message seq, a
// little later, in the transaction of ctx. Each message has its job; the job of a message
// that is no longer the newest ends at once, so messages in a row cost one call.
type ToneJobs interface {
	EnqueueTone(ctx context.Context, tenant, conversation uuid.UUID, seq int64) error
}

// UseTone connects the conversations module and the jobs, wired after this module.
func (s *Service) UseTone(t Toned, j ToneJobs) { s.d.Toned, s.d.ToneJobs = t, j }

var toneMetric metric.Int64Counter

func init() {
	toneMetric, _ = meter.Int64Counter("omni.ai_tone",
		metric.WithDescription("Tone readings of customer messages, by result (spec 0058)."))
}

// toneModel is the model that reads the tone without its own: the classification model, then
// the one of suggested replies.
func toneModel(st domain.Settings) (uuid.UUID, bool) {
	if id, ok := st.Models[domain.FeatureTone]; ok {
		return id, true
	}
	if id, ok := st.Models[domain.FeatureClassify]; ok {
		return id, true
	}
	id, ok := st.Models[domain.FeatureReply]
	return id, ok
}

// QueueTone enqueues the reading of the tone after a message of the contact, in the
// transaction of ctx, when the company reads tones (spec 0058 §5.1).
func (s *Service) QueueTone(ctx context.Context, conversation uuid.UUID, seq int64) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	if s.d.ToneJobs == nil {
		return nil
	}
	st, err := s.d.Repo.Settings(ctx, tenant)
	if err != nil {
		return err
	}
	if _, ok := toneModel(st); !st.Enabled || !st.AutoTone || !ok {
		return nil
	}
	return s.d.ToneJobs.EnqueueTone(ctx, tenant, conversation, seq)
}

// ReadTone is the work of the tone job of the contact's message seq: when that message is
// still the newest, it reads the contact's last messages once and keeps the tone. It runs with the company of ctx; the provider is called outside any transaction.
// Nothing to read, the AI off or the budget used up end the job without an error.
func (s *Service) ReadTone(ctx context.Context, tenant, conversation uuid.UUID, seq int64) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenant {
		return domain.ErrJobTenantMismatch
	}
	if s.d.Toned == nil {
		return nil
	}
	var (
		p     plan
		msgs  []domain.Message
		state ToneState
		c     call
		skip  bool
	)
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		if state, err = s.d.Toned.ToneState(ctx, conversation); err != nil {
			return err
		}
		// A newer message has its own job, which reads this one too.
		if state.LastIncomingSeq > seq || state.LastIncomingSeq <= state.ToneSeq {
			skip = true
			return nil
		}
		c = call{Feature: domain.FeatureTone, TenantID: tenant, ConversationID: &conversation,
			IdempotencyKey: string(domain.FeatureTone) + ":" + conversation.String() + ":" + strconv.FormatInt(state.LastIncomingSeq, 10)}
		if p, err = s.prepare(ctx, c, nil); err != nil {
			return err
		}
		if !p.settings.AutoTone {
			skip = true
			return nil
		}
		t, err := s.transcript(ctx, conversation, domain.MaxContextMessages)
		if err != nil {
			return err
		}
		if t.Resolved {
			skip = true
			return nil
		}
		var lines []string
		for _, l := range t.Lines {
			if l.Author == "customer" {
				lines = append(lines, l.Text)
			}
		}
		if len(lines) > domain.ToneMessages {
			lines = lines[len(lines)-domain.ToneMessages:]
		}
		msgs = domain.ToneMessagesFor(lines)
		skip = msgs[1].Content == ""
		return nil
	})
	switch {
	case errors.Is(err, domain.ErrDisabled), errors.Is(err, domain.ErrNotConfigured), errors.Is(err, domain.ErrBudgetReached):
		toneMetric.Add(ctx, 1, metric.WithAttributes(attribute.String("result", "skipped")))
		return nil
	case errors.Is(err, domain.ErrNotFound):
		return nil
	case err != nil:
		return err
	case skip:
		return nil
	}
	ans, err := s.run(ctx, c, p, chatText(msgs), func(ctx context.Context, t Target) (Answer, error) {
		return s.d.LLM.Chat(ctx, t, msgs, domain.ToneAnswerTokens)
	})
	if err != nil {
		toneMetric.Add(ctx, 1, metric.WithAttributes(attribute.String("result", "failed")))
		return err
	}
	r, ok := domain.ParseTone(ans.Text)
	if !ok {
		toneMetric.Add(ctx, 1, metric.WithAttributes(attribute.String("result", "failed")))
		s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "ai tone: answer not understood", slog.String("tenant_id", tenant.String()))
		return nil
	}
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		return s.d.Toned.SetTone(ctx, conversation, r, state.LastIncomingSeq, p.settings.ToneRaisesPriority)
	}); err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	toneMetric.Add(ctx, 1, metric.WithAttributes(attribute.String("result", "read")))
	return nil
}
