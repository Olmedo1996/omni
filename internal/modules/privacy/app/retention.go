package app

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/privacy/domain"
	"github.com/Olmedo1996/omni/internal/platform/audit"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// RetentionSettings is the company's retention as saved. Version is 0 until it is saved once.
type RetentionSettings struct {
	domain.Retention
	Version           int
	LastRunAt         *time.Time
	LastConversations int
	LastFiles         int
}

// RetentionRepository keeps the retention, in the transaction of ctx.
type RetentionRepository interface {
	Retention(ctx context.Context) (RetentionSettings, error)
	SaveRetention(ctx context.Context, r domain.Retention, version int, by uuid.UUID, now time.Time) (RetentionSettings, bool, error)
	RecordRetentionRun(ctx context.Context, conversations, files int, now time.Time) error
	TenantIDs(ctx context.Context) ([]uuid.UUID, error)
}

// RetentionTarget deletes what the retention takes: the conversations module, wired in
// bootstrap. Each call runs as the system in the company of ctx, in its own transaction.
type RetentionTarget interface {
	RetentionCounts(ctx context.Context, convBefore, filesBefore *time.Time, keepTag string) (int64, int64, error)
	PurgeResolved(ctx context.Context, before time.Time, keepTag string, limit int) (int, error)
	ExpireFiles(ctx context.Context, before time.Time, keepTag string, limit int) (int, error)
}

// TxGlobal runs a transaction without a company, for the list of companies.
type TxGlobal interface {
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// RetentionBatch is what one call deletes; a run repeats it up to RetentionRounds times.
const (
	RetentionBatch  = 500
	RetentionRounds = 20
)

// UseRetention connects the module that deletes what the retention takes.
func (s *Service) UseRetention(t RetentionTarget) { s.retention = t }

// GetRetention is the company's retention (privacy.manage).
func (s *Service) GetRetention(ctx context.Context) (RetentionSettings, error) {
	if _, err := s.d.Auth.Authorize(ctx); err != nil {
		return RetentionSettings{}, err
	}
	var out RetentionSettings
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Retention.Retention(ctx)
		return err
	})
	return out, err
}

// SaveRetention changes the company's retention (privacy.manage). It takes effect with the next
// daily run and is in the audit log.
func (s *Service) SaveRetention(ctx context.Context, r domain.Retention, version int) (RetentionSettings, error) {
	a, err := s.d.Auth.Authorize(ctx)
	if err != nil {
		return RetentionSettings{}, err
	}
	r, err = r.Normalize()
	if err != nil {
		return RetentionSettings{}, err
	}
	var out RetentionSettings
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		before, err := s.d.Retention.Retention(ctx)
		if err != nil {
			return err
		}
		if before.Version != version {
			return ErrVersionConflict
		}
		st, ok, err := s.d.Retention.SaveRetention(ctx, r, version, a.UserID, s.d.Clock.Now())
		if err != nil {
			return err
		}
		if !ok {
			return ErrVersionConflict
		}
		out = st
		if before.Retention == st.Retention {
			return nil
		}
		return audit.Record(ctx, audit.Event{
			Action: "privacy.retention_changed", TargetType: audit.TargetCompany, TargetID: a.TenantID,
			Changes: []audit.Change{
				{Field: "conversations_days", Old: strconv.Itoa(before.ConversationDays), New: strconv.Itoa(st.ConversationDays)},
				{Field: "files_days", Old: strconv.Itoa(before.FileDays), New: strconv.Itoa(st.FileDays)},
				{Field: "keep_tag", Old: before.KeepTag, New: st.KeepTag},
			},
		})
	})
	return out, err
}

// PreviewRetention says what r would delete if it ran now (privacy.manage); it changes nothing.
func (s *Service) PreviewRetention(ctx context.Context, r domain.Retention) (conversations, files int64, err error) {
	if _, err := s.d.Auth.Authorize(ctx); err != nil {
		return 0, 0, err
	}
	if r, err = r.Normalize(); err != nil {
		return 0, 0, err
	}
	if s.retention == nil {
		return 0, 0, nil
	}
	convBefore, filesBefore := cutoffs(r, s.d.Clock.Now())
	return s.retention.RetentionCounts(ctx, convBefore, filesBefore, r.KeepTag)
}

func cutoffs(r domain.Retention, now time.Time) (conv, files *time.Time) {
	day := 24 * time.Hour
	if r.ConversationDays > 0 {
		t := now.Add(-time.Duration(r.ConversationDays) * day)
		conv = &t
	}
	if r.FileDays > 0 {
		t := now.Add(-time.Duration(r.FileDays) * day)
		files = &t
	}
	return conv, files
}

// RunRetention deletes, company by company, what each retention takes (spec 0085 §6). It is
// the daily job. A company with much to delete goes on the next day: each run stops after
// RetentionRounds batches of each kind.
func (s *Service) RunRetention(ctx context.Context) error {
	g, ok := s.d.Tx.(TxGlobal)
	if !ok || s.retention == nil {
		return errors.New("privacy: retention cannot run in this process")
	}
	var tenants []uuid.UUID
	if err := g.WithoutTenant(ctx, "privacy: list companies for retention", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Retention.TenantIDs(ctx)
		return err
	}); err != nil {
		return err
	}
	var errs []error
	for _, t := range tenants {
		if err := s.runRetention(ptenancy.WithTenantID(ctx, t), t); err != nil {
			s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "retention failed", slog.String("tenant_id", t.String()), slog.String("error", err.Error()))
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Service) runRetention(ctx context.Context, tenant uuid.UUID) error {
	var r RetentionSettings
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		r, err = s.d.Retention.Retention(ctx)
		return err
	}); err != nil || !r.On() {
		return err
	}
	convBefore, filesBefore := cutoffs(r.Retention, s.d.Clock.Now())
	conversations, files := 0, 0
	var runErr error
	for i := 0; filesBefore != nil && i < RetentionRounds; i++ {
		n, err := s.retention.ExpireFiles(ctx, *filesBefore, r.KeepTag, RetentionBatch)
		files += n
		if err != nil {
			runErr = err
			break
		}
		if n < RetentionBatch {
			break
		}
	}
	for i := 0; convBefore != nil && runErr == nil && i < RetentionRounds; i++ {
		n, err := s.retention.PurgeResolved(ctx, *convBefore, r.KeepTag, RetentionBatch)
		conversations += n
		if err != nil {
			runErr = err
			break
		}
		if n < RetentionBatch {
			break
		}
	}
	// What went is recorded even when a batch failed: it is gone either way.
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.d.Retention.RecordRetentionRun(ctx, conversations, files, s.d.Clock.Now()); err != nil {
			return err
		}
		if conversations == 0 && files == 0 {
			return nil
		}
		return audit.Record(audit.WithActor(ctx, audit.System), audit.Event{
			Action: "privacy.retention_ran", TargetType: audit.TargetCompany, TargetID: tenant,
			Changes: []audit.Change{
				{Field: "conversations", New: strconv.Itoa(conversations)},
				{Field: "messages_without_files", New: strconv.Itoa(files)},
			},
		})
	})
	return errors.Join(runErr, err)
}
