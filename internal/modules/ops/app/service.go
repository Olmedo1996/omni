// Package app holds the use cases of the operator checks of spec 0047: run the checks,
// save their state and queue one alert email per change, record backups and show the
// status. Everything is global: no company is read.
package app

import (
	"context"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/ops/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
)

// Repo reads the facts and keeps the state of the checks.
type Repo interface {
	// Lock serializes the checks of the installation until the transaction ends.
	Lock(ctx context.Context) error
	Facts(ctx context.Context, now time.Time) (domain.Facts, error)
	Alerts(ctx context.Context) (map[string]domain.Alert, error)
	SaveAlert(ctx context.Context, a domain.Alert) error
	SaveBackup(ctx context.Context, b domain.Backup) error
}

// Alerter queues an alert email in the transaction of ctx.
type Alerter interface {
	QueueAlert(ctx context.Context, check string, kind domain.Kind, detail string) error
}

// Tx opens global transactions.
type Tx interface {
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// Deps are what the service needs. Alerter is nil when no OPS_ALERT_EMAIL is set: the
// checks still run and are saved, and no email goes out.
type Deps struct {
	Repo    Repo
	Alerter Alerter
	Tx      Tx
	Clock   clock.Clock
	Logger  *slog.Logger
}

// Service runs the use cases.
type Service struct{ d Deps }

// NewService returns the service.
func NewService(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Service{d: d}
}

var (
	meter      = otel.Meter("github.com/Olmedo1996/omni/internal/modules/ops")
	failing, _ = meter.Int64Gauge("omni.ops.check_failing",
		metric.WithDescription("1 while a check of the installation fails, by check (spec 0047 §10)."))
	alertsSent, _ = meter.Int64Counter("omni.ops.alerts_sent",
		metric.WithDescription("Alert emails queued for the operator, by check and kind (spec 0047 §10)."))
)

// Check runs every check, saves its state and queues the emails of the changes. Two runs at
// once wait for each other: a change sends one email.
func (s *Service) Check(ctx context.Context) ([]domain.Result, error) {
	var results []domain.Result
	err := s.d.Tx.WithoutTenant(ctx, "ops.check", func(ctx context.Context) error {
		if err := s.d.Repo.Lock(ctx); err != nil {
			return err
		}
		now := s.d.Clock.Now()
		alerts, err := s.d.Repo.Alerts(ctx)
		if err != nil {
			return err
		}
		facts, err := s.d.Repo.Facts(ctx, now)
		if err != nil {
			return err
		}
		results = domain.Evaluate(facts, firstSeen(alerts, now), now)
		for _, r := range results {
			var prev *domain.Alert
			if a, ok := alerts[r.Name]; ok {
				prev = &a
			}
			next, kind := domain.Decide(prev, r, now)
			if kind != "" && s.d.Alerter != nil {
				if err := s.d.Alerter.QueueAlert(ctx, r.Name, kind, r.Detail); err != nil {
					return err
				}
				next.LastSentAt = &now
				alertsSent.Add(ctx, 1, metric.WithAttributes(attribute.String("check", r.Name), attribute.String("kind", string(kind))))
			}
			if prev == nil || prev.State != next.State {
				s.d.Logger.InfoContext(ctx, "ops check changed", slog.String("check", r.Name), slog.String("state", string(next.State)))
			}
			if err := s.d.Repo.SaveAlert(ctx, next); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, r := range results {
		v := int64(0)
		if r.State == domain.StateFailing {
			v = 1
		}
		failing.Record(ctx, v, metric.WithAttributes(attribute.String("check", r.Name)))
	}
	return results, nil
}

// Status evaluates the checks now without saving anything (omni ops status).
func (s *Service) Status(ctx context.Context) ([]domain.Result, error) {
	var results []domain.Result
	err := s.d.Tx.WithoutTenant(ctx, "ops.status", func(ctx context.Context) error {
		now := s.d.Clock.Now()
		alerts, err := s.d.Repo.Alerts(ctx)
		if err != nil {
			return err
		}
		facts, err := s.d.Repo.Facts(ctx, now)
		if err != nil {
			return err
		}
		results = domain.Evaluate(facts, firstSeen(alerts, now), now)
		return nil
	})
	return results, err
}

// RecordBackup saves the result of a backup.sh run.
func (s *Service) RecordBackup(ctx context.Context, ok bool, bytes int64) error {
	return s.d.Tx.WithoutTenant(ctx, "ops.backup", func(ctx context.Context) error {
		return s.d.Repo.SaveBackup(ctx, domain.Backup{At: s.d.Clock.Now(), OK: ok, Bytes: bytes})
	})
}

// firstSeen is when the checks first ran on this installation, or now: the oldest Since of
// the saved checks (a check that stays ok keeps the Since of its first run).
func firstSeen(alerts map[string]domain.Alert, now time.Time) time.Time {
	t := now
	for _, a := range alerts {
		if a.Since.Before(t) {
			t = a.Since
		}
	}
	return t
}
