// Package postgres implements the replies persistence port with sqlc. Every method runs in
// the transaction of the context (tx.From), so row level security applies.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Olmedo1996/omni/internal/modules/replies/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/replies/app"
	"github.com/Olmedo1996/omni/internal/modules/replies/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

// PostgreSQL error code and the unique indexes this adapter translates.
const uniqueViolation = "23505"

var taken = map[string]error{
	"canned_replies_shared_shortcut":   domain.ErrShortcutTaken,
	"canned_replies_personal_shortcut": domain.ErrShortcutTaken,
	"macros_shared_name":               domain.ErrNameTaken,
	"macros_personal_name":             domain.ErrNameTaken,
}

// Repo is the replies repository.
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
	if errors.As(err, &pg) && pg.Code == uniqueViolation {
		if e, ok := taken[pg.ConstraintName]; ok {
			return v, e
		}
	}
	return v, fmt.Errorf("replies: %s: %w", what, err)
}

// escapeLike makes q match literally inside ILIKE (the default escape is a backslash).
func escapeLike(q string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
}

func toReply(r sqlcgen.CannedReply) domain.Reply {
	out := domain.Reply{
		ID: r.ID, TenantID: r.TenantID, OwnerID: r.OwnerUserID, Shortcut: r.Shortcut,
		Title: r.Title, Body: r.Body, Version: r.Version, UpdatedBy: r.UpdatedBy,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if len(r.Options) > 0 {
		var o domain.Options
		if json.Unmarshal(r.Options, &o) == nil && len(o.Items) > 0 {
			out.Options = &o
		}
	}
	return out
}

// optionsJSON is the column value of the options of a reply, nil for none.
func optionsJSON(o *domain.Options) ([]byte, error) {
	if o == nil {
		return nil, nil
	}
	b, err := json.Marshal(o)
	if err != nil {
		return nil, fmt.Errorf("replies: encode options: %w", err)
	}
	return b, nil
}

func toMacro(m sqlcgen.Macro) (domain.Macro, error) {
	acts, err := domain.DecodeActions(m.Actions)
	if err != nil {
		return domain.Macro{}, fmt.Errorf("replies: decode macro actions: %w", err)
	}
	return domain.Macro{
		ID: m.ID, TenantID: m.TenantID, OwnerID: m.OwnerUserID, Name: m.Name, Actions: acts,
		Version: m.Version, UpdatedBy: m.UpdatedBy, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}, nil
}

// InsertReply implements app.Repository.
func (Repo) InsertReply(ctx context.Context, tenant, id uuid.UUID, owner *uuid.UUID, user uuid.UUID, f domain.ReplyFields, now time.Time) (domain.Reply, error) {
	opts, err := optionsJSON(f.Options)
	if err != nil {
		return domain.Reply{}, err
	}
	r, err := run(ctx, "insert reply", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.CannedReply, error) {
		return q.InsertReply(ctx, sqlcgen.InsertReplyParams{
			ID: id, TenantID: tenant, OwnerUserID: owner, Shortcut: f.Shortcut, Title: f.Title,
			Body: f.Body, Options: opts, UserID: &user, Now: now,
		})
	})
	return toReply(r), err
}

// GetReply implements app.Repository.
func (Repo) GetReply(ctx context.Context, tenant, id, user uuid.UUID) (domain.Reply, error) {
	r, err := run(ctx, "get reply", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.CannedReply, error) {
		return q.GetReply(ctx, sqlcgen.GetReplyParams{TenantID: tenant, ID: id, UserID: &user})
	})
	return toReply(r), err
}

// ListReplies implements app.Repository.
func (Repo) ListReplies(ctx context.Context, tenant, user uuid.UUID, f app.ListFilter) ([]domain.Reply, error) {
	rows, err := run(ctx, "list replies", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.CannedReply, error) {
		return q.ListReplies(ctx, sqlcgen.ListRepliesParams{
			TenantID: tenant, UserID: &user, Scope: f.Scope, Q: escapeLike(f.Q), Lim: int32(f.Limit), //nolint:gosec // bounded by the service
		})
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Reply, len(rows))
	for i, r := range rows {
		out[i] = toReply(r)
	}
	return out, nil
}

