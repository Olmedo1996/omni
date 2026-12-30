// Package postgres implements the calls persistence port with sqlc. Every method runs in the
// transaction of the context (tx.From), so row level security applies.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Olmedo1996/omni/internal/modules/calls/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/calls/app"
	"github.com/Olmedo1996/omni/internal/modules/calls/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

// Repo is the calls repository.
type Repo struct{}

var _ app.Repository = Repo{}

func run[T any](ctx context.Context, what string, fn func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (T, error)) (T, error) {
	var zero T
	t, err := tx.From(ctx)
	if err != nil {
		return zero, err
	}
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return zero, ptenancy.ErrNoTenant
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	v, err := fn(ctx, sqlcgen.New(t), tenant)
	var pg *pgconn.PgError
	switch {
	case err == nil:
		return v, nil
	case errors.Is(err, pgx.ErrNoRows):
		return v, domain.ErrNotFound
	case errors.As(err, &pg) && pg.Code == "23505" && (pg.ConstraintName == "calls_one_per_agent" || pg.ConstraintName == "calls_one_outbound_per_agent"):
		return v, domain.ErrAgentBusy
	}
	return v, fmt.Errorf("calls: %s: %w", what, err)
}

func text(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func toSettings(r sqlcgen.InboxCallSetting) domain.Settings {
	return domain.Settings{InboxID: r.InboxID, Enabled: r.Enabled, MissedMessage: deref(r.MissedMessage), UseInboxHours: r.UseInboxHours,
		CallbackPermission: r.CallbackPermission, PermissionText: deref(r.PermissionText), Record: r.Record, Transcribe: r.Transcribe,
		Version: int(r.Version), UpdatedAt: r.UpdatedAt}
}

func toCall(r sqlcgen.Call) domain.Call {
	c := domain.Call{ID: r.ID, InboxID: r.InboxID, ConversationID: r.ConversationID, Provider: r.Provider, ProviderCallID: r.ProviderCallID,
		Direction: r.Direction, Status: domain.Status(r.Status), Reason: domain.Reason(deref(r.EndReason)), StartedBy: r.StartedBy,
		AcceptedBy: r.AcceptedBy, RingingAt: r.RingingAt, AnsweredAt: r.AnsweredAt, EndedAt: r.EndedAt, SDPOffer: deref(r.SdpOffer),
		SDPAnswer: deref(r.SdpAnswer),
		ErrorCode: deref(r.ErrorCode), Record: r.Record, Recording: domain.RecordingState(deref(r.RecordingState)),
		RecordingType: deref(r.RecordingType), RecordingBytes: r.RecordingBytes, CreatedAt: r.CreatedAt}
	if r.DurationSeconds.Valid {
		d := int(r.DurationSeconds.Int32)
		c.Duration = &d
	}
	return c
}

func calls(rows []sqlcgen.Call) []domain.Call {
	out := make([]domain.Call, len(rows))
	for i, r := range rows {
		out[i] = toCall(r)
	}
	return out
}

func duration(d *int) pgtype.Int4 {
	if d == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(*d), Valid: true} //nolint:gosec // at most a day of seconds
}

// Settings implements app.Repository.
func (Repo) Settings(ctx context.Context, inbox uuid.UUID) (domain.Settings, bool, error) {
	r, err := run(ctx, "get settings", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.InboxCallSetting, error) {
		return q.GetCallSettings(ctx, sqlcgen.GetCallSettingsParams{TenantID: tenant, InboxID: inbox})
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Settings{InboxID: inbox}, false, nil
	}
	return toSettings(r), err == nil, err
}

// SaveSettings implements app.Repository.
func (Repo) SaveSettings(ctx context.Context, s domain.Settings, version int, by uuid.UUID, now time.Time) (domain.Settings, bool, error) {
	r, err := run(ctx, "save settings", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.InboxCallSetting, error) {
		return q.SaveCallSettings(ctx, sqlcgen.SaveCallSettingsParams{TenantID: tenant, InboxID: s.InboxID, Enabled: s.Enabled,
			MissedMessage: text(s.MissedMessage), UseInboxHours: s.UseInboxHours, CallbackPermission: s.CallbackPermission,
			PermissionText: text(s.PermissionText), Record: s.Record, Transcribe: s.Transcribe, UpdatedBy: &by, Now: now,
			Version: int32(version)}) //nolint:gosec // a small counter
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Settings{}, false, nil
	}
	return toSettings(r), err == nil, err
}

