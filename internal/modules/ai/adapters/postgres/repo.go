// Package postgres implements the AI persistence port with sqlc. Every method runs in the
// transaction of the context (tx.From), so row level security applies.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Olmedo1996/omni/internal/modules/ai/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/ai/app"
	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

// Repo is the AI repository.
type Repo struct{}

var _ app.Repository = Repo{}

func run[T any](ctx context.Context, what string, fn func(ctx context.Context, q *sqlcgen.Queries) (T, error)) (T, error) {
	t, err := tx.From(ctx)
	if err != nil {
		var zero T
		return zero, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	v, err := fn(ctx, sqlcgen.New(t))
	switch {
	case err == nil:
		return v, nil
	case errors.Is(err, pgx.ErrNoRows):
		return v, domain.ErrNotFound
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch {
		case pg.Code == "23505" && pg.ConstraintName == "ai_providers_name":
			return v, domain.ErrNameTaken
		case pg.Code == "23505" && pg.ConstraintName == "ai_actions_tenant_id_name_key":
			return v, domain.ErrActionNameTaken
		case pg.Code == "23505" && pg.ConstraintName == "ai_models_unique":
			return v, domain.ErrModelTaken
		}
	}
	return v, fmt.Errorf("ai: %s: %w", what, err)
}

func rowsOrNotFound(n int64, err error) error {
	if err != nil {
		return err
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// ListProviders implements app.Repository.
func (Repo) ListProviders(ctx context.Context) ([]domain.Provider, error) {
	return run(ctx, "list providers", func(ctx context.Context, q *sqlcgen.Queries) ([]domain.Provider, error) {
		rows, err := q.ListProviders(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]domain.Provider, len(rows))
		for i, r := range rows {
			out[i] = domain.Provider{
				ID: r.ID, Kind: domain.Kind(r.Kind), Name: r.Name, BaseURL: r.BaseUrl, HasKey: r.HasKey,
				KeyLast4: r.KeyLast4, LastError: deref(r.LastError), LastErrorAt: r.LastErrorAt, LastOKAt: r.LastOkAt,
				Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
			}
		}
		return out, nil
	})
}

type providerWithKey struct {
	p   domain.Provider
	key *app.SealedKey
}

// GetProvider implements app.Repository.
func (Repo) GetProvider(ctx context.Context, id uuid.UUID) (domain.Provider, *app.SealedKey, error) {
	v, err := run(ctx, "get provider", func(ctx context.Context, q *sqlcgen.Queries) (providerWithKey, error) {
		r, err := q.GetProvider(ctx, id)
		if err != nil {
			return providerWithKey{}, err
		}
		out := providerWithKey{p: domain.Provider{
			ID: r.ID, Kind: domain.Kind(r.Kind), Name: r.Name, BaseURL: r.BaseUrl, HasKey: r.KeyCiphertext != nil,
			KeyLast4: r.KeyLast4, LastError: deref(r.LastError), LastErrorAt: r.LastErrorAt, LastOKAt: r.LastOkAt,
			Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		}}
		if r.KeyCiphertext != nil && r.KeyKeyID.Valid {
			out.key = &app.SealedKey{Ciphertext: r.KeyCiphertext, KeyID: r.KeyKeyID.Int16}
		}
		return out, nil
	})
	return v.p, v.key, err
}

func sealedArgs(k *app.SealedKey) ([]byte, pgtype.Int2) {
	if k == nil {
		return nil, pgtype.Int2{}
	}
	return k.Ciphertext, pgtype.Int2{Int16: k.KeyID, Valid: true}
}

// InsertProvider implements app.Repository.
func (Repo) InsertProvider(ctx context.Context, tenant uuid.UUID, p domain.Provider, key *app.SealedKey, now time.Time) (domain.Provider, error) {
	return run(ctx, "insert provider", func(ctx context.Context, q *sqlcgen.Queries) (domain.Provider, error) {
		blob, kid := sealedArgs(key)
		r, err := q.InsertProvider(ctx, sqlcgen.InsertProviderParams{
			ID: p.ID, TenantID: tenant, Kind: string(p.Kind), Name: p.Name, BaseUrl: p.BaseURL,
			KeyCiphertext: blob, KeyKeyID: kid, KeyLast4: p.KeyLast4, Now: now,
		})
		if err != nil {
			return domain.Provider{}, err
		}
		p.HasKey, p.Version, p.CreatedAt, p.UpdatedAt = key != nil, r.Version, r.CreatedAt, r.UpdatedAt
		return p, nil
	})
}

// UpdateProvider implements app.Repository.
func (Repo) UpdateProvider(ctx context.Context, p domain.Provider, setKey bool, key *app.SealedKey, version int32, now time.Time) (domain.Provider, error) {
	out, err := run(ctx, "update provider", func(ctx context.Context, q *sqlcgen.Queries) (domain.Provider, error) {
		blob, kid := sealedArgs(key)
		r, err := q.UpdateProvider(ctx, sqlcgen.UpdateProviderParams{
			Name: p.Name, BaseUrl: p.BaseURL, SetKey: setKey, KeyCiphertext: blob, KeyKeyID: kid,
			KeyLast4: p.KeyLast4, Now: now, ID: p.ID, Version: version,
		})
		if err != nil {
			return domain.Provider{}, err
		}
		if setKey {
			p.HasKey = key != nil
		}
		p.Version, p.LastError, p.LastErrorAt, p.LastOKAt, p.UpdatedAt = r.Version, deref(r.LastError), r.LastErrorAt, r.LastOkAt, r.UpdatedAt
		return p, nil
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Provider{}, domain.ErrVersion
	}
	return out, err
}

// DeleteProvider implements app.Repository.
func (Repo) DeleteProvider(ctx context.Context, id uuid.UUID) error {
	return rowsOrNotFound(run(ctx, "delete provider", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteProvider(ctx, id)
	}))
}

// MarkProvider implements app.Repository.
func (Repo) MarkProvider(ctx context.Context, id uuid.UUID, reason string, now time.Time) error {
	return rowsOrNotFound(run(ctx, "mark provider", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		if reason == "" {
			return q.MarkProviderOK(ctx, sqlcgen.MarkProviderOKParams{ID: id, Now: &now})
		}
		return q.MarkProviderError(ctx, sqlcgen.MarkProviderErrorParams{ID: id, Reason: &reason, Now: &now})
	}))
}

func toModel(id, provider uuid.UUID, model, purpose string, in, out, minute int64, vision bool, version int32) domain.Model {
	return domain.Model{ID: id, ProviderID: provider, Model: model, Purpose: domain.Purpose(purpose), InputPriceMicros: in,
		OutputPriceMicros: out, MinutePriceMicros: minute, Vision: vision, Version: version}
}

// ListModels implements app.Repository.
func (Repo) ListModels(ctx context.Context) ([]domain.Model, error) {
	return run(ctx, "list models", func(ctx context.Context, q *sqlcgen.Queries) ([]domain.Model, error) {
		rows, err := q.ListModels(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]domain.Model, len(rows))
		for i, r := range rows {
			out[i] = toModel(r.ID, r.ProviderID, r.Model, r.Purpose, r.InputMicros, r.OutputMicros, r.MinuteMicros, r.Vision, r.Version)
		}
		return out, nil
	})
}

