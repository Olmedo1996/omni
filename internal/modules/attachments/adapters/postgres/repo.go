// Package postgres implements the attachments persistence port with sqlc. Every method runs
// in the transaction of the context (tx.From), so row level security applies; the sweep's
// methods on attachment_deletions and the list of companies run without a company.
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

	"github.com/Olmedo1996/omni/internal/modules/attachments/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/attachments/app"
	"github.com/Olmedo1996/omni/internal/modules/attachments/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

// foreignKeyViolation: the conversation, message or visitor of a new attachment is gone.
const foreignKeyViolation = "23503"

// Repo is the attachments repository.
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
	if err == nil {
		return v, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return v, domain.ErrNotFound
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == foreignKeyViolation {
		return v, domain.ErrNotFound
	}
	return v, fmt.Errorf("attachments: %s: %w", what, err)
}

func toAttachment(r sqlcgen.Attachment) domain.Attachment {
	a := domain.Attachment{
		ID: r.ID, TenantID: r.TenantID, ConversationID: r.ConversationID, VisitorID: r.VisitorID,
		MessageID: r.MessageID, UploadedByType: r.UploadedByType, UploadedByID: r.UploadedByID,
		Kind: domain.Kind(r.Kind), Filename: r.Filename, ContentType: r.ContentType, SizeBytes: r.SizeBytes,
		SHA256: r.Sha256, Status: domain.Status(r.Status), FailureReason: r.FailureReason,
		ProviderMediaRef: r.ProviderMediaRef, ProviderMessageID: r.ProviderMessageID,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if r.Position.Valid {
		p := int(r.Position.Int16)
		a.Position = &p
	}
	return a
}

func position(p *int) pgtype.Int2 {
	if p == nil {
		return pgtype.Int2{}
	}
	return pgtype.Int2{Int16: int16(*p), Valid: true} //nolint:gosec // 0..9, checked by the table
}

// Insert implements app.Repository.
func (Repo) Insert(ctx context.Context, a domain.Attachment) (domain.Attachment, error) {
	r, err := run(ctx, "insert", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Attachment, error) {
		return q.InsertAttachment(ctx, sqlcgen.InsertAttachmentParams{
			ID: a.ID, TenantID: a.TenantID, ConversationID: a.ConversationID, VisitorID: a.VisitorID,
			MessageID: a.MessageID, Position: position(a.Position), UploadedByType: a.UploadedByType,
			UploadedByID: a.UploadedByID, Kind: string(a.Kind), Filename: a.Filename, ContentType: a.ContentType,
			SizeBytes: a.SizeBytes, Sha256: a.SHA256, Status: string(a.Status), FailureReason: a.FailureReason,
			ProviderMediaRef: a.ProviderMediaRef, Now: a.CreatedAt,
		})
	})
	return toAttachment(r), err
}

// Get implements app.Repository.
func (Repo) Get(ctx context.Context, tenant, id uuid.UUID) (domain.Attachment, error) {
	r, err := run(ctx, "get", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Attachment, error) {
		return q.GetAttachment(ctx, sqlcgen.GetAttachmentParams{TenantID: tenant, ID: id})
	})
	return toAttachment(r), err
}

// Link implements app.Repository.
func (Repo) Link(ctx context.Context, p app.LinkParams) ([]uuid.UUID, error) {
	return run(ctx, "link", func(ctx context.Context, q *sqlcgen.Queries) ([]uuid.UUID, error) {
		return q.LinkAttachments(ctx, sqlcgen.LinkAttachmentsParams{
			MessageID: &p.MessageID, ConversationID: &p.ConversationID, Now: p.Now, TenantID: p.TenantID,
			UploadedByType: p.ByType, UploadedByID: &p.ByID, VisitorID: p.VisitorID, Ids: p.IDs,
		})
	})
}

