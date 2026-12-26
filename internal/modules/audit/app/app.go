// Package app holds the use cases of reading the audit log (spec 0050): the list, the CSV
// export and the daily retention purge.
package app

import (
	"bytes"
	"context"
	"log/slog"
	"sort"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/audit/domain"
	"github.com/Olmedo1996/omni/internal/platform/audit"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// PolicyRead is the rate limit policy of reading the log, per person.
const PolicyRead = "audit_read"

// Auth checks audit.read and returns who reads.
type Auth interface {
	Read(ctx context.Context) (uuid.UUID, error)
}

// Tx runs transactions.
type Tx interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// Repo reads and purges the log in the transaction of ctx.
type Repo interface {
	List(ctx context.Context, f domain.Filter, after *domain.Cursor, limit int) ([]domain.Entry, error)
	Purge(ctx context.Context, before time.Time, batch int) (int64, error)
	TenantIDs(ctx context.Context) ([]uuid.UUID, error)
}

// RateLimiter spends one event of a policy for a value.
type RateLimiter interface {
	Allow(ctx context.Context, policy, value string) (bool, time.Duration)
}

// Deps are what the service needs.
type Deps struct {
	Auth    Auth
	Tx      Tx
	Repo    Repo
	Limiter RateLimiter
	// Retention is how long entries are kept.
	Retention time.Duration
	Now       func() time.Time
	Logger    *slog.Logger
}

// Service is the use cases.
type Service struct{ d Deps }

var purged = func() metric.Int64Counter {
	c, _ := otel.Meter("omni/audit").Int64Counter("omni.audit.purged", metric.WithDescription("Audit log entries deleted by retention."))
	return c
}()

// New returns the service.
func New(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.Retention <= 0 {
		d.Retention = domain.Retention(0)
	}
	return &Service{d: d}
}

// Page is one page of the list.
type Page struct {
	Items []domain.Entry
	Next  *domain.Cursor
}

func (s *Service) allow(ctx context.Context) error {
	user, err := s.d.Auth.Read(ctx)
	if err != nil {
		return err
	}
	if s.d.Limiter != nil {
		if ok, retry := s.d.Limiter.Allow(ctx, PolicyRead, user.String()); !ok {
			return &domain.RateLimitedError{RetryAfter: retry}
		}
	}
	return nil
}

// List is a page of the log, newest first.
func (s *Service) List(ctx context.Context, f domain.Filter, cursor string, limit int) (Page, error) {
	if err := s.allow(ctx); err != nil {
		return Page{}, err
	}
	if err := f.Validate(audit.Actions); err != nil {
		return Page{}, err
	}
	var after *domain.Cursor
	if cursor != "" {
		c, err := domain.DecodeCursor(cursor)
		if err != nil {
			return Page{}, err
		}
		after = &c
	}
	limit = domain.Limit(limit)
	var out Page
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		items, err := s.d.Repo.List(ctx, f, after, limit+1)
		if err != nil {
			return err
		}
		if len(items) > limit {
			items = items[:limit]
			last := items[limit-1]
			out.Next = &domain.Cursor{At: last.At, ID: last.ID}
		}
		out.Items = items
		return nil
	})
	return out, err
}

// Export is the filtered log as CSV, newest first, at most domain.MaxExport rows.
func (s *Service) Export(ctx context.Context, f domain.Filter) ([]byte, error) {
	if err := s.allow(ctx); err != nil {
		return nil, err
	}
	if err := f.Validate(audit.Actions); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	w, err := domain.NewCSVWriter(&buf)
	if err != nil {
		return nil, err
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		items, err := s.d.Repo.List(ctx, f, nil, domain.MaxExport)
		if err != nil {
			return err
		}
		for _, e := range items {
			if err := w.Write(e); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := w.Flush(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Action is one kind of entry with the type of its target.
type Action struct{ Action, TargetType string }

// Actions are every kind of entry, sorted.
func (s *Service) Actions(ctx context.Context) ([]Action, error) {
	if _, err := s.d.Auth.Read(ctx); err != nil {
		return nil, err
	}
	out := make([]Action, 0, len(audit.Actions))
	for a, t := range audit.Actions {
		out = append(out, Action{Action: a, TargetType: t})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Action < out[j].Action })
	return out, nil
}

// purgeBatch is the rows deleted per statement: a long log goes in short transactions.
const purgeBatch = 5000

// Purge deletes, in every company, the entries older than the retention.
func (s *Service) Purge(ctx context.Context) (int64, error) {
	var tenants []uuid.UUID
	if err := s.d.Tx.WithoutTenant(ctx, "audit: list companies to purge the log", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	}); err != nil {
		return 0, err
	}
	before := s.d.Now().Add(-s.d.Retention)
	var total int64
	for _, t := range tenants {
		for {
			var n int64
			if err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
				var err error
				n, err = s.d.Repo.Purge(ctx, before, purgeBatch)
				return err
			}); err != nil {
				return total, err
			}
			total += n
			purged.Add(ctx, n)
			if n < purgeBatch {
				break
			}
		}
	}
	if total > 0 {
		s.d.Logger.InfoContext(ctx, "audit log purged", slog.String("event", "audit.purged"), slog.Int64("rows", total))
	}
	return total, nil
}
