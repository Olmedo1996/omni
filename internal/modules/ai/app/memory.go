package app

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

var memoriesMetric, _ = meter.Int64Counter("omni.ai.memories", metric.WithDescription("What the AI did with what it could remember of contacts, by result."))

// memoryAnswerToks bounds the model's answer of the memory job.
const memoryAnswerToks = 600

// Profiles reads what omni knows of the customer of a conversation and keeps what the AI
// remembers of contacts (spec 0064). Every method runs in the transaction of ctx.
type Profiles interface {
	// ContactOf is the contact of a conversation.
	ContactOf(ctx context.Context, conversation uuid.UUID) (uuid.UUID, error)
	// Profile is the contact's name, the attributes of keys it has and its memories.
	Profile(ctx context.Context, contact uuid.UUID, keys []string) (domain.Profile, error)
	// Memories are the contact's memories, oldest first (none for a deleted contact).
	Memories(ctx context.Context, contact uuid.UUID) ([]domain.StoredMemory, error)
	// ApplyMemories stores the changes; only the AI's own memories change, at the versions
	// read. It returns how many changed.
	ApplyMemories(ctx context.Context, contact, conversation uuid.UUID, ch domain.MemoryChanges) (int, error)
	// AssistantAttended reports whether the assistant attended the conversation since it
	// was last opened.
	AssistantAttended(ctx context.Context, conversation uuid.UUID) (bool, error)
	// FillContact saves the contact's name, email or phone when it is empty and the value is
	// valid and no other contact holds it; false when it saved nothing (spec 0064).
	FillContact(ctx context.Context, contact uuid.UUID, field, value string) (bool, error)
}

// MemoryJobs queues the memory job of a resolved conversation, in the transaction of ctx.
type MemoryJobs interface {
	EnqueueMemories(ctx context.Context, tenant, conversation, event uuid.UUID) error
}

// UseMemories connects what omni knows of contacts and the jobs (spec 0064).
func (s *Service) UseMemories(p Profiles, j MemoryJobs) { s.d.Profiles, s.d.MemoryJobs = p, j }

// profile is what omni knows of the customer of a conversation, in the transaction of ctx:
// empty when memories are not connected or the contact cannot be read.
func (s *Service) profile(ctx context.Context, tenant, conversation uuid.UUID) (domain.Profile, error) {
	if s.d.Profiles == nil {
		return domain.Profile{}, nil
	}
	a, err := s.d.Repo.Assistant(ctx, tenant)
	if err != nil {
		return domain.Profile{}, err
	}
	contact, err := s.d.Profiles.ContactOf(ctx, conversation)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Profile{}, nil
	}
	if err != nil {
		return domain.Profile{}, err
	}
	return s.d.Profiles.Profile(ctx, contact, a.ContactAttributes)
}

// Resolved queues the memory job when a conversation is resolved and the company's assistant
// learns from it, in the transaction of ctx (the resolution's).
func (s *Service) Resolved(ctx context.Context, conversation, event uuid.UUID) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	if s.d.Profiles == nil || s.d.MemoryJobs == nil {
		return nil
	}
	a, err := s.d.Repo.Assistant(ctx, tenant)
	if err != nil {
		return err
	}
	switch a.MemorySource {
	case domain.MemoryAll:
	case domain.MemoryAssistant:
		attended, err := s.d.Profiles.AssistantAttended(ctx, conversation)
		if err != nil || !attended {
			return err
		}
	default:
		return nil
	}
	return s.d.MemoryJobs.EnqueueMemories(ctx, tenant, conversation, event)
}

// CaptureMemories is the work of the memory job (spec 0064): the AI reads the resolved
// conversation and what it remembers of the contact, and changes its own memories. Without
// budget, model or answer it changes nothing; the provider is called outside any transaction.
func (s *Service) CaptureMemories(ctx context.Context, tenant, conversation, event uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenant {
		return domain.ErrJobTenantMismatch
	}
	if s.d.Profiles == nil {
		return nil
	}
	var (
		a        domain.Assistant
		p        plan
		t        domain.Transcript
		contact  uuid.UUID
		existing []domain.StoredMemory
		skip     string
	)
	key := string(domain.FeatureMemory) + ":" + conversation.String() + ":" + event.String()
	c := call{Feature: domain.FeatureMemory, TenantID: tenant, ConversationID: &conversation, IdempotencyKey: key}
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		if a, err = s.d.Repo.Assistant(ctx, tenant); err != nil {
			return err
		}
		if a.MemorySource == domain.MemoryNone || a.MemorySource == "" {
			skip = "off"
			return nil
		}
		c.Model = a.ModelID
		p, err = s.prepare(ctx, c, nil)
		if errors.Is(err, domain.ErrDisabled) || errors.Is(err, domain.ErrNotConfigured) || errors.Is(err, domain.ErrBudgetReached) {
			skip = "unavailable"
			return nil
		}
		if err != nil {
			return err
		}
		if contact, err = s.d.Profiles.ContactOf(ctx, conversation); err != nil {
			return err
		}
		if existing, err = s.d.Profiles.Memories(ctx, contact); err != nil {
			return err
		}
		t, err = s.transcript(ctx, conversation, domain.MaxContextMessages*2)
		return err
	})
	if errors.Is(err, domain.ErrNotFound) {
		skip = "gone"
		err = nil
	}
	if err != nil {
		return err
	}
	if skip == "" && !domain.CustomerWrote(t) {
		skip = "nothing"
	}
	if skip != "" {
		memoriesMetric.Add(ctx, 1, metric.WithAttributes(attribute.String("result", "skipped_"+skip)))
		return nil
	}
	msgs := domain.MemoryMessages(a.MemoryAvoid, existing, t)
	ans, err := s.run(ctx, c, p, chatText(msgs), func(ctx context.Context, tg Target) (Answer, error) {
		return s.d.LLM.Chat(ctx, tg, msgs, memoryAnswerToks)
	})
	var pe *domain.ProviderError
	if errors.As(err, &pe) {
		// The provider failed: nothing is remembered from this conversation, which is
		// resolved all the same. A retry would pay again for the same reading.
		memoriesMetric.Add(ctx, 1, metric.WithAttributes(attribute.String("result", "skipped_provider")))
		return nil
	}
	if err != nil {
		return err
	}
	ch := domain.ParseMemoryChanges(ans.Text, existing)
	if ch.Dropped > 0 {
		memoriesMetric.Add(ctx, int64(ch.Dropped), metric.WithAttributes(attribute.String("result", "dropped_sensitive")))
	}
	if ch.Empty() {
		memoriesMetric.Add(ctx, 1, metric.WithAttributes(attribute.String("result", "unchanged")))
		return nil
	}
	var n int
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		n, err = s.d.Profiles.ApplyMemories(ctx, contact, conversation, ch)
		return err
	}); err != nil {
		return err
	}
	memoriesMetric.Add(ctx, int64(n), metric.WithAttributes(attribute.String("result", "saved")))
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "ai memories saved", slog.String("conversation_id", conversation.String()), slog.Int("changes", n))
	return nil
}