// UpdateReply implements app.Repository. No row means another version: the caller has
// already read the row in this transaction.
func (Repo) UpdateReply(ctx context.Context, tenant, id, user uuid.UUID, version int32, f domain.ReplyFields, now time.Time) (domain.Reply, error) {
	opts, err := optionsJSON(f.Options)
	if err != nil {
		return domain.Reply{}, err
	}
	r, err := run(ctx, "update reply", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.CannedReply, error) {
		return q.UpdateReply(ctx, sqlcgen.UpdateReplyParams{
			Shortcut: f.Shortcut, Title: f.Title, Body: f.Body, Options: opts, UserID: &user, Now: now,
			TenantID: tenant, ID: id, Version: version,
		})
	})
	if errors.Is(err, domain.ErrNotFound) {
		err = domain.ErrVersionConflict
	}
	return toReply(r), err
}

// DeleteReply implements app.Repository.
func (Repo) DeleteReply(ctx context.Context, tenant, id uuid.UUID) error {
	n, err := run(ctx, "delete reply", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteReply(ctx, sqlcgen.DeleteReplyParams{TenantID: tenant, ID: id})
	})
	if err == nil && n == 0 {
		err = domain.ErrNotFound
	}
	return err
}

// CountReplies implements app.Repository.
func (Repo) CountReplies(ctx context.Context, tenant uuid.UUID, owner *uuid.UUID) (int, error) {
	n, err := run(ctx, "count replies", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		if owner == nil {
			return q.CountSharedReplies(ctx, tenant)
		}
		return q.CountPersonalReplies(ctx, sqlcgen.CountPersonalRepliesParams{TenantID: tenant, UserID: owner})
	})
	return int(n), err
}

// InsertMacro implements app.Repository.
func (Repo) InsertMacro(ctx context.Context, tenant, id uuid.UUID, owner *uuid.UUID, user uuid.UUID, name string, actions []domain.Action, now time.Time) (domain.Macro, error) {
	enc, err := domain.EncodeActions(actions)
	if err != nil {
		return domain.Macro{}, err
	}
	m, err := run(ctx, "insert macro", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Macro, error) {
		return q.InsertMacro(ctx, sqlcgen.InsertMacroParams{
			ID: id, TenantID: tenant, OwnerUserID: owner, Name: name, Actions: enc, UserID: &user, Now: now,
		})
	})
	if err != nil {
		return domain.Macro{}, err
	}
	return toMacro(m)
}

// GetMacro implements app.Repository.
func (Repo) GetMacro(ctx context.Context, tenant, id, user uuid.UUID) (domain.Macro, error) {
	m, err := run(ctx, "get macro", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Macro, error) {
		return q.GetMacro(ctx, sqlcgen.GetMacroParams{TenantID: tenant, ID: id, UserID: &user})
	})
	if err != nil {
		return domain.Macro{}, err
	}
	return toMacro(m)
}

// ListMacros implements app.Repository.
func (Repo) ListMacros(ctx context.Context, tenant, user uuid.UUID) ([]domain.Macro, error) {
	rows, err := run(ctx, "list macros", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.Macro, error) {
		return q.ListMacros(ctx, sqlcgen.ListMacrosParams{TenantID: tenant, UserID: &user})
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Macro, len(rows))
	for i, r := range rows {
		if out[i], err = toMacro(r); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// UpdateMacro implements app.Repository. No row means another version.
func (Repo) UpdateMacro(ctx context.Context, tenant, id, user uuid.UUID, version int32, name string, actions []domain.Action, now time.Time) (domain.Macro, error) {
	enc, err := domain.EncodeActions(actions)
	if err != nil {
		return domain.Macro{}, err
	}
	m, err := run(ctx, "update macro", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Macro, error) {
		return q.UpdateMacro(ctx, sqlcgen.UpdateMacroParams{
			Name: name, Actions: enc, UserID: &user, Now: now, TenantID: tenant, ID: id, Version: version,
		})
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Macro{}, domain.ErrVersionConflict
	}
	if err != nil {
		return domain.Macro{}, err
	}
	return toMacro(m)
}

// DeleteMacro implements app.Repository.
func (Repo) DeleteMacro(ctx context.Context, tenant, id uuid.UUID) error {
	n, err := run(ctx, "delete macro", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteMacro(ctx, sqlcgen.DeleteMacroParams{TenantID: tenant, ID: id})
	})
	if err == nil && n == 0 {
		err = domain.ErrNotFound
	}
	return err
}

// CountMacros implements app.Repository.
func (Repo) CountMacros(ctx context.Context, tenant uuid.UUID, owner *uuid.UUID) (int, error) {
	n, err := run(ctx, "count macros", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		if owner == nil {
			return q.CountSharedMacros(ctx, tenant)
		}
		return q.CountPersonalMacros(ctx, sqlcgen.CountPersonalMacrosParams{TenantID: tenant, UserID: owner})
	})
	return int(n), err
}

