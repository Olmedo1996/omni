// Package app holds the use cases of the privacy module (spec 0066): the company's rules that
// hide sensitive data, and the compiled rules other modules apply before they store a text.
package app

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/privacy/domain"
	"github.com/Olmedo1996/omni/internal/platform/audit"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// RatePolicy limits the test of rules per person (spec 0066 §7): 60 per minute.
const RatePolicy = "privacy_test_user"

// Errors of the use cases.
var (
	ErrVersionConflict = errors.New("privacy: version conflict")
	ErrTextTooLong     = errors.New("privacy: test text too long")
)

// RateLimitedError says the person tests rules too fast.
type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string { return "privacy: rate limited" }

// Actor is the person of the request in their active company.
type Actor struct{ TenantID, UserID uuid.UUID }

// Authorizer checks privacy.manage.
type Authorizer interface {
	Authorize(ctx context.Context) (Actor, error)
}

// TxRunner opens the transaction of the company of ctx (*tx.Runner).
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
}

// Limiter spends one event of a policy for a value (the person).
type Limiter interface {
	Allow(ctx context.Context, policy, value string) (bool, time.Duration)
}

// Settings are the rules of a company. Version is 0 until they are saved once.
type Settings struct {
	Builtins  []string
	Custom    []domain.CustomRule
	Version   int
	UpdatedAt time.Time
}

// Repository is the persistence of the settings, in the transaction of ctx.
type Repository interface {
	// Settings returns found false without a row.
	Settings(ctx context.Context) (st Settings, found bool, err error)
	// Save returns ok false when the version moved.
	Save(ctx context.Context, builtins []string, custom []domain.CustomRule, version int, by uuid.UUID, now time.Time) (Settings, bool, error)
}

// Deps are the ports of the use cases.
type Deps struct {
	Auth    Authorizer
	Tx      TxRunner
	Repo    Repository
	Reviews ReviewRepository
	// Retention keeps the company's retention (spec 0085).
	Retention RetentionRepository
	Limiter   Limiter
	Clock     clock.Clock
	IDs       id.Generator
	Logger    *slog.Logger
}

// Service runs the use cases. It keeps the compiled rules of each company until they change.
type Service struct {
	d          Deps
	cache      sync.Map // tenant uuid.UUID -> cached
	review     ReviewSource
	reviewJobs ReviewEnqueuer
	retention  RetentionTarget
}

type cached struct {
	version int
	rules   *domain.Ruleset
}

// NewService builds the service.
func NewService(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Service{d: d}
}

// Defaults are the settings of a company that never saved them: only cards.
func Defaults() Settings {
	return Settings{Builtins: slices.Clone(domain.DefaultBuiltins), Custom: []domain.CustomRule{}}
}

// GetSettings returns the rules of the company.
func (s *Service) GetSettings(ctx context.Context) (Settings, error) {
	if _, err := s.d.Auth.Authorize(ctx); err != nil {
		return Settings{}, err
	}
	var out Settings
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.settings(ctx)
		return err
	})
	return out, err
}

func (s *Service) settings(ctx context.Context) (Settings, error) {
	st, found, err := s.d.Repo.Settings(ctx)
	if err != nil {
		return Settings{}, err
	}
	if !found {
		return Defaults(), nil
	}
	return st, nil
}

// SaveSettings validates and stores the rules at version. A company rule without id gets one.
func (s *Service) SaveSettings(ctx context.Context, in Settings) (Settings, error) {
	a, err := s.d.Auth.Authorize(ctx)
	if err != nil {
		return Settings{}, err
	}
	builtins := normalizeBuiltins(in.Builtins)
	custom := make([]domain.CustomRule, len(in.Custom))
	for i, c := range in.Custom {
		if c.ID == "" {
			c.ID = s.d.IDs.New().String()
		}
		custom[i] = c
	}
	if _, err := domain.Compile(builtins, custom); err != nil {
		return Settings{}, err
	}
	var out Settings
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		before, err := s.settings(ctx)
		if err != nil {
			return err
		}
		if before.Version != in.Version {
			return ErrVersionConflict
		}
		st, ok, err := s.d.Repo.Save(ctx, builtins, custom, in.Version, a.UserID, s.d.Clock.Now())
		if err != nil {
			return err
		}
		if !ok {
			return ErrVersionConflict
		}
		out = st
		changes := changesOf(before, st)
		if len(changes) == 0 {
			return nil
		}
		// Which rules, never the patterns: a pattern can hold the data it hides.
		return audit.Record(ctx, audit.Event{Action: "privacy.settings_changed", TargetType: audit.TargetCompany, TargetID: a.TenantID, Changes: changes})
	})
	if err == nil {
		s.cache.Delete(a.TenantID)
	}
	return out, err
}

func normalizeBuiltins(in []string) []string {
	out := []string{}
	for _, b := range domain.Builtins {
		if slices.Contains(in, b) {
			out = append(out, b)
		}
	}
	for _, b := range in {
		if !slices.Contains(domain.Builtins, b) {
			out = append(out, b) // Compile refuses it
		}
	}
	return out
}

func changesOf(before, after Settings) []audit.Change {
	var out []audit.Change
	if !slices.Equal(before.Builtins, after.Builtins) {
		out = append(out, audit.Change{Field: "rules", Old: before.Builtins, New: after.Builtins})
	}
	names := func(cs []domain.CustomRule) []string {
		n := make([]string, len(cs))
		for i, c := range cs {
			n[i] = c.Name
		}
		return n
	}
	changed := len(before.Custom) != len(after.Custom)
	for i := 0; !changed && i < len(before.Custom); i++ {
		changed = before.Custom[i] != after.Custom[i]
	}
	if changed {
		out = append(out, audit.Change{Field: "custom_rules", Old: names(before.Custom), New: names(after.Custom)})
	}
	return out
}

// Test applies the given rules to text without storing anything (spec 0066 §7).
func (s *Service) Test(ctx context.Context, text string, builtins []string, custom []domain.CustomRule) (string, []string, error) {
	a, err := s.d.Auth.Authorize(ctx)
	if err != nil {
		return "", nil, err
	}
	if s.d.Limiter != nil {
		if ok, retry := s.d.Limiter.Allow(ctx, RatePolicy, a.UserID.String()); !ok {
			return "", nil, &RateLimitedError{RetryAfter: retry}
		}
	}
	if utf8.RuneCountInString(text) > domain.MaxTestTextRunes {
		return "", nil, ErrTextTooLong
	}
	rs, err := domain.Compile(normalizeBuiltins(builtins), custom)
	if err != nil {
		return "", nil, err
	}
	out, kinds := rs.Apply(text)
	return out, kinds, nil
}

// Rules are the compiled rules of the company of ctx, read in the transaction of ctx. They are
// compiled again only when the settings change.
func (s *Service) Rules(ctx context.Context) (*domain.Ruleset, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, ptenancy.ErrNoTenant
	}
	st, err := s.settings(ctx)
	if err != nil {
		return nil, err
	}
	if c, ok := s.cache.Load(tenant); ok && c.(cached).version == st.Version {
		return c.(cached).rules, nil
	}
	rs, err := domain.Compile(st.Builtins, st.Custom)
	if err != nil {
		// Stored rules were valid when saved; a rule this version refuses is skipped, never
		// the whole set.
		s.d.Logger.LogAttrs(ctx, slog.LevelError, "privacy: stored rules do not compile", slog.String("tenant_id", tenant.String()))
		if rs, err = domain.Compile(st.Builtins, nil); err != nil {
			return nil, err
		}
	}
	s.cache.Store(tenant, cached{version: st.Version, rules: rs})
	return rs, nil
}