// AcceptingCalls implements app.Repository.
func (Repo) AcceptingCalls(ctx context.Context, users []uuid.UUID) ([]uuid.UUID, error) {
	return run(ctx, "accepting calls", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]uuid.UUID, error) {
		return q.AcceptingCalls(ctx, sqlcgen.AcceptingCallsParams{TenantID: tenant, Users: users})
	})
}

// AcceptsCalls implements app.Repository.
func (Repo) AcceptsCalls(ctx context.Context, user uuid.UUID) (bool, error) {
	return run(ctx, "agent call setting", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (bool, error) {
		return q.GetAgentCallSetting(ctx, sqlcgen.GetAgentCallSettingParams{TenantID: tenant, UserID: user})
	})
}

// SetAcceptsCalls implements app.Repository.
func (Repo) SetAcceptsCalls(ctx context.Context, user uuid.UUID, accepts bool, now time.Time) error {
	_, err := run(ctx, "save agent call setting", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.SaveAgentCallSetting(ctx, sqlcgen.SaveAgentCallSettingParams{TenantID: tenant, UserID: user, AcceptsCalls: accepts, Now: now})
	})
	return err
}

// InsertCall implements app.Repository.
func (Repo) InsertCall(ctx context.Context, c domain.Call, now time.Time) (domain.Call, bool, error) {
	r, err := run(ctx, "insert call", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Call, error) {
		return q.InsertCall(ctx, sqlcgen.InsertCallParams{TenantID: tenant, ID: c.ID, InboxID: c.InboxID, ConversationID: c.ConversationID,
			Provider: c.Provider, ProviderCallID: c.ProviderCallID, Direction: c.Direction, Status: string(c.Status),
			EndReason: text(string(c.Reason)), StartedBy: c.StartedBy, RingingAt: c.RingingAt, EndedAt: c.EndedAt,
			DurationSeconds: duration(c.Duration), SdpOffer: text(c.SDPOffer), ErrorCode: text(c.ErrorCode), Now: now})
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Call{}, false, nil
	}
	return toCall(r), err == nil, err
}

// Call implements app.Repository.
func (Repo) Call(ctx context.Context, id uuid.UUID, lock bool) (domain.Call, error) {
	r, err := run(ctx, "get call", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Call, error) {
		if lock {
			return q.LockCall(ctx, sqlcgen.LockCallParams{TenantID: tenant, ID: id})
		}
		return q.GetCall(ctx, sqlcgen.GetCallParams{TenantID: tenant, ID: id})
	})
	return toCall(r), err
}

// LockByProvider implements app.Repository.
func (Repo) LockByProvider(ctx context.Context, inbox uuid.UUID, providerID string) (domain.Call, error) {
	r, err := run(ctx, "call by provider id", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Call, error) {
		return q.LockCallByProvider(ctx, sqlcgen.LockCallByProviderParams{TenantID: tenant, InboxID: inbox, ProviderCallID: providerID})
	})
	return toCall(r), err
}

// Busy implements app.Repository.
func (Repo) Busy(ctx context.Context, users []uuid.UUID) ([]uuid.UUID, error) {
	return run(ctx, "busy agents", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]uuid.UUID, error) {
		return q.BusyAgents(ctx, sqlcgen.BusyAgentsParams{TenantID: tenant, Users: users})
	})
}

// InsertRing implements app.Repository.
func (Repo) InsertRing(ctx context.Context, call, user uuid.UUID, now time.Time) error {
	_, err := run(ctx, "insert ring", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.InsertRing(ctx, sqlcgen.InsertRingParams{TenantID: tenant, CallID: call, UserID: user, Now: now})
	})
	return err
}

// Rings implements app.Repository.
func (Repo) Rings(ctx context.Context, call uuid.UUID) ([]domain.Ring, error) {
	rows, err := run(ctx, "list rings", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.CallRing, error) {
		return q.ListRings(ctx, sqlcgen.ListRingsParams{TenantID: tenant, CallID: call})
	})
	out := make([]domain.Ring, len(rows))
	for i, r := range rows {
		out[i] = domain.Ring{CallID: r.CallID, UserID: r.UserID, RangAt: r.RangAt, RejectedAt: r.RejectedAt}
	}
	return out, err
}

// RejectRing implements app.Repository.
func (Repo) RejectRing(ctx context.Context, call, user uuid.UUID, now time.Time) (bool, error) {
	n, err := run(ctx, "reject ring", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int64, error) {
		return q.RejectRing(ctx, sqlcgen.RejectRingParams{TenantID: tenant, CallID: call, UserID: user, Now: now})
	})
	return n > 0, err
}