// ListByMessages implements app.Repository.
func (Repo) ListByMessages(ctx context.Context, tenant uuid.UUID, messages []uuid.UUID) ([]domain.Attachment, error) {
	rows, err := run(ctx, "list by messages", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.Attachment, error) {
		return q.ListByMessages(ctx, sqlcgen.ListByMessagesParams{TenantID: tenant, MessageIds: messages})
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Attachment, len(rows))
	for i, r := range rows {
		out[i] = toAttachment(r)
	}
	return out, nil
}

// DeleteForMessage implements app.Repository.
func (Repo) DeleteForMessage(ctx context.Context, tenant, message uuid.UUID) error {
	_, err := run(ctx, "delete for message", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteForMessage(ctx, sqlcgen.DeleteForMessageParams{TenantID: tenant, MessageID: &message})
	})
	return err
}

// DeleteFilesOfMessage implements app.Repository.
func (Repo) DeleteFilesOfMessage(ctx context.Context, tenant, message uuid.UUID, ids []uuid.UUID) (int64, error) {
	return run(ctx, "delete files of message", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteFilesOfMessage(ctx, sqlcgen.DeleteFilesOfMessageParams{TenantID: tenant, MessageID: &message, Ids: ids})
	})
}

// MarkReady implements app.Repository.
func (Repo) MarkReady(ctx context.Context, tenant, id uuid.UUID, r app.Ready, now time.Time) (bool, error) {
	n, err := run(ctx, "mark ready", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.MarkReady(ctx, sqlcgen.MarkReadyParams{
			Kind: string(r.Kind), ContentType: r.ContentType, SizeBytes: r.Size, Sha256: r.SHA256,
			Filename: r.Filename, Now: now, TenantID: tenant, ID: id,
		})
	})
	return n > 0, err
}

// MarkFailed implements app.Repository.
func (Repo) MarkFailed(ctx context.Context, tenant, id uuid.UUID, reason string, now time.Time) (bool, error) {
	n, err := run(ctx, "mark failed", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.MarkFailed(ctx, sqlcgen.MarkFailedParams{FailureReason: &reason, Now: now, TenantID: tenant, ID: id})
	})
	return n > 0, err
}

// SetProviderMessageID implements app.Repository.
func (Repo) SetProviderMessageID(ctx context.Context, tenant, id uuid.UUID, providerMessageID string, now time.Time) error {
	_, err := run(ctx, "set provider message id", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.SetProviderMessageID(ctx, sqlcgen.SetProviderMessageIDParams{
			ProviderMessageID: &providerMessageID, Now: now, TenantID: tenant, ID: id,
		})
	})
	return err
}

// SentFileExists implements app.Repository.
func (Repo) SentFileExists(ctx context.Context, tenant uuid.UUID, providerMessageID string) (bool, error) {
	return run(ctx, "sent file exists", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		return q.SentFileExists(ctx, sqlcgen.SentFileExistsParams{TenantID: tenant, ProviderMessageID: &providerMessageID})
	})
}

// DeleteUnsent implements app.Repository.
func (Repo) DeleteUnsent(ctx context.Context, tenant uuid.UUID, before time.Time, limit int) (int64, error) {
	return run(ctx, "delete unsent", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteUnsent(ctx, sqlcgen.DeleteUnsentParams{TenantID: tenant, Before: before, MaxRows: int32(limit)}) //nolint:gosec // a small batch size
	})
}

// ListTenantIDs implements app.Repository.
func (Repo) ListTenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	return run(ctx, "list tenants", func(ctx context.Context, q *sqlcgen.Queries) ([]uuid.UUID, error) {
		return q.ListTenantIDs(ctx)
	})
}

// ListDeletions implements app.Repository.
func (Repo) ListDeletions(ctx context.Context, limit int) ([]string, error) {
	return run(ctx, "list deletions", func(ctx context.Context, q *sqlcgen.Queries) ([]string, error) {
		return q.ListDeletions(ctx, int32(limit)) //nolint:gosec // a small batch size
	})
}

// DeleteDeletion implements app.Repository.
func (Repo) DeleteDeletion(ctx context.Context, key string) error {
	_, err := run(ctx, "delete deletion", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.DeleteDeletion(ctx, key)
	})
	return err
}
