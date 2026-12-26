// Package postgres implements the search persistence port with sqlc. Every method runs in
// the transaction of the context (tx.From), whose company comes from the context, so row
// level security applies on top of the company each query names.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Olmedo1996/omni/internal/modules/search/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/search/app"
	"github.com/Olmedo1996/omni/internal/modules/search/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// guard is how long past the statement timeout the context waits before it gives up on a
// database that does not answer at all.
const guard = 2 * time.Second

// Repo is the search repository.
type Repo struct {
	// Timeout is the statement timeout of the transaction (SetTimeout); it also bounds the
	// context of every query, with a guard.
	Timeout time.Duration
}

var _ app.Repository = Repo{}

func run[T any](ctx context.Context, r Repo, what string, fn func(ctx context.Context, q *sqlcgen.Queries) (T, error)) (T, error) {
	var zero T
	t, err := tx.From(ctx)
	if err != nil {
		return zero, err
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout+guard)
	defer cancel()
	v, err := fn(ctx, sqlcgen.New(t))
	switch {
	case err == nil:
		return v, nil
	case isTimeout(err):
		return zero, domain.ErrTimeout
	}
	return zero, fmt.Errorf("search: %s: %w", what, err)
}

// isTimeout tells the statement timeout (57014, query_canceled) or the context deadline.
func isTimeout(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "57014" || errors.Is(err, context.DeadlineExceeded)
}

// SetTimeout bounds every query of the transaction.
func (r Repo) SetTimeout(ctx context.Context, d time.Duration) error {
	_, err := run(ctx, r, "set timeout", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.SetSearchTimeout(ctx, strconv.FormatInt(d.Milliseconds(), 10))
	})
	return err
}

// Messages returns the messages that match, newest first.
func (r Repo) Messages(ctx context.Context, tenant uuid.UUID, inboxes []uuid.UUID, scope app.Scope, qr domain.Query, f domain.Filters, after *app.MessageCursor, limit int) ([]app.MessageHit, error) {
	return run(ctx, r, "messages", func(ctx context.Context, q *sqlcgen.Queries) ([]app.MessageHit, error) {
		p := sqlcgen.SearchMessagesParams{
			Tsquery: qr.TSQuery, TenantID: tenant, InboxIds: inboxes, Since: f.Since, Until: f.Until,
			Statuses: nonNil(f.Statuses), AgentID: f.AgentID, Lim: lim(limit),
			Scope: scope.Kind, ScopeUser: scope.User,
		}
		if f.Sender != "" {
			s := string(f.Sender)
			p.Sender = &s
		}
		if after != nil {
			p.AfterSet, p.AfterAt, p.AfterID = true, after.At, after.ID
		}
		rows, err := q.SearchMessages(ctx, p)
		if err != nil {
			return nil, err
		}
		out := make([]app.MessageHit, len(rows))
		for i, m := range rows {
			out[i] = app.MessageHit{
				ID: m.ID, ConversationID: m.ConversationID, InboxID: m.InboxID, ContactID: m.ContactID,
				Seq: m.Seq, Number: m.Number, Kind: m.Kind, SenderType: m.SenderType, Status: m.Status,
				SenderID: m.SenderID, SenderLabel: deref(m.SenderLabel), ContactName: deref(m.ContactName),
				Body: m.Body, AttachmentName: m.AttachmentName, CreatedAt: m.CreatedAt,
			}
		}
		return out, nil
	})
}

// WroteIn returns the conversations where the person wrote a message or a note.
func (r Repo) WroteIn(ctx context.Context, tenant, user uuid.UUID) ([]uuid.UUID, error) {
	return run(ctx, r, "wrote in", func(ctx context.Context, q *sqlcgen.Queries) ([]uuid.UUID, error) {
		return q.SearchWroteIn(ctx, sqlcgen.SearchWroteInParams{TenantID: tenant, UserID: user})
	})
}

func nonNilIDs(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}

