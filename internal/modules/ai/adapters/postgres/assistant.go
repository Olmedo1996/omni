package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/ai/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
)

func toAssistant(r sqlcgen.AiAssistant) domain.Assistant {
	return domain.Assistant{
		Enabled: r.Enabled, Name: r.Name, Guidelines: r.Guidelines, Guardrails: r.Guardrails,
		HandoffMessage: r.HandoffMessage, ModelID: r.ModelID, MaxReplies: int(r.MaxReplies),
		MemorySource: r.MemorySource, MemoryAvoid: r.MemoryAvoid, ContactAttributes: r.ContactAttributes,
		Actions: domain.ActionsFromJSON(r.Actions),
		Version: r.Version, UpdatedBy: r.UpdatedBy, UpdatedAt: r.UpdatedAt, Configured: true,
	}
}

// Assistant implements app.Repository (spec 0048): the defaults when it was never saved.
func (Repo) Assistant(ctx context.Context, tenant uuid.UUID) (domain.Assistant, error) {
	a, err := run(ctx, "get assistant", func(ctx context.Context, q *sqlcgen.Queries) (domain.Assistant, error) {
		r, err := q.GetAssistant(ctx, tenant)
		return toAssistant(r), err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.DefaultAssistant(), nil
	}
	return a, err
}

// SaveAssistant implements app.Repository: version 0 creates it, otherwise it must match
// (domain.ErrVersion).
func (Repo) SaveAssistant(ctx context.Context, tenant uuid.UUID, a domain.Assistant, version int32, by uuid.UUID, now time.Time) (domain.Assistant, error) {
	out, err := run(ctx, "save assistant", func(ctx context.Context, q *sqlcgen.Queries) (domain.Assistant, error) {
		if version == 0 {
			r, err := q.SaveAssistant(ctx, sqlcgen.SaveAssistantParams{
				TenantID: tenant, Enabled: a.Enabled, Name: a.Name, Guidelines: a.Guidelines, Guardrails: a.Guardrails,
				HandoffMessage: a.HandoffMessage, ModelID: a.ModelID, MaxReplies: int16(a.MaxReplies), //nolint:gosec // validated 1..20
				MemorySource: a.MemorySource, MemoryAvoid: a.MemoryAvoid, ContactAttributes: attrsOrEmpty(a.ContactAttributes),
				Actions: actionsJSON(a.Actions), UpdatedBy: &by, Now: now, ExpectedVersion: 0,
			})
			return toAssistant(r), err
		}
		r, err := q.UpdateAssistant(ctx, sqlcgen.UpdateAssistantParams{
			Enabled: a.Enabled, Name: a.Name, Guidelines: a.Guidelines, Guardrails: a.Guardrails,
			HandoffMessage: a.HandoffMessage, ModelID: a.ModelID, MaxReplies: int16(a.MaxReplies), //nolint:gosec // validated 1..20
			MemorySource: a.MemorySource, MemoryAvoid: a.MemoryAvoid, ContactAttributes: attrsOrEmpty(a.ContactAttributes),
			Actions: actionsJSON(a.Actions), UpdatedBy: &by, Now: now, TenantID: tenant, ExpectedVersion: version,
		})
		return toAssistant(r), err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Assistant{}, domain.ErrVersion
	}
	return out, err
}

// attrsOrEmpty never stores NULL in the NOT NULL array.
func attrsOrEmpty(keys []string) []string {
	if keys == nil {
		return []string{}
	}
	return keys
}

// actionsJSON stores the actions of the assistant (spec 0064); they always marshal.
func actionsJSON(a domain.Actions) []byte {
	b, err := json.Marshal(a.Normalize())
	if err != nil {
		return []byte("{}")
	}
	return b
}