// Answer implements app.Repository.
func (Repo) Answer(ctx context.Context, id, user uuid.UUID, now time.Time) (domain.Call, bool, error) {
	r, err := run(ctx, "answer call", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Call, error) {
		return q.AnswerCall(ctx, sqlcgen.AnswerCallParams{TenantID: tenant, ID: id, UserID: &user, Now: now})
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Call{}, false, nil
	}
	return toCall(r), err == nil, err
}

// SetAnswer implements app.Repository.
func (Repo) SetAnswer(ctx context.Context, id uuid.UUID, sdp string) (domain.Call, bool, error) {
	r, err := run(ctx, "set call answer", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Call, error) {
		return q.SetCallAnswer(ctx, sqlcgen.SetCallAnswerParams{TenantID: tenant, ID: id, SdpAnswer: &sdp})
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Call{}, false, nil
	}
	return toCall(r), err == nil, err
}

// AcceptOutbound implements app.Repository.
func (Repo) AcceptOutbound(ctx context.Context, id uuid.UUID, now time.Time) (domain.Call, bool, error) {
	r, err := run(ctx, "accept outbound call", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Call, error) {
		return q.AcceptOutboundCall(ctx, sqlcgen.AcceptOutboundCallParams{TenantID: tenant, ID: id, Now: now})
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Call{}, false, nil
	}
	return toCall(r), err == nil, err
}

func toPermission(r sqlcgen.ContactCallPermission) domain.Permission {
	return domain.Permission{InboxID: r.InboxID, ContactID: r.ContactID, Status: domain.PermissionStatus(r.Status),
		ExpiresAt: r.ExpiresAt, RequestedAt: r.RequestedAt, RequestedBy: r.RequestedBy, UpdatedAt: r.UpdatedAt}
}

// Permission implements app.Repository: a contact with no row has none.
func (Repo) Permission(ctx context.Context, inbox, contact uuid.UUID, lock bool) (domain.Permission, error) {
	r, err := run(ctx, "call permission", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.ContactCallPermission, error) {
		if lock {
			return q.LockCallPermission(ctx, sqlcgen.LockCallPermissionParams{TenantID: tenant, InboxID: inbox, ContactID: contact})
		}
		return q.GetCallPermission(ctx, sqlcgen.GetCallPermissionParams{TenantID: tenant, InboxID: inbox, ContactID: contact})
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Permission{InboxID: inbox, ContactID: contact, Status: domain.PermissionNone}, nil
	}
	return toPermission(r), err
}

// SavePermission implements app.Repository.
func (Repo) SavePermission(ctx context.Context, p domain.Permission, now time.Time) (domain.Permission, error) {
	r, err := run(ctx, "save call permission", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.ContactCallPermission, error) {
		return q.SaveCallPermission(ctx, sqlcgen.SaveCallPermissionParams{TenantID: tenant, InboxID: p.InboxID, ContactID: p.ContactID,
			Status: string(p.Status), ExpiresAt: p.ExpiresAt, RequestedAt: p.RequestedAt, RequestedBy: p.RequestedBy, Now: now})
	})
	return toPermission(r), err
}

// End implements app.Repository.
func (Repo) End(ctx context.Context, id uuid.UUID, e domain.End) (domain.Call, bool, error) {
	r, err := run(ctx, "end call", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Call, error) {
		return q.EndCall(ctx, sqlcgen.EndCallParams{TenantID: tenant, ID: id, Status: string(e.Status), EndReason: text(string(e.Reason)),
			EndedAt: e.At, DurationSeconds: duration(e.Duration), ErrorCode: text(e.ErrorCode)})
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Call{}, false, nil
	}
	return toCall(r), err == nil, err
}

// Live implements app.Repository.
func (Repo) Live(ctx context.Context, user uuid.UUID) ([]domain.Call, error) {
	rows, err := run(ctx, "live calls", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.Call, error) {
		return q.LiveCalls(ctx, sqlcgen.LiveCallsParams{TenantID: tenant, UserID: user})
	})
	return calls(rows), err
}

// List implements app.Repository.
func (Repo) List(ctx context.Context, f app.Filter) ([]domain.Call, error) {
	p := sqlcgen.ListCallsParams{Inboxes: f.Inboxes, InboxID: f.Inbox, AgentID: f.Agent, ConversationID: f.Conversation,
		AfterAt: f.AfterAt, AfterID: f.AfterID, MaxRows: int32(f.Limit)} //nolint:gosec // at most 100
	if f.Direction != "" {
		p.Direction = &f.Direction
	}
	for _, s := range f.Statuses {
		p.Statuses = append(p.Statuses, string(s))
	}
	rows, err := run(ctx, "list calls", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.Call, error) {
		p.TenantID = tenant
		return q.ListCalls(ctx, p)
	})
	return calls(rows), err
}