// GetModel implements app.Repository.
func (Repo) GetModel(ctx context.Context, id uuid.UUID) (domain.Model, error) {
	return run(ctx, "get model", func(ctx context.Context, q *sqlcgen.Queries) (domain.Model, error) {
		r, err := q.GetModel(ctx, id)
		if err != nil {
			return domain.Model{}, err
		}
		return toModel(r.ID, r.ProviderID, r.Model, r.Purpose, r.InputMicros, r.OutputMicros, r.MinuteMicros, r.Vision, r.Version), nil
	})
}

// InsertModel implements app.Repository.
func (Repo) InsertModel(ctx context.Context, tenant uuid.UUID, m domain.Model, now time.Time) (domain.Model, error) {
	return run(ctx, "insert model", func(ctx context.Context, q *sqlcgen.Queries) (domain.Model, error) {
		v, err := q.InsertModel(ctx, sqlcgen.InsertModelParams{
			ID: m.ID, TenantID: tenant, ProviderID: m.ProviderID, Model: m.Model, Purpose: string(m.Purpose),
			InputMicros: m.InputPriceMicros, OutputMicros: m.OutputPriceMicros, MinuteMicros: m.MinutePriceMicros, Vision: m.Vision, Now: now,
		})
		m.Version = v
		return m, err
	})
}

