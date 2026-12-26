package app

import (
	"context"
	"log/slog"
	"strings"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
)

func keyAAD(tenant, provider uuid.UUID) []byte {
	return credcrypt.AAD(tenant, provider, domain.KeyPurpose)
}

func (s *Service) audit(ctx context.Context, a Actor, event string, attrs ...slog.Attr) {
	attrs = append([]slog.Attr{
		slog.String("event", event), slog.String("tenant_id", a.TenantID.String()), slog.String("actor_user_id", a.UserID.String()),
	}, attrs...)
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "ai event", attrs...)
}

// providerSkip and modelSkip are the fields the audit log leaves out: ids, the key (recorded
// only as changed), health and bookkeeping.
var (
	providerSkip = []string{"id", "has_key", "key_last4", "last_error", "last_error_at", "last_ok_at", "version", "created_at", "updated_at"}
	modelSkip    = []string{"id", "provider_id", "version", "created_at", "updated_at"}
)

// ProviderInput is what an admin gives for a provider. Key nil keeps the stored one; an empty
// key removes it.
type ProviderInput struct {
	Kind    domain.Kind
	Name    string
	BaseURL string
	Key     *string
}

// Providers lists the company's providers.
func (s *Service) Providers(ctx context.Context) ([]domain.Provider, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return nil, err
	}
	var out []domain.Provider
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.ListProviders(ctx)
		return err
	})
	return out, err
}

func (s *Service) seal(tenant, provider uuid.UUID, key string) (*SealedKey, error) {
	blob, kid, err := s.d.Keyring.Seal([]byte(key), keyAAD(tenant, provider))
	if err != nil {
		return nil, err
	}
	return &SealedKey{Ciphertext: blob, KeyID: kid}, nil
}

// CreateProvider adds a provider with its key sealed.
func (s *Service) CreateProvider(ctx context.Context, in ProviderInput) (domain.Provider, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Provider{}, err
	}
	in.Name, in.BaseURL = strings.TrimSpace(in.Name), strings.TrimSpace(in.BaseURL)
	if err := domain.ValidateProvider(in.Kind, in.Name, in.BaseURL, in.Key, false); err != nil {
		return domain.Provider{}, err
	}
	p := domain.Provider{ID: s.d.IDs.New(), Kind: in.Kind, Name: in.Name, BaseURL: strings.TrimRight(in.BaseURL, "/")}
	var sealed *SealedKey
	if in.Key != nil && *in.Key != "" {
		if sealed, err = s.seal(a.TenantID, p.ID, *in.Key); err != nil {
			return domain.Provider{}, err
		}
		p.KeyLast4 = domain.Last4(*in.Key)
	}
	var out domain.Provider
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		if out, err = s.d.Repo.InsertProvider(ctx, a.TenantID, p, sealed, s.d.Clock.Now()); err != nil {
			return err
		}
		ch := audit.DiffValues(domain.Provider{}, out, providerSkip)
		if sealed != nil {
			ch = append(ch, audit.Change{Field: "api_key", Secret: true})
		}
		return audit.Record(ctx, audit.Event{Action: "ai.provider_created", TargetType: audit.TargetAIProvider, TargetID: out.ID, TargetLabel: out.Name, Changes: ch})
	})
	if err == nil {
		s.audit(ctx, a, "ai.provider_created", slog.String("provider_id", out.ID.String()), slog.String("kind", string(out.Kind)))
	}
	return out, err
}