// InsertApplication implements app.Repository.
func (Repo) InsertApplication(ctx context.Context, tenant, id uuid.UUID, key string, a app.Application, now time.Time) (bool, error) {
	n, err := run(ctx, "insert macro application", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.InsertApplication(ctx, sqlcgen.InsertApplicationParams{
			ID: id, TenantID: tenant, IdempotencyKey: key, MacroID: a.MacroID,
			ConversationID: a.ConversationID, ActorUserID: a.ActorID, Result: a.Result, Now: now,
		})
	})
	return n == 1, err
}

// GetApplication implements app.Repository.
func (Repo) GetApplication(ctx context.Context, tenant uuid.UUID, key string) (app.Application, error) {
	r, err := run(ctx, "get macro application", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.MacroApplication, error) {
		return q.GetApplication(ctx, sqlcgen.GetApplicationParams{TenantID: tenant, IdempotencyKey: key})
	})
	return app.Application{MacroID: r.MacroID, ConversationID: r.ConversationID, ActorID: r.ActorUserID, Result: r.Result}, err
}

// PurgeApplications implements app.Repository.
func (Repo) PurgeApplications(ctx context.Context, tenant uuid.UUID, before time.Time) (int64, error) {
	return run(ctx, "purge macro applications", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.PurgeApplications(ctx, sqlcgen.PurgeApplicationsParams{TenantID: tenant, Before: before})
	})
}

// TenantIDs implements app.Repository.
func (Repo) TenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	return run(ctx, "list companies", func(ctx context.Context, q *sqlcgen.Queries) ([]uuid.UUID, error) {
		return q.ListTenantIDs(ctx)
	})
}

func toSignature(r sqlcgen.AgentSignature) domain.Signature {
	return domain.Signature{Body: r.Body, DefaultOn: domain.SignDefault(r.DefaultOn)}
}

// GetSignature returns the person's signature in the company (spec 0080).
func (Repo) GetSignature(ctx context.Context, tenant, user uuid.UUID) (domain.Signature, error) {
	return run(ctx, "get signature", func(ctx context.Context, q *sqlcgen.Queries) (domain.Signature, error) {
		r, err := q.GetSignature(ctx, sqlcgen.GetSignatureParams{TenantID: tenant, UserID: user})
		return toSignature(r), err
	})
}

// SaveSignature creates or replaces the person's signature.
func (Repo) SaveSignature(ctx context.Context, tenant, user uuid.UUID, s domain.Signature, now time.Time) (domain.Signature, error) {
	return run(ctx, "save signature", func(ctx context.Context, q *sqlcgen.Queries) (domain.Signature, error) {
		r, err := q.UpsertSignature(ctx, sqlcgen.UpsertSignatureParams{
			TenantID: tenant, UserID: user, Body: s.Body, DefaultOn: string(s.DefaultOn), Now: now,
		})
		return toSignature(r), err
	})
}

// DeleteSignature takes the person's signature off; none is not an error.
func (Repo) DeleteSignature(ctx context.Context, tenant, user uuid.UUID) error {
	_, err := run(ctx, "delete signature", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.DeleteSignature(ctx, sqlcgen.DeleteSignatureParams{TenantID: tenant, UserID: user})
	})
	return err
}