// UpdateModel implements app.Repository.
func (Repo) UpdateModel(ctx context.Context, m domain.Model, version int32, now time.Time) (domain.Model, error) {
	out, err := run(ctx, "update model", func(ctx context.Context, q *sqlcgen.Queries) (domain.Model, error) {
		v, err := q.UpdateModel(ctx, sqlcgen.UpdateModelParams{
			Model: m.Model, InputMicros: m.InputPriceMicros, OutputMicros: m.OutputPriceMicros, MinuteMicros: m.MinutePriceMicros,
			Vision: m.Vision, Now: now, ID: m.ID, Version: version,
		})
		m.Version = v
		return m, err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Model{}, domain.ErrVersion
	}
	return out, err
}

// DeleteModel implements app.Repository.
func (Repo) DeleteModel(ctx context.Context, id uuid.UUID) error {
	return rowsOrNotFound(run(ctx, "delete model", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteModel(ctx, id)
	}))
}

func defaultSettings() domain.Settings {
	return domain.Settings{Enabled: true, Models: map[domain.Feature]uuid.UUID{}, DailyCallsPerUser: domain.DefaultDailyCalls}
}

// Settings implements app.Repository.
func (Repo) Settings(ctx context.Context, tenant uuid.UUID) (domain.Settings, error) {
	s, err := run(ctx, "get settings", func(ctx context.Context, q *sqlcgen.Queries) (domain.Settings, error) {
		r, err := q.GetSettings(ctx, tenant)
		if err != nil {
			return domain.Settings{}, err
		}
		s := domain.Settings{Enabled: r.Enabled, Models: map[domain.Feature]uuid.UUID{}, DailyCallsPerUser: r.DailyCallsPerUser,
			AutoTranscribe: r.AutoTranscribe, AutoReadImages: r.AutoReadImages, AutoTone: r.AutoTone,
			ToneRaisesPriority: r.ToneRaisesPriority, Version: r.Version}
		for f, id := range map[domain.Feature]*uuid.UUID{
			domain.FeatureRewrite: r.RewriteModelID, domain.FeatureSummary: r.SummaryModelID, domain.FeatureReply: r.ReplyModelID,
			domain.FeatureClassify: r.ClassifyModelID, domain.FeatureEmbedding: r.EmbeddingModelID,
			domain.FeatureCopilot: r.CopilotModelID, domain.FeatureTranscription: r.TranscriptionModelID,
			domain.FeatureVision: r.VisionModelID, domain.FeatureTone: r.ToneModelID,
		} {
			if id != nil {
				s.Models[f] = *id
			}
		}
		if r.HasBudget {
			b := r.BudgetCents
			s.BudgetCents = &b
		}
		return s, nil
	})
	if errors.Is(err, domain.ErrNotFound) {
		return defaultSettings(), nil
	}
	return s, err
}

func modelPtr(m map[domain.Feature]uuid.UUID, f domain.Feature) *uuid.UUID {
	if id, ok := m[f]; ok {
		return &id
	}
	return nil
}

