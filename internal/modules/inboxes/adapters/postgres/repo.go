// Package postgres implements the inboxes persistence port with sqlc. Every method runs
// in the transaction of the context (tx.From), so row level security applies.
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

	"github.com/Olmedo1996/omni/internal/modules/inboxes/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/inboxes/app"
	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

// PostgreSQL error codes and constraint names this adapter translates.
const (
	uniqueViolation     = "23505"
	foreignKeyViolation = "23503"
	nameIndex           = "inboxes_name"
)

// Repo is the inboxes repository.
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
		case pg.Code == uniqueViolation && pg.ConstraintName == nameIndex:
			return v, domain.ErrNameTaken
		// Only adding members can break a foreign key because of what the caller sent.
		case pg.Code == foreignKeyViolation && what == "add members":
			return v, domain.ErrInvalidMember
		}
	}
	return v, fmt.Errorf("inboxes: %s: %w", what, err)
}

// inboxRow is the shape shared by every inbox query of sqlc (the same columns).
type inboxRow struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	ConnectionID     uuid.UUID
	Name             string
	ReplyPolicy      string
	ReopenWindowDays int16
	SenderNameStyle  string
	BusinessName     *string
	Version          int32
	ArchivedAt       *time.Time
	CreatedBy        *uuid.UUID
	CreatedAt        time.Time
	UpdatedAt        time.Time
	// SilenceAlertHours is spec 0023.
	SilenceAlertHours pgtype.Int2
	// Spec 0027.
	AutoAssign            bool
	AutoAssignMaxPerAgent pgtype.Int2
	// Spec 0029.
	IncomingFileKinds []string
	// Spec 0051.
	HumanAgentTag bool
	// Spec 0061.
	CommentsEnabled bool
	MemberCount     int64
}

func (r inboxRow) inbox() domain.Inbox {
	return domain.Inbox{
		ID: r.ID, TenantID: r.TenantID, ConnectionID: r.ConnectionID,
		Settings: domain.Settings{
			Name: r.Name, ReplyPolicy: domain.ReplyPolicy(r.ReplyPolicy), ReopenWindowDays: int(r.ReopenWindowDays),
			SenderNameStyle: domain.SenderNameStyle(r.SenderNameStyle), BusinessName: r.BusinessName,
			SilenceAlertHours: silenceHours(r.SilenceAlertHours),
			AutoAssign:        r.AutoAssign, AutoAssignMax: silenceHours(r.AutoAssignMaxPerAgent),
			IncomingFileKinds: r.IncomingFileKinds, HumanAgentTag: r.HumanAgentTag, CommentsEnabled: r.CommentsEnabled,
		},
		Version: r.Version, ArchivedAt: r.ArchivedAt, MemberCount: int(r.MemberCount), CreatedAt: r.CreatedAt,
	}
}

// Insert implements app.Repository.
func (Repo) Insert(ctx context.Context, tenant uuid.UUID, n app.NewInbox) error {
	by := n.CreatedBy
	_, err := run(ctx, "insert inbox", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.InsertInbox(ctx, sqlcgen.InsertInboxParams{
			ID: n.ID, TenantID: tenant, ConnectionID: n.ConnectionID, Name: n.Name,
			ReplyPolicy: string(n.ReplyPolicy), ReopenWindowDays: int16(n.ReopenWindowDays), //nolint:gosec // validated 0-365
			SenderNameStyle: string(n.SenderNameStyle), BusinessName: n.BusinessName, CreatedBy: &by, Now: n.Now,
			AutoAssign: n.AutoAssign, AutoAssignMaxPerAgent: silenceParam(n.AutoAssignMax),
		})
	})
	return err
}

// Get implements app.Repository.
func (Repo) Get(ctx context.Context, tenant, id uuid.UUID) (domain.Inbox, error) {
	r, err := run(ctx, "get inbox", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.GetInboxRow, error) {
		return q.GetInbox(ctx, sqlcgen.GetInboxParams{TenantID: tenant, ID: id})
	})
	return inboxRow(r).inbox(), err
}