// UpdateProvider changes the name, the address or the key of a provider at version.
func (s *Service) UpdateProvider(ctx context.Context, id uuid.UUID, name, baseURL *string, key *string, version int32) (domain.Provider, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Provider{}, err
	}
	var out domain.Provider
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		p, _, err := s.d.Repo.GetProvider(ctx, id)
		if err != nil {
			return err
		}
		if p.Version != version {
			return domain.ErrVersion
		}
		before := p
		if name != nil {
			p.Name = strings.TrimSpace(*name)
		}
		if baseURL != nil {
			p.BaseURL = strings.TrimRight(strings.TrimSpace(*baseURL), "/")
		}
		hasKey := p.HasKey && (key == nil || *key != "")
		if err := domain.ValidateProvider(p.Kind, p.Name, p.BaseURL, key, hasKey); err != nil {
			return err
		}
		var sealed *SealedKey
		if key != nil && *key != "" {
			if sealed, err = s.seal(a.TenantID, p.ID, *key); err != nil {
				return err
			}
			p.KeyLast4 = domain.Last4(*key)
		} else if key != nil {
			p.KeyLast4 = ""
		}
		if out, err = s.d.Repo.UpdateProvider(ctx, p, key != nil, sealed, version, s.d.Clock.Now()); err != nil {
			return err
		}
		ch := audit.DiffValues(before, out, providerSkip)
		if key != nil {
			ch = append(ch, audit.Change{Field: "api_key", Secret: true})
		}
		if len(ch) == 0 {
			return nil
		}
		return audit.Record(ctx, audit.Event{Action: "ai.provider_updated", TargetType: audit.TargetAIProvider, TargetID: id, TargetLabel: out.Name, Changes: ch})
	})
	if err == nil {
		s.audit(ctx, a, "ai.provider_updated", slog.String("provider_id", id.String()), slog.Bool("key_changed", key != nil))
	}
	return out, err
}

// DeleteProvider removes a provider and its models; features that used them have no model.
func (s *Service) DeleteProvider(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return err
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		p, _, err := s.d.Repo.GetProvider(ctx, id)
		if err != nil {
			return err
		}
		if err := s.d.Repo.DeleteProvider(ctx, id); err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "ai.provider_deleted", TargetType: audit.TargetAIProvider, TargetID: id, TargetLabel: p.Name})
	})
	if err == nil {
		s.audit(ctx, a, "ai.provider_deleted", slog.String("provider_id", id.String()))
	}
	return err
}

// TestResult is what the "Test" button found.
type TestResult struct {
	OK     bool
	Reason string
	Models []string
}

// MaxListedModels bounds the model names a test returns.
const MaxListedModels = 200

// TestProvider asks the provider for its models with the stored key and keeps the result.
func (s *Service) TestProvider(ctx context.Context, id uuid.UUID) (TestResult, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return TestResult{}, err
	}
	var t Target
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		p, sealed, err := s.d.Repo.GetProvider(ctx, id)
		if err != nil {
			return err
		}
		t, err = s.target(a.TenantID, p, sealed, "")
		return err
	})
	if err != nil {
		return TestResult{}, err
	}
	models, callErr := s.d.LLM.Models(ctx, t)
	res := TestResult{OK: callErr == nil, Models: models}
	if len(res.Models) > MaxListedModels {
		res.Models = res.Models[:MaxListedModels]
	}
	if callErr != nil {
		res.Reason = reasonOf(callErr)
		if res.Reason == "" {
			return TestResult{}, callErr
		}
	}
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		return s.d.Repo.MarkProvider(ctx, id, res.Reason, s.d.Clock.Now())
	}); err != nil {
		return TestResult{}, err
	}
	s.audit(ctx, a, "ai.provider_tested", slog.String("provider_id", id.String()), slog.String("result", resultOf(res.Reason)))
	return res, nil
}

func resultOf(reason string) string {
	if reason == "" {
		return "ok"
	}
	return reason
}

// target opens the key of a provider for a call. It runs in the transaction of ctx but makes
// no network call.
func (s *Service) target(tenant uuid.UUID, p domain.Provider, sealed *SealedKey, model string) (Target, error) {
	t := Target{Kind: p.Kind, BaseURL: p.BaseURL, Model: model}
	if sealed != nil {
		key, err := s.d.Keyring.Open(sealed.Ciphertext, keyAAD(tenant, p.ID), sealed.KeyID)
		if err != nil {
			return Target{}, err
		}
		t.Key = string(key)
	}
	return t, nil
}