// SaveSettings implements app.Repository.
func (Repo) SaveSettings(ctx context.Context, tenant uuid.UUID, s domain.Settings, version int32, now time.Time) (domain.Settings, error) {
	budget := pgtype.Int8{}
	if s.BudgetCents != nil {
		budget = pgtype.Int8{Int64: *s.BudgetCents, Valid: true}
	}
	v, err := run(ctx, "save settings", func(ctx context.Context, q *sqlcgen.Queries) (int32, error) {
		if version == 0 {
			return q.InsertSettings(ctx, sqlcgen.InsertSettingsParams{
				TenantID: tenant, Enabled: s.Enabled, RewriteModelID: modelPtr(s.Models, domain.FeatureRewrite),
				SummaryModelID: modelPtr(s.Models, domain.FeatureSummary), ReplyModelID: modelPtr(s.Models, domain.FeatureReply),
				ClassifyModelID: modelPtr(s.Models, domain.FeatureClassify), EmbeddingModelID: modelPtr(s.Models, domain.FeatureEmbedding),
				CopilotModelID: modelPtr(s.Models, domain.FeatureCopilot), TranscriptionModelID: modelPtr(s.Models, domain.FeatureTranscription),
				VisionModelID: modelPtr(s.Models, domain.FeatureVision), AutoReadImages: s.AutoReadImages,
				ToneModelID: modelPtr(s.Models, domain.FeatureTone), AutoTone: s.AutoTone, ToneRaisesPriority: s.ToneRaisesPriority,
				AutoTranscribe: s.AutoTranscribe, BudgetCents: budget, DailyCallsPerUser: s.DailyCallsPerUser, Now: now,
			})
		}
		return q.UpdateSettings(ctx, sqlcgen.UpdateSettingsParams{
			Enabled: s.Enabled, RewriteModelID: modelPtr(s.Models, domain.FeatureRewrite),
			SummaryModelID: modelPtr(s.Models, domain.FeatureSummary), ReplyModelID: modelPtr(s.Models, domain.FeatureReply),
			ClassifyModelID: modelPtr(s.Models, domain.FeatureClassify), EmbeddingModelID: modelPtr(s.Models, domain.FeatureEmbedding),
			CopilotModelID: modelPtr(s.Models, domain.FeatureCopilot), TranscriptionModelID: modelPtr(s.Models, domain.FeatureTranscription),
			VisionModelID: modelPtr(s.Models, domain.FeatureVision), AutoReadImages: s.AutoReadImages,
			ToneModelID: modelPtr(s.Models, domain.FeatureTone), AutoTone: s.AutoTone, ToneRaisesPriority: s.ToneRaisesPriority,
			AutoTranscribe: s.AutoTranscribe, BudgetCents: budget, DailyCallsPerUser: s.DailyCallsPerUser, Now: now, TenantID: tenant,
			Version: version,
		})
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Settings{}, domain.ErrVersion
	}
	if err != nil {
		return domain.Settings{}, err
	}
	s.Version = v
	if s.Models == nil {
		s.Models = map[domain.Feature]uuid.UUID{}
	}
	return s, nil
}

// MarkWarned implements app.Repository.
func (Repo) MarkWarned(ctx context.Context, tenant uuid.UUID, level int, month string) (bool, error) {
	n, err := run(ctx, "mark warned", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		if level >= 100 {
			return q.MarkWarned100(ctx, sqlcgen.MarkWarned100Params{TenantID: tenant, Month: &month})
		}
		return q.MarkWarned80(ctx, sqlcgen.MarkWarned80Params{TenantID: tenant, Month: &month})
	})
	return n > 0, err
}

// Prompts implements app.Repository.
func (Repo) Prompts(ctx context.Context) ([]app.Prompt, error) {
	return run(ctx, "list prompts", func(ctx context.Context, q *sqlcgen.Queries) ([]app.Prompt, error) {
		rows, err := q.ListPrompts(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]app.Prompt, len(rows))
		for i, r := range rows {
			out[i] = app.Prompt{Key: domain.PromptKey(r.Key), Content: r.Content, UpdatedBy: r.UpdatedBy, UpdatedAt: r.UpdatedAt}
		}
		return out, nil
	})
}

// PutPrompt implements app.Repository.
func (Repo) PutPrompt(ctx context.Context, tenant uuid.UUID, p app.Prompt) error {
	_, err := run(ctx, "put prompt", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.PutPrompt(ctx, sqlcgen.PutPromptParams{TenantID: tenant, Key: string(p.Key), Content: p.Content, UpdatedBy: p.UpdatedBy, UpdatedAt: p.UpdatedAt})
	})
	return err
}