func fromInbox(i sqlcgen.Inbox) domain.Inbox {
	return inboxRow{
		ID: i.ID, TenantID: i.TenantID, ConnectionID: i.ConnectionID, Name: i.Name, ReplyPolicy: i.ReplyPolicy,
		ReopenWindowDays: i.ReopenWindowDays, SenderNameStyle: i.SenderNameStyle, BusinessName: i.BusinessName,
		Version: i.Version, ArchivedAt: i.ArchivedAt, CreatedAt: i.CreatedAt, SilenceAlertHours: i.SilenceAlertHours,
		AutoAssign: i.AutoAssign, AutoAssignMaxPerAgent: i.AutoAssignMaxPerAgent, IncomingFileKinds: i.IncomingFileKinds,
		HumanAgentTag: i.HumanAgentTag, CommentsEnabled: i.CommentsEnabled,
	}.inbox()
}

func silenceHours(v pgtype.Int2) *int {
	if !v.Valid {
		return nil
	}
	h := int(v.Int16)
	return &h
}

func silenceParam(h *int) pgtype.Int2 {
	if h == nil {
		return pgtype.Int2{}
	}
	return pgtype.Int2{Int16: int16(*h), Valid: true} //nolint:gosec // validated 1-168 (silence) or 1-100 (limit)
}

// GetForUpdate implements app.Repository.
func (Repo) GetForUpdate(ctx context.Context, tenant, id uuid.UUID) (domain.Inbox, error) {
	r, err := run(ctx, "lock inbox", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Inbox, error) {
		return q.GetInboxForUpdate(ctx, sqlcgen.GetInboxForUpdateParams{TenantID: tenant, ID: id})
	})
	return fromInbox(r), err
}

// GetForAssignment implements app.Repository.
func (Repo) GetForAssignment(ctx context.Context, tenant, id uuid.UUID) (domain.Inbox, error) {
	r, err := run(ctx, "assignment lock inbox", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Inbox, error) {
		return q.GetInboxForAssignment(ctx, sqlcgen.GetInboxForAssignmentParams{TenantID: tenant, ID: id})
	})
	return fromInbox(r), err
}

// GetForShare implements app.Repository.
func (Repo) GetForShare(ctx context.Context, tenant, id uuid.UUID) (domain.Inbox, error) {
	r, err := run(ctx, "share lock inbox", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Inbox, error) {
		return q.GetInboxForShare(ctx, sqlcgen.GetInboxForShareParams{TenantID: tenant, ID: id})
	})
	return fromInbox(r), err
}

// ByConnection implements app.Repository.
func (Repo) ByConnection(ctx context.Context, tenant, connectionID uuid.UUID) (domain.Inbox, error) {
	r, err := run(ctx, "inbox by connection", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Inbox, error) {
		return q.GetInboxByConnection(ctx, sqlcgen.GetInboxByConnectionParams{TenantID: tenant, ConnectionID: connectionID})
	})
	return fromInbox(r), err
}

// ListAll implements app.Repository.
func (Repo) ListAll(ctx context.Context, tenant uuid.UUID, includeArchived bool) ([]domain.Inbox, error) {
	rows, err := run(ctx, "list inboxes", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.ListInboxesAdminRow, error) {
		return q.ListInboxesAdmin(ctx, sqlcgen.ListInboxesAdminParams{TenantID: tenant, IncludeArchived: includeArchived})
	})
	out := make([]domain.Inbox, len(rows))
	for i, r := range rows {
		out[i] = inboxRow(r).inbox()
	}
	return out, err
}

// ListForUser implements app.Repository.
func (Repo) ListForUser(ctx context.Context, tenant, user uuid.UUID) ([]domain.Inbox, error) {
	rows, err := run(ctx, "list inboxes of user", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.ListInboxesForUserRow, error) {
		return q.ListInboxesForUser(ctx, sqlcgen.ListInboxesForUserParams{TenantID: tenant, UserID: user})
	})
	out := make([]domain.Inbox, len(rows))
	for i, r := range rows {
		out[i] = inboxRow(r).inbox()
	}
	return out, err
}