// StaleRinging implements app.Repository.
func (Repo) StaleRinging(ctx context.Context, before time.Time, limit int) ([]domain.Call, error) {
	rows, err := run(ctx, "stale ringing calls", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.Call, error) {
		return q.StaleRinging(ctx, sqlcgen.StaleRingingParams{TenantID: tenant, Before: before, MaxRows: int32(limit)}) //nolint:gosec // a small batch
	})
	return calls(rows), err
}

// InProgress implements app.Repository.
func (Repo) InProgress(ctx context.Context, limit int) ([]domain.Call, error) {
	rows, err := run(ctx, "calls in progress", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.Call, error) {
		return q.InProgressCalls(ctx, sqlcgen.InProgressCallsParams{TenantID: tenant, MaxRows: int32(limit)}) //nolint:gosec // a small batch
	})
	return calls(rows), err
}

// TenantIDs implements app.Repository: a global read, outside any company.
func (Repo) TenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	ids, err := sqlcgen.New(t).ListTenantIDs(ctx)
	if err != nil {
		return nil, fmt.Errorf("calls: list companies: %w", err)
	}
	return ids, nil
}

// SetRecord implements app.Repository.
func (Repo) SetRecord(ctx context.Context, id uuid.UUID) (domain.Call, error) {
	r, err := run(ctx, "set call record", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Call, error) {
		return q.SetCallRecord(ctx, sqlcgen.SetCallRecordParams{TenantID: tenant, ID: id})
	})
	return toCall(r), err
}

// AddRecordingPart implements app.Repository: false when the part was already kept.
func (Repo) AddRecordingPart(ctx context.Context, call uuid.UUID, n int, contentType string, data []byte) (domain.Call, bool, error) {
	type out struct {
		c     sqlcgen.Call
		added bool
	}
	o, err := run(ctx, "add recording part", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (out, error) {
		rows, err := q.InsertRecordingPart(ctx, sqlcgen.InsertRecordingPartParams{TenantID: tenant, CallID: call, N: int32(n), Data: data}) //nolint:gosec // n < MaxParts
		if err != nil || rows == 0 {
			return out{}, err
		}
		c, err := q.AddRecordingPart(ctx, sqlcgen.AddRecordingPartParams{TenantID: tenant, ID: call, RecordingType: &contentType, Bytes: int64(len(data))})
		return out{c: c, added: true}, err
	})
	if err != nil || !o.added {
		return domain.Call{}, false, err
	}
	return toCall(o.c), true, nil
}

// RecordingPartCount implements app.Repository.
func (Repo) RecordingPartCount(ctx context.Context, call uuid.UUID) (int, error) {
	return run(ctx, "count recording parts", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int, error) {
		n, err := q.CountRecordingParts(ctx, sqlcgen.CountRecordingPartsParams{TenantID: tenant, CallID: call})
		return int(n), err
	})
}

// RecordingParts implements app.Repository: the parts in order.
func (Repo) RecordingParts(ctx context.Context, call uuid.UUID) ([][]byte, error) {
	rows, err := run(ctx, "recording parts", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.RecordingPartsRow, error) {
		return q.RecordingParts(ctx, sqlcgen.RecordingPartsParams{TenantID: tenant, CallID: call})
	})
	out := make([][]byte, len(rows))
	for i, r := range rows {
		out[i] = r.Data
	}
	return out, err
}

// SetRecordingState implements app.Repository.
func (Repo) SetRecordingState(ctx context.Context, call uuid.UUID, state domain.RecordingState) (domain.Call, error) {
	st := string(state)
	r, err := run(ctx, "set recording state", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Call, error) {
		return q.SetRecordingState(ctx, sqlcgen.SetRecordingStateParams{TenantID: tenant, ID: call, RecordingState: &st})
	})
	return toCall(r), err
}

// DeleteRecordingParts implements app.Repository.
func (Repo) DeleteRecordingParts(ctx context.Context, call uuid.UUID) error {
	_, err := run(ctx, "delete recording parts", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.DeleteRecordingParts(ctx, sqlcgen.DeleteRecordingPartsParams{TenantID: tenant, CallID: call})
	})
	return err
}

// OpenRecordings implements app.Repository.
func (Repo) OpenRecordings(ctx context.Context, before time.Time, limit int) ([]domain.Call, error) {
	rows, err := run(ctx, "open recordings", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.Call, error) {
		return q.OpenRecordings(ctx, sqlcgen.OpenRecordingsParams{TenantID: tenant, Before: before, MaxRows: int32(limit)}) //nolint:gosec // a small batch
	})
	return calls(rows), err
}