// DeletePrompt implements app.Repository.
func (Repo) DeletePrompt(ctx context.Context, key domain.PromptKey) error {
	_, err := run(ctx, "delete prompt", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.DeletePrompt(ctx, string(key))
	})
	return err
}

// SpentSince implements app.Repository.
func (Repo) SpentSince(ctx context.Context, since time.Time) (int64, error) {
	return run(ctx, "spent since", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.SpentSince(ctx, since)
	})
}

// CallsSince implements app.Repository.
func (Repo) CallsSince(ctx context.Context, user uuid.UUID, since time.Time) (int64, error) {
	return run(ctx, "calls since", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.CallsSince(ctx, sqlcgen.CallsSinceParams{UserID: &user, Since: since})
	})
}

func clampInt32(n int) int32 {
	if n > 1<<31-1 {
		return 1<<31 - 1
	}
	if n < 0 {
		return 0
	}
	return int32(n)
}

// InsertUsage implements app.Repository.
func (Repo) InsertUsage(ctx context.Context, tenant uuid.UUID, u app.Usage) (bool, error) {
	n, err := run(ctx, "insert usage", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.InsertUsage(ctx, sqlcgen.InsertUsageParams{
			ID: u.ID, TenantID: tenant, CreatedAt: u.CreatedAt, Feature: string(u.Feature), ProviderID: u.ProviderID,
			ProviderName: u.ProviderName, ProviderKind: string(u.ProviderKind), Model: u.Model, UserID: u.UserID,
			RuleID: u.RuleID, ConversationID: u.ConversationID, InputTokens: clampInt32(u.InputTokens),
			OutputTokens: clampInt32(u.OutputTokens), Estimated: u.Estimated, CostE8: u.CostE8, Result: u.Result,
			DurationMs: clampInt32(int(u.Duration.Milliseconds())), IdempotencyKey: u.IdempotencyKey,
			AudioSeconds: clampInt32(u.AudioSeconds),
		})
	})
	return n > 0, err
}

// UsageByGroup implements app.Repository.
func (Repo) UsageByGroup(ctx context.Context, group string, from, to time.Time) ([]app.UsageGroup, error) {
	return run(ctx, "usage by group", func(ctx context.Context, q *sqlcgen.Queries) ([]app.UsageGroup, error) {
		rows, err := q.UsageByGroup(ctx, sqlcgen.UsageByGroupParams{Grp: group, FromAt: from, ToAt: to})
		if err != nil {
			return nil, err
		}
		out := make([]app.UsageGroup, len(rows))
		for i, r := range rows {
			out[i] = app.UsageGroup{Key: r.Key, Calls: r.Calls, Failed: r.Failed, InputTokens: r.InputTokens, OutputTokens: r.OutputTokens, CostE8: r.CostE8, Estimated: r.Estimated,
				AudioSeconds: r.AudioSeconds}
		}
		return out, nil
	})
}

// TenantIDs implements app.Repository.
func (Repo) TenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	return run(ctx, "list companies", func(ctx context.Context, q *sqlcgen.Queries) ([]uuid.UUID, error) {
		return q.ListTenantIDs(ctx)
	})
}

// PurgeUsage implements app.Repository.
func (Repo) PurgeUsage(ctx context.Context, before time.Time, limit int) (int64, error) {
	return run(ctx, "purge usage", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.PurgeUsage(ctx, sqlcgen.PurgeUsageParams{Before: before, Lim: int32(limit)}) //nolint:gosec // a small constant
	})
}

// sourceRef is how a source of a copilot answer is kept.
type sourceRef struct {
	ID    uuid.UUID `json:"id"`
	Kind  string    `json:"kind"`
	Title string    `json:"title"`
	URL   string    `json:"url,omitempty"`
}

func encodeSources(s []app.Source) ([]byte, error) {
	refs := make([]sourceRef, len(s))
	for i, x := range s {
		refs[i] = sourceRef{ID: x.ID, Kind: x.Kind, Title: x.Title, URL: x.URL}
	}
	return json.Marshal(refs)
}