// Update implements app.Repository.
func (Repo) Update(ctx context.Context, tenant, id uuid.UUID, version int32, s domain.Settings, now time.Time) (domain.Inbox, bool, error) {
	r, err := run(ctx, "update inbox", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Inbox, error) {
		return q.UpdateInbox(ctx, sqlcgen.UpdateInboxParams{
			TenantID: tenant, ID: id, Version: version, Name: s.Name, ReplyPolicy: string(s.ReplyPolicy),
			ReopenWindowDays: int16(s.ReopenWindowDays), //nolint:gosec // validated 0-365
			SenderNameStyle:  string(s.SenderNameStyle), BusinessName: s.BusinessName,
			SilenceAlertHours: silenceParam(s.SilenceAlertHours), Now: now,
			AutoAssign: s.AutoAssign, AutoAssignMaxPerAgent: silenceParam(s.AutoAssignMax),
			IncomingFileKinds: kindsParam(s.IncomingFileKinds), HumanAgentTag: s.HumanAgentTag,
			CommentsEnabled: s.CommentsEnabled,
		})
	})
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return domain.Inbox{}, false, nil // no row: stale version or archived
	case err != nil:
		return domain.Inbox{}, false, err
	}
	return fromInbox(r), true, nil
}

// Archive implements app.Repository.
func (Repo) Archive(ctx context.Context, tenant, id uuid.UUID, now time.Time) (bool, error) {
	n, err := run(ctx, "archive inbox", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.ArchiveInbox(ctx, sqlcgen.ArchiveInboxParams{TenantID: tenant, ID: id, Now: now})
	})
	return n == 1, err
}

// CountActive implements app.Repository.
func (Repo) CountActive(ctx context.Context, tenant uuid.UUID) (int, error) {
	n, err := run(ctx, "count inboxes", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.CountActiveInboxes(ctx, tenant)
	})
	return int(n), err
}

// AddMembers implements app.Repository. The whole statement fails with a foreign key
// violation if any person is not a member of the company, so nobody is added.
func (Repo) AddMembers(ctx context.Context, tenant, inbox uuid.UUID, users []uuid.UUID, now time.Time) (int, error) {
	n, err := run(ctx, "add members", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.AddMembers(ctx, sqlcgen.AddMembersParams{TenantID: tenant, InboxID: inbox, UserIds: users, Now: now})
	})
	return int(n), err
}

// RemoveMember implements app.Repository.
func (Repo) RemoveMember(ctx context.Context, tenant, inbox, user uuid.UUID) (bool, error) {
	n, err := run(ctx, "remove member", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.RemoveMember(ctx, sqlcgen.RemoveMemberParams{TenantID: tenant, InboxID: inbox, UserID: user})
	})
	return n == 1, err
}

// ListMembers implements app.Repository.
func (Repo) ListMembers(ctx context.Context, tenant, inbox uuid.UUID) ([]app.MemberRow, error) {
	rows, err := run(ctx, "list members", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.ListMembersRow, error) {
		return q.ListMembers(ctx, sqlcgen.ListMembersParams{TenantID: tenant, InboxID: inbox})
	})
	out := make([]app.MemberRow, len(rows))
	for i, r := range rows {
		out[i] = app.MemberRow{UserID: r.UserID, JoinedAt: r.CreatedAt, AutoAssign: r.AutoAssign}
	}
	return out, err
}

// IsMember implements app.Repository.
func (Repo) IsMember(ctx context.Context, tenant, inbox, user uuid.UUID) (bool, error) {
	return run(ctx, "is member", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		return q.IsMember(ctx, sqlcgen.IsMemberParams{TenantID: tenant, InboxID: inbox, UserID: user})
	})
}