// ModelInput is what an admin gives for a model: its name and prices in USD per million
// tokens, in millionths of a dollar.
type ModelInput struct {
	ProviderID        uuid.UUID
	Model             string
	Purpose           domain.Purpose
	InputPriceMicros  int64
	OutputPriceMicros int64
	// MinutePriceMicros is the price of a minute of audio, for an audio model (spec 0054).
	MinutePriceMicros int64
	// Vision says a chat model also takes images (spec 0054).
	Vision bool
}

// MaxPriceMicros is the largest price per million tokens: 999 999 USD.
const MaxPriceMicros = 999_999_999_999

func validateModel(name string, purpose domain.Purpose, in, out, minute int64, vision bool) error {
	var fields []domain.FieldError
	if n := strings.TrimSpace(name); n == "" || len([]rune(n)) > 120 {
		fields = append(fields, domain.FieldError{Field: "model", Code: "invalid"})
	}
	if purpose != domain.PurposeChat && purpose != domain.PurposeEmbedding && purpose != domain.PurposeAudio {
		fields = append(fields, domain.FieldError{Field: "purpose", Code: "invalid"})
	}
	if in < 0 || in > MaxPriceMicros {
		fields = append(fields, domain.FieldError{Field: "input_price_per_mtok", Code: "invalid"})
	}
	if out < 0 || out > MaxPriceMicros {
		fields = append(fields, domain.FieldError{Field: "output_price_per_mtok", Code: "invalid"})
	}
	if minute < 0 || minute > MaxPriceMicros || (minute > 0 && purpose != domain.PurposeAudio) {
		fields = append(fields, domain.FieldError{Field: "price_per_minute", Code: "invalid"})
	}
	if vision && purpose != domain.PurposeChat {
		fields = append(fields, domain.FieldError{Field: "vision", Code: "invalid"})
	}
	if len(fields) > 0 {
		return &domain.ValidationError{Fields: fields}
	}
	return nil
}

// Models lists the company's models.
func (s *Service) Models(ctx context.Context) ([]domain.Model, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return nil, err
	}
	var out []domain.Model
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.ListModels(ctx)
		return err
	})
	return out, err
}

// CreateModel adds a model to a provider of the company.
func (s *Service) CreateModel(ctx context.Context, in ModelInput) (domain.Model, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Model{}, err
	}
	in.Model = strings.TrimSpace(in.Model)
	if err := validateModel(in.Model, in.Purpose, in.InputPriceMicros, in.OutputPriceMicros, in.MinutePriceMicros, in.Vision); err != nil {
		return domain.Model{}, err
	}
	var out domain.Model
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		p, _, err := s.d.Repo.GetProvider(ctx, in.ProviderID)
		if err != nil {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "provider_id", Code: "not_found"}}}
		}
		if (in.Purpose == domain.PurposeEmbedding && !p.Kind.Embeddings()) || (in.Purpose == domain.PurposeAudio && !p.Kind.Audio()) {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "purpose", Code: "unsupported"}}}
		}
		if in.Vision && !p.Kind.Vision() {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "vision", Code: "unsupported"}}}
		}
		out, err = s.d.Repo.InsertModel(ctx, a.TenantID, domain.Model{
			ID: s.d.IDs.New(), ProviderID: in.ProviderID, Model: in.Model, Purpose: in.Purpose,
			InputPriceMicros: in.InputPriceMicros, OutputPriceMicros: in.OutputPriceMicros, MinutePriceMicros: in.MinutePriceMicros,
			Vision: in.Vision,
		}, s.d.Clock.Now())
		if err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "ai.model_created", TargetType: audit.TargetAIModel, TargetID: out.ID, TargetLabel: out.Model,
			Changes: audit.DiffValues(domain.Model{}, out, modelSkip)})
	})
	if err == nil {
		s.audit(ctx, a, "ai.model_created", slog.String("model_id", out.ID.String()))
	}
	return out, err
}