func decodeSources(b []byte) []app.Source {
	var refs []sourceRef
	if len(b) == 0 || json.Unmarshal(b, &refs) != nil {
		return nil
	}
	out := make([]app.Source, len(refs))
	for i, r := range refs {
		out[i] = app.Source{ID: r.ID, Kind: r.Kind, Title: r.Title, URL: r.URL}
	}
	return out
}

// CopilotAnswer implements app.Repository.
func (Repo) CopilotAnswer(ctx context.Context, key string) (app.CopilotAnswer, error) {
	return run(ctx, "copilot answer", func(ctx context.Context, q *sqlcgen.Queries) (app.CopilotAnswer, error) {
		r, err := q.CopilotAnswer(ctx, key)
		if err != nil {
			return app.CopilotAnswer{}, err
		}
		return app.CopilotAnswer{Text: r.Content, Sources: decodeSources(r.Sources)}, nil
	})
}

// CopilotTurns implements app.Repository.
func (Repo) CopilotTurns(ctx context.Context, conversation, user uuid.UUID, limit int) ([]app.CopilotTurn, error) {
	return run(ctx, "copilot turns", func(ctx context.Context, q *sqlcgen.Queries) ([]app.CopilotTurn, error) {
		rows, err := q.ListCopilotTurns(ctx, sqlcgen.ListCopilotTurnsParams{ConversationID: conversation, UserID: user, Lim: int32(limit)}) //nolint:gosec // a small constant
		if err != nil {
			return nil, err
		}
		out := make([]app.CopilotTurn, len(rows))
		for i, r := range rows {
			out[i] = app.CopilotTurn{ID: r.ID, Role: r.Role, Content: r.Content, Sources: decodeSources(r.Sources), CreatedAt: r.CreatedAt}
		}
		return out, nil
	})
}

// SaveCopilot implements app.Repository.
func (Repo) SaveCopilot(ctx context.Context, tenant uuid.UUID, ex app.CopilotExchange, keep int) (bool, error) {
	sources, err := encodeSources(ex.Answer.Sources)
	if err != nil {
		return false, err
	}
	return run(ctx, "save copilot", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.InsertCopilotTurn(ctx, sqlcgen.InsertCopilotTurnParams{
			ID: ex.QuestionID, TenantID: tenant, ConversationID: ex.ConversationID, UserID: ex.UserID,
			Role: domain.RoleUser, Content: ex.Question, Sources: []byte("[]"), RequestKey: ex.RequestKey, CreatedAt: ex.AskedAt,
		})
		if err != nil || n == 0 {
			return false, err
		}
		if _, err := q.InsertCopilotTurn(ctx, sqlcgen.InsertCopilotTurnParams{
			ID: ex.AnswerID, TenantID: tenant, ConversationID: ex.ConversationID, UserID: ex.UserID,
			Role: domain.RoleAssistant, Content: ex.Answer.Text, Sources: sources, RequestKey: ex.RequestKey, CreatedAt: ex.AnsweredAt,
		}); err != nil {
			return false, err
		}
		_, err = q.TrimCopilotTurns(ctx, sqlcgen.TrimCopilotTurnsParams{ConversationID: ex.ConversationID, UserID: ex.UserID, Keep: int32(keep)}) //nolint:gosec // a small constant
		return err == nil, err
	})
}

// ClearCopilot implements app.Repository.
func (Repo) ClearCopilot(ctx context.Context, conversation, user uuid.UUID) error {
	_, err := run(ctx, "clear copilot", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.ClearCopilotTurns(ctx, sqlcgen.ClearCopilotTurnsParams{ConversationID: conversation, UserID: user})
	})
	return err
}

// PurgeCopilot implements app.Repository.
func (Repo) PurgeCopilot(ctx context.Context, before time.Time, limit int) (int64, error) {
	return run(ctx, "purge copilot", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.PurgeCopilotTurns(ctx, sqlcgen.PurgeCopilotTurnsParams{Before: before, Lim: int32(limit)}) //nolint:gosec // a small constant
	})
}
