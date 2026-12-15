package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/channels/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Windows of the diagnostics (spec 0017 §4).
const (
	SummaryWindow = 24 * time.Hour
	StaleAfter    = 15 * time.Minute
	DefaultLimit  = 50
	MaxLimit      = 100
)

// Inboxes is what diagnostics needs of the inboxes module (adapted by bootstrap). It runs in
// the transaction of ctx and returns ErrInboxNotFound for an inbox of another company.
type Inboxes interface {
	ConnectionOf(ctx context.Context, inbox uuid.UUID) (uuid.UUID, error)
}

// Authorizer checks the permission to manage inboxes; its errors are returned as they come.
type Authorizer interface {
	Manage(ctx context.Context) error
}

// ReceiptRow is a receipt as listed: no event, so no personal data.
type ReceiptRow struct {
	ID              uuid.UUID
	Kind            string
	Status          string
	Outcome         string
	ProviderEventID string
	ReceivedAt      time.Time
	ProcessedAt     *time.Time
	ReplayCount     int32
}

// Summary is the counters of the window and the last receipt ever.
type Summary struct {
	Pending, Processed, Discarded, Failed, StalePending int64
	LastReceivedAt                                      *time.Time
}

// ListQuery filters and pages the receipts of a connection.
type ListQuery struct {
	Status string
	After  *Cursor
	Limit  int
}

// Cursor is the position after the last row of a page.
type Cursor struct {
	ReceivedAt time.Time
	ID         uuid.UUID
}

// DiagnosticsRepo is the persistence of diagnostics, in the transaction of the context.
type DiagnosticsRepo interface {
	Summary(ctx context.Context, connection uuid.UUID, since, staleBefore time.Time) (Summary, error)
	List(ctx context.Context, connection uuid.UUID, q ListQuery) ([]ReceiptRow, error)
	// Replay sets a failed receipt back to pending and returns its new replay count. It returns domain.ErrReceiptNotFound when
	// the connection has no such receipt and domain.ErrReceiptNotReplayable when it is not failed.
	Replay(ctx context.Context, connection, receipt uuid.UUID) (int32, error)
}

// ReplayEnqueuer inserts the job of a replay, in the transaction of ctx.
type ReplayEnqueuer interface {
	EnqueueReplay(ctx context.Context, tenantID, receiptID uuid.UUID, n int32) error
}

// Diagnostics is the result of GET .../webhooks.
type Diagnostics struct {
	Health  string
	Summary Summary
	Items   []ReceiptRow
	Next    string
}

var validStatuses = map[string]bool{
	"": true, domain.ReceiptPending: true, domain.ReceiptProcessed: true,
	domain.ReceiptDiscarded: true, domain.ReceiptFailed: true,
}

func (s *Service) manage(ctx context.Context) error {
	if s.d.Auth == nil || s.d.Inboxes == nil || s.d.Diag == nil || s.d.Replays == nil {
		return domain.ErrUnavailable
	}
	return s.d.Auth.Manage(ctx)
}

// Diagnostics returns the health, the counters and one page of receipts of an inbox.
func (s *Service) Diagnostics(ctx context.Context, inbox uuid.UUID, status, cursor string, limit int) (Diagnostics, error) {
	if err := s.manage(ctx); err != nil {
		return Diagnostics{}, err
	}
	if !validStatuses[status] {
		return Diagnostics{}, domain.ErrInvalidFilter
	}
	after, err := decodeCursor(cursor)
	if err != nil {
		return Diagnostics{}, err
	}
	if limit <= 0 {
		limit = DefaultLimit
	}
	limit = min(limit, MaxLimit)
	var out Diagnostics
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		conn, err := s.d.Inboxes.ConnectionOf(ctx, inbox)
		if err != nil {
			return err
		}
		now := s.d.Clock.Now()
		if out.Summary, err = s.d.Diag.Summary(ctx, conn, now.Add(-SummaryWindow), now.Add(-StaleAfter)); err != nil {
			return err
		}
		rows, err := s.d.Diag.List(ctx, conn, ListQuery{Status: status, After: after, Limit: limit + 1})
		if err != nil {
			return err
		}
		if len(rows) > limit {
			rows = rows[:limit]
			out.Next = encodeCursor(Cursor{ReceivedAt: rows[limit-1].ReceivedAt, ID: rows[limit-1].ID})
		}
		out.Items = rows
		return nil
	})
	if err != nil {
		return Diagnostics{}, err
	}
	out.Health = health(out.Summary)
	return out, nil
}

func health(s Summary) string {
	switch {
	case s.LastReceivedAt == nil:
		return domain.HealthWaiting
	case s.Failed > 0:
		return domain.HealthFailing
	case s.StalePending > 0:
		return domain.HealthBacklog
	}
	return domain.HealthHealthy
}

// Replay puts a failed receipt back in the queue. The state change and the job commit
// together; the job is unique per receipt, and a second concurrent call sees no failed row.
func (s *Service) Replay(ctx context.Context, inbox, receipt uuid.UUID) error {
	if err := s.manage(ctx); err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		conn, err := s.d.Inboxes.ConnectionOf(ctx, inbox)
		if err != nil {
			return err
		}
		n, err := s.d.Diag.Replay(ctx, conn, receipt)
		if err != nil {
			return err
		}
		tenant, ok := ptenancy.TenantID(ctx)
		if !ok {
			return ptenancy.ErrNoTenant
		}
		return s.d.Replays.EnqueueReplay(ctx, tenant, receipt, n)
	})
}

func encodeCursor(c Cursor) string {
	b, _ := json.Marshal(struct {
		T time.Time `json:"t"`
		I uuid.UUID `json:"i"`
	}{c.ReceivedAt, c.ID})
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(s string) (*Cursor, error) {
	if s == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, domain.ErrInvalidCursor
	}
	var v struct {
		T time.Time `json:"t"`
		I uuid.UUID `json:"i"`
	}
	if err := json.Unmarshal(b, &v); err != nil || v.I == uuid.Nil {
		return nil, domain.ErrInvalidCursor
	}
	return &Cursor{ReceivedAt: v.T, ID: v.I}, nil
}

// ReceiptSummaryTx returns the receipt counters of a connection of the company, in the
// transaction of ctx, for the health of connections (spec 0023). No permission check: the
// caller is a job or a module that already checked.
func (s *Service) ReceiptSummaryTx(ctx context.Context, connection uuid.UUID) (Summary, error) {
	now := s.d.Clock.Now()
	return s.d.Diag.Summary(ctx, connection, now.Add(-SummaryWindow), now.Add(-StaleAfter))
}