// UpdateModel changes the name, the prices or whether a chat model takes images, at version.
func (s *Service) UpdateModel(ctx context.Context, id uuid.UUID, name *string, inPrice, outPrice, minutePrice *int64, vision *bool, version int32) (domain.Model, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Model{}, err
	}
	var out domain.Model
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		m, err := s.d.Repo.GetModel(ctx, id)
		if err != nil {
			return err
		}
		if m.Version != version {
			return domain.ErrVersion
		}
		before := m
		if name != nil {
			m.Model = strings.TrimSpace(*name)
		}
		if inPrice != nil {
			m.InputPriceMicros = *inPrice
		}
		if outPrice != nil {
			m.OutputPriceMicros = *outPrice
		}
		if minutePrice != nil {
			m.MinutePriceMicros = *minutePrice
		}
		if vision != nil {
			m.Vision = *vision
		}
		if err := validateModel(m.Model, m.Purpose, m.InputPriceMicros, m.OutputPriceMicros, m.MinutePriceMicros, m.Vision); err != nil {
			return err
		}
		if out, err = s.d.Repo.UpdateModel(ctx, m, version, s.d.Clock.Now()); err != nil {
			return err
		}
		if ch := audit.DiffValues(before, out, modelSkip); len(ch) > 0 {
			return audit.Record(ctx, audit.Event{Action: "ai.model_updated", TargetType: audit.TargetAIModel, TargetID: id, TargetLabel: out.Model, Changes: ch})
		}
		return nil
	})
	if err == nil {
		s.audit(ctx, a, "ai.model_updated", slog.String("model_id", id.String()))
	}
	return out, err
}

// DeleteModel removes a model; features that used it have no model.
func (s *Service) DeleteModel(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return err
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		m, err := s.d.Repo.GetModel(ctx, id)
		if err != nil {
			return err
		}
		if err := s.d.Repo.DeleteModel(ctx, id); err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "ai.model_deleted", TargetType: audit.TargetAIModel, TargetID: id, TargetLabel: m.Model})
	})
	if err == nil {
		s.audit(ctx, a, "ai.model_deleted", slog.String("model_id", id.String()))
	}
	return err
}

// Settings returns the company's AI settings.
func (s *Service) Settings(ctx context.Context) (domain.Settings, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Settings{}, err
	}
	var out domain.Settings
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.Settings(ctx, a.TenantID)
		return err
	})
	return out, err
}

// MaxBudgetCents is the largest monthly budget: 9 999 999 999.99 USD fits the column; omni
// takes up to a million.
const MaxBudgetCents = 100_000_000

// SaveSettings writes the settings at version: every chosen model must be of the company and
// of the purpose of its feature.
func (s *Service) SaveSettings(ctx context.Context, in domain.Settings, version int32) (domain.Settings, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Settings{}, err
	}
	var fields []domain.FieldError
	if in.BudgetCents != nil && (*in.BudgetCents < 0 || *in.BudgetCents > MaxBudgetCents) {
		fields = append(fields, domain.FieldError{Field: "monthly_budget_usd", Code: "invalid"})
	}
	if in.DailyCallsPerUser < 0 || in.DailyCallsPerUser > 100000 {
		fields = append(fields, domain.FieldError{Field: "daily_calls_per_user", Code: "invalid"})
	}
	if len(fields) > 0 {
		return domain.Settings{}, &domain.ValidationError{Fields: fields}
	}
	var out domain.Settings
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var fields []domain.FieldError
		for f, id := range in.Models {
			m, err := s.d.Repo.GetModel(ctx, id)
			switch {
			case err != nil:
				fields = append(fields, domain.FieldError{Field: "models." + string(f), Code: "not_found"})
			case m.Purpose != f.Purpose(), f == domain.FeatureVision && !m.Vision:
				fields = append(fields, domain.FieldError{Field: "models." + string(f), Code: "purpose"})
			}
		}
		if len(fields) > 0 {
			return &domain.ValidationError{Fields: fields}
		}
		before, err := s.d.Repo.Settings(ctx, a.TenantID)
		if err != nil {
			return err
		}
		if out, err = s.d.Repo.SaveSettings(ctx, a.TenantID, in, version, s.d.Clock.Now()); err != nil {
			return err
		}
		if ch := audit.DiffValues(before, out, []string{"version", "updated_at", "updated_by"}); len(ch) > 0 {
			if err := audit.Record(ctx, audit.Event{Action: "ai.settings_changed", TargetType: audit.TargetCompany, TargetID: a.TenantID, Changes: ch}); err != nil {
				return err
			}
		}
		if before.Enabled != out.Enabled || !sameBudget(before.BudgetCents, out.BudgetCents) {
			return s.d.Publisher.UsageChanged(ctx)
		}
		return nil
	})
	if err == nil {
		s.audit(ctx, a, "ai.settings_updated", slog.Int("version", int(out.Version)))
	}
	return out, err
}