// ConversationByNumber returns the conversation with that number, or nil.
func (r Repo) ConversationByNumber(ctx context.Context, tenant uuid.UUID, number int64, inboxes []uuid.UUID, scope app.Scope) (*app.ConversationHit, error) {
	return run(ctx, r, "conversation by number", func(ctx context.Context, q *sqlcgen.Queries) (*app.ConversationHit, error) {
		c, err := q.SearchConversationByNumber(ctx, sqlcgen.SearchConversationByNumberParams{
			TenantID: tenant, Number: number, InboxIds: inboxes, Scope: scope.Kind, ScopeUser: scope.User, WroteIn: nonNilIDs(scope.WroteIn),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return &app.ConversationHit{
			ID: c.ID, InboxID: c.InboxID, ContactID: c.ContactID, Number: c.Number, Status: c.Status,
			ContactName: deref(c.ContactName), AssigneeID: c.AssigneeID, LastActivityAt: c.LastActivityAt,
		}, nil
	})
}

// Conversations returns the conversations whose contact matches, newest activity first.
func (r Repo) Conversations(ctx context.Context, tenant uuid.UUID, inboxes []uuid.UUID, scope app.Scope, qr domain.Query, f domain.Filters, exclude *uuid.UUID, after *app.MessageCursor, limit int) ([]app.ConversationHit, error) {
	return run(ctx, r, "conversations", func(ctx context.Context, q *sqlcgen.Queries) ([]app.ConversationHit, error) {
		p := sqlcgen.SearchConversationsParams{
			TenantID: tenant, InboxIds: inboxes, NamePattern: &qr.Contains, PhonePattern: opt(qr.Phone),
			IDPrefix: &qr.IDPrefix, Since: f.Since, Until: f.Until, Statuses: nonNil(f.Statuses), Exclude: exclude,
			Lim: lim(limit), Scope: scope.Kind, ScopeUser: scope.User, WroteIn: nonNilIDs(scope.WroteIn),
		}
		if after != nil {
			p.AfterSet, p.AfterAt, p.AfterID = true, after.At, after.ID
		}
		rows, err := q.SearchConversations(ctx, p)
		if err != nil {
			return nil, err
		}
		out := make([]app.ConversationHit, len(rows))
		for i, c := range rows {
			out[i] = app.ConversationHit{
				ID: c.ID, InboxID: c.InboxID, ContactID: c.ContactID, Number: c.Number, Status: c.Status,
				ContactName: deref(c.ContactName), AssigneeID: c.AssigneeID, LastActivityAt: c.LastActivityAt,
			}
		}
		return out, nil
	})
}

// ContactsExact returns the contacts whose email or phone is exactly the one given.
func (r Repo) ContactsExact(ctx context.Context, tenant uuid.UUID, inboxes []uuid.UUID, email, phone string) ([]app.ContactHit, error) {
	return run(ctx, r, "exact contacts", func(ctx context.Context, q *sqlcgen.Queries) ([]app.ContactHit, error) {
		rows, err := q.SearchContactsExact(ctx, sqlcgen.SearchContactsExactParams{InboxIds: inboxes, TenantID: tenant, Email: opt(email), Phone: opt(phone)})
		if err != nil {
			return nil, err
		}
		out := make([]app.ContactHit, len(rows))
		for i, c := range rows {
			out[i] = app.ContactHit{ID: c.ID, Name: deref(c.Name), Email: deref(c.Email), Phone: deref(c.Phone), Blocked: c.Blocked, Conversations: c.Conversations}
		}
		return out, nil
	})
}

// Contacts returns the contacts that match, by name.
func (r Repo) Contacts(ctx context.Context, tenant uuid.UUID, inboxes []uuid.UUID, qr domain.Query, exclude []uuid.UUID, after *app.ContactCursor, limit int) ([]app.ContactHit, error) {
	return run(ctx, r, "contacts", func(ctx context.Context, q *sqlcgen.Queries) ([]app.ContactHit, error) {
		p := sqlcgen.SearchContactsParams{
			InboxIds: inboxes, TenantID: tenant, NamePattern: &qr.Contains, PhonePattern: opt(qr.Phone),
			IDPrefix: &qr.IDPrefix, Exclude: nonNil(exclude), Lim: lim(limit),
		}
		if after != nil {
			p.AfterSet, p.AfterUnnamed, p.AfterKey, p.AfterID = true, after.Unnamed, after.Key, after.ID
		}
		rows, err := q.SearchContacts(ctx, p)
		if err != nil {
			return nil, err
		}
		out := make([]app.ContactHit, len(rows))
		for i, c := range rows {
			out[i] = app.ContactHit{
				ID: c.ID, Name: deref(c.Name), Email: deref(c.Email), Phone: deref(c.Phone), Blocked: c.Blocked,
				Conversations: c.Conversations, Cursor: app.ContactCursor{Unnamed: c.Unnamed, Key: c.SortKey, ID: c.ID},
			}
		}
		return out, nil
	})
}

// lim bounds a page size for the query; the use cases never ask for more than 51.
func lim(n int) int32 { return int32(min(max(n, 1), 1000)) } //nolint:gosec // bounded above

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func opt(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