// SetMemberAutoAssign implements app.Repository.
func (Repo) SetMemberAutoAssign(ctx context.Context, tenant, inbox, user uuid.UUID, on bool) (bool, error) {
	n, err := run(ctx, "set member auto assign", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.SetMemberAutoAssign(ctx, sqlcgen.SetMemberAutoAssignParams{AutoAssign: on, TenantID: tenant, InboxID: inbox, UserID: user})
	})
	return n == 1, err
}

// AutoAssignMemberIDs implements app.Repository.
func (Repo) AutoAssignMemberIDs(ctx context.Context, tenant, inbox uuid.UUID) ([]uuid.UUID, error) {
	return run(ctx, "auto assign members", func(ctx context.Context, q *sqlcgen.Queries) ([]uuid.UUID, error) {
		return q.AutoAssignMemberIDs(ctx, sqlcgen.AutoAssignMemberIDsParams{TenantID: tenant, InboxID: inbox})
	})
}

// AutoAssignInboxesOf implements app.Repository.
func (Repo) AutoAssignInboxesOf(ctx context.Context, tenant, user uuid.UUID) ([]uuid.UUID, error) {
	return run(ctx, "auto assign inboxes of user", func(ctx context.Context, q *sqlcgen.Queries) ([]uuid.UUID, error) {
		return q.AutoAssignInboxesOfUser(ctx, sqlcgen.AutoAssignInboxesOfUserParams{TenantID: tenant, UserID: user})
	})
}

// AutoAssignInboxIDs implements app.Repository.
func (Repo) AutoAssignInboxIDs(ctx context.Context, tenant uuid.UUID) ([]uuid.UUID, error) {
	return run(ctx, "auto assign inboxes", func(ctx context.Context, q *sqlcgen.Queries) ([]uuid.UUID, error) {
		return q.AutoAssignInboxIDs(ctx, tenant)
	})
}

// kindsParam never sends NULL for an empty list (the column is NOT NULL).
func kindsParam(k []string) []string {
	if k == nil {
		return []string{}
	}
	return k
}

// InsertOAuthAttempt implements app.Repository.
func (Repo) InsertOAuthAttempt(ctx context.Context, a app.OAuthAttempt) error {
	_, err := run(ctx, "insert oauth attempt", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.InsertOAuthAttempt(ctx, sqlcgen.InsertOAuthAttemptParams{
			StateHash: a.StateHash, TenantID: a.TenantID, UserID: a.UserID, Provider: a.Provider, InboxID: a.InboxID,
			Verifier: a.Verifier, ExpiresAt: a.ExpiresAt, CreatedAt: a.CreatedAt,
		})
	})
	return err
}

// TakeOAuthAttempt implements app.Repository.
func (Repo) TakeOAuthAttempt(ctx context.Context, tenant uuid.UUID, hash []byte) (app.OAuthAttempt, error) {
	r, err := run(ctx, "take oauth attempt", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.TakeOAuthAttemptRow, error) {
		return q.TakeOAuthAttempt(ctx, sqlcgen.TakeOAuthAttemptParams{TenantID: tenant, StateHash: hash})
	})
	if err != nil {
		return app.OAuthAttempt{}, err
	}
	return app.OAuthAttempt{StateHash: hash, TenantID: tenant, UserID: r.UserID, Provider: r.Provider, InboxID: r.InboxID,
		Verifier: r.Verifier, ExpiresAt: r.ExpiresAt}, nil
}

// PurgeOAuthAttempts implements app.Repository.
func (Repo) PurgeOAuthAttempts(ctx context.Context, tenant uuid.UUID, now time.Time) (int64, error) {
	return run(ctx, "purge oauth attempts", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.PurgeOAuthAttempts(ctx, sqlcgen.PurgeOAuthAttemptsParams{TenantID: tenant, Now: now})
	})
}

// TenantIDs implements app.Repository.
func (Repo) TenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	return run(ctx, "list tenants", func(ctx context.Context, q *sqlcgen.Queries) ([]uuid.UUID, error) {
		return q.ListTenantIDs(ctx)
	})
}