func sameBudget(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// PromptView is a prompt as the settings show it.
type PromptView struct {
	Key       domain.PromptKey
	Content   string
	Default   string
	Custom    bool
	UpdatedBy *uuid.UUID
}

// Prompts lists every prompt, the company's version where it changed one.
func (s *Service) Prompts(ctx context.Context) ([]PromptView, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return nil, err
	}
	var custom []Prompt
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		custom, err = s.d.Repo.Prompts(ctx)
		return err
	}); err != nil {
		return nil, err
	}
	byKey := make(map[domain.PromptKey]Prompt, len(custom))
	for _, p := range custom {
		byKey[p.Key] = p
	}
	out := make([]PromptView, 0, len(domain.PromptKeys))
	for _, k := range domain.PromptKeys {
		v := PromptView{Key: k, Content: domain.DefaultPrompts[k], Default: domain.DefaultPrompts[k]}
		if p, ok := byKey[k]; ok {
			v.Content, v.Custom, v.UpdatedBy = p.Content, true, p.UpdatedBy
		}
		out = append(out, v)
	}
	return out, nil
}

// PutPrompt changes a prompt of the company.
func (s *Service) PutPrompt(ctx context.Context, key domain.PromptKey, content string) error {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return err
	}
	content = strings.TrimSpace(content)
	if !key.Valid() {
		return domain.ErrNotFound
	}
	if content == "" || len([]rune(content)) > domain.MaxPromptChars {
		return &domain.ValidationError{Fields: []domain.FieldError{{Field: "content", Code: "invalid"}}}
	}
	user := a.UserID
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		old := domain.DefaultPrompts[key]
		custom, err := s.d.Repo.Prompts(ctx)
		if err != nil {
			return err
		}
		for _, p := range custom {
			if p.Key == key {
				old = p.Content
			}
		}
		if err := s.d.Repo.PutPrompt(ctx, a.TenantID, Prompt{Key: key, Content: content, UpdatedBy: &user, UpdatedAt: s.d.Clock.Now()}); err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "ai.prompt_changed", TargetType: audit.TargetAIPrompt, TargetLabel: string(key),
			Changes: []audit.Change{{Field: "content", Old: old, New: content}}})
	})
	if err == nil {
		s.audit(ctx, a, "ai.prompt_updated", slog.String("key", string(key)))
	}
	return err
}

// ResetPrompt goes back to omni's prompt.
func (s *Service) ResetPrompt(ctx context.Context, key domain.PromptKey) error {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return err
	}
	if !key.Valid() {
		return domain.ErrNotFound
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.d.Repo.DeletePrompt(ctx, key); err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "ai.prompt_reset", TargetType: audit.TargetAIPrompt, TargetLabel: string(key)})
	})
	if err == nil {
		s.audit(ctx, a, "ai.prompt_reset", slog.String("key", string(key)))
	}
	return err
}

// prompt is the content of a prompt for the company of ctx's transaction.
func (s *Service) prompt(ctx context.Context, key domain.PromptKey) (string, error) {
	custom, err := s.d.Repo.Prompts(ctx)
	if err != nil {
		return "", err
	}
	for _, p := range custom {
		if p.Key == key {
			return p.Content, nil
		}
	}
	return domain.DefaultPrompts[key], nil
}
