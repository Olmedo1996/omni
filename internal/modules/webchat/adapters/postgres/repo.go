// Package postgres implements the webchat persistence port with sqlc. Every method runs in
// the transaction of the context (tx.From), so row level security applies.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Olmedo1996/omni/internal/modules/webchat/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/webchat/app"
	"github.com/Olmedo1996/omni/internal/modules/webchat/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

// Repo is the webchat repository.
type Repo struct{}

var _ app.Repository = Repo{}

func run[T any](ctx context.Context, what string, fn func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (T, error)) (T, error) {
	var zero T
	t, err := tx.From(ctx)
	if err != nil {
		return zero, err
	}
	tenant, _ := ptenancy.TenantID(ctx) // uuid.Nil without a company: only TenantIDs runs so
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	v, err := fn(ctx, sqlcgen.New(t), tenant)
	switch {
	case err == nil:
		return v, nil
	case errors.Is(err, pgx.ErrNoRows):
		return v, domain.ErrNotFound
	}
	return v, fmt.Errorf("webchat: %s: %w", what, err)
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func toSettings(w sqlcgen.WebchatWidget) domain.Settings {
	return domain.Settings{
		Color: w.Color, WelcomeTitle: w.WelcomeTitle, WelcomeTagline: w.WelcomeTagline, ReplyTime: w.ReplyTime,
		Position: w.Position, Locale: w.Locale, PrechatEnabled: w.PrechatEnabled, PrechatMessage: w.PrechatMessage,
		PrechatName: domain.FieldMode(w.PrechatName), PrechatEmail: domain.FieldMode(w.PrechatEmail),
		PrechatPhone: domain.FieldMode(w.PrechatPhone), EmailCollect: w.EmailCollect, EndConversation: w.EndConversation,
		AllowedDomains: append([]string{}, w.AllowedDomains...), HMACRequired: w.HmacRequired, AllowAttachments: w.AllowAttachments,
		Version: int(w.Version),
	}
}

func toVisitor(v sqlcgen.WidgetVisitor) domain.Visitor {
	return domain.Visitor{
		ID: v.ID, ConnectionID: v.ConnectionID, ContactID: v.ContactID, VerifiedIdentifier: v.VerifiedIdentifier,
		Origin: v.Origin, PageURL: v.PageUrl, ExpiresAt: v.ExpiresAt, CreatedAt: v.CreatedAt, LastActiveAt: v.LastActiveAt,
	}
}

// Widget implements app.Repository.
func (Repo) Widget(ctx context.Context, connection uuid.UUID) (domain.Settings, error) {
	s, err := run(ctx, "get widget", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Settings, error) {
		w, err := q.GetWidget(ctx, sqlcgen.GetWidgetParams{TenantID: tenant, ConnectionID: connection})
		return toSettings(w), err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.DefaultSettings(), nil
	}
	return s, err
}

// SaveWidget implements app.Repository.
func (Repo) SaveWidget(ctx context.Context, connection uuid.UUID, s domain.Settings, now time.Time) (domain.Settings, error) {
	out, err := run(ctx, "save widget", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Settings, error) {
		w, err := q.SaveWidget(ctx, sqlcgen.SaveWidgetParams{
			TenantID: tenant, ConnectionID: connection, Color: s.Color, WelcomeTitle: s.WelcomeTitle,
			WelcomeTagline: s.WelcomeTagline, ReplyTime: s.ReplyTime, Position: s.Position, Locale: s.Locale,
			PrechatEnabled: s.PrechatEnabled, PrechatMessage: s.PrechatMessage, PrechatName: string(s.PrechatName),
			PrechatEmail: string(s.PrechatEmail), PrechatPhone: string(s.PrechatPhone), EmailCollect: s.EmailCollect,
			EndConversation: s.EndConversation, AllowedDomains: append([]string{}, s.AllowedDomains...),
			HmacRequired: s.HMACRequired, AllowAttachments: s.AllowAttachments, Now: now, Version: int32(s.Version), //nolint:gosec // versions are small
		})
		return toSettings(w), err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Settings{}, domain.ErrVersionConflict
	}
	return out, err
}

// InsertVisitor implements app.Repository.
func (Repo) InsertVisitor(ctx context.Context, n app.NewVisitor) (domain.Visitor, error) {
	return run(ctx, "insert visitor", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Visitor, error) {
		v, err := q.InsertVisitor(ctx, sqlcgen.InsertVisitorParams{
			ID: n.ID, TenantID: tenant, ConnectionID: n.ConnectionID, TokenHash: n.TokenHash, Origin: n.Origin,
			PageUrl: optional(n.Meta.PageURL), Locale: optional(n.Meta.Locale), Browser: optional(n.Meta.Browser),
			ExpiresAt: n.ExpiresAt, Now: n.Now,
		})
		return toVisitor(v), err
	})
}

// VisitorByToken implements app.Repository.
func (Repo) VisitorByToken(ctx context.Context, hash []byte, now time.Time) (domain.Visitor, error) {
	return run(ctx, "visitor by token", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Visitor, error) {
		v, err := q.VisitorByToken(ctx, sqlcgen.VisitorByTokenParams{TenantID: tenant, TokenHash: hash, Now: now})
		return toVisitor(v), err
	})
}

// TouchVisitor implements app.Repository.
func (Repo) TouchVisitor(ctx context.Context, id uuid.UUID, m domain.Meta, expires, now time.Time) (domain.Visitor, error) {
	return run(ctx, "touch visitor", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Visitor, error) {
		v, err := q.TouchVisitor(ctx, sqlcgen.TouchVisitorParams{
			ExpiresAt: expires, Now: now, PageUrl: optional(m.PageURL), Locale: optional(m.Locale),
			Browser: optional(m.Browser), TenantID: tenant, ID: id,
		})
		return toVisitor(v), err
	})
}

// SetVisitorContact implements app.Repository.
func (Repo) SetVisitorContact(ctx context.Context, id, contact uuid.UUID, verified *string) (domain.Visitor, error) {
	return run(ctx, "set visitor contact", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Visitor, error) {
		v, err := q.SetVisitorContact(ctx, sqlcgen.SetVisitorContactParams{
			ContactID: &contact, VerifiedIdentifier: verified, TenantID: tenant, ID: id,
		})
		return toVisitor(v), err
	})
}

// RevokeVisitor implements app.Repository.
func (Repo) RevokeVisitor(ctx context.Context, id uuid.UUID, now time.Time) error {
	_, err := run(ctx, "revoke visitor", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.RevokeVisitor(ctx, sqlcgen.RevokeVisitorParams{Now: now, TenantID: tenant, ID: id})
	})
	return err
}

// MarkOnline implements app.Repository.
func (Repo) MarkOnline(ctx context.Context, ids []uuid.UUID, until time.Time) error {
	_, err := run(ctx, "mark visitors online", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.MarkVisitorsOnline(ctx, sqlcgen.MarkVisitorsOnlineParams{Until: until, TenantID: tenant, Ids: ids})
	})
	return err
}

// ContactOnline implements app.Repository.
func (Repo) ContactOnline(ctx context.Context, connection, contact uuid.UUID, now time.Time) (bool, error) {
	return run(ctx, "contact online", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (bool, error) {
		return q.ContactOnline(ctx, sqlcgen.ContactOnlineParams{TenantID: tenant, ConnectionID: connection, ContactID: &contact, Now: &now})
	})
}

// LatestPage implements app.Repository: the page, else the site, the contact last wrote from.
func (Repo) LatestPage(ctx context.Context, connection, contact uuid.UUID) (string, error) {
	return run(ctx, "latest page", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (string, error) {
		r, err := q.LatestVisitorPage(ctx, sqlcgen.LatestVisitorPageParams{TenantID: tenant, ConnectionID: connection, ContactID: &contact})
		if err != nil {
			return "", err
		}
		if r.PageUrl != nil {
			return *r.PageUrl, nil
		}
		return r.Origin, nil
	})
}

// VerifiedIdentifier implements app.Repository.
func (Repo) VerifiedIdentifier(ctx context.Context, connection, contact uuid.UUID) (string, error) {
	return run(ctx, "verified identifier", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (string, error) {
		return q.VerifiedIdentifierOfContact(ctx, sqlcgen.VerifiedIdentifierOfContactParams{
			TenantID: tenant, ConnectionID: connection, ContactID: &contact,
		})
	})
}

// VisitorOf implements app.Repository.
func (Repo) VisitorOf(ctx context.Context, connection, contact uuid.UUID, now time.Time) (app.VisitorPresence, error) {
	return run(ctx, "visitor of contact", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (app.VisitorPresence, error) {
		r, err := q.VisitorOfContact(ctx, sqlcgen.VisitorOfContactParams{
			TenantID: tenant, ConnectionID: connection, ContactID: &contact, Now: now,
		})
		if err != nil {
			return app.VisitorPresence{}, err
		}
		v := app.VisitorPresence{Online: r.Online}
		if r.PageUrl != nil {
			v.PageURL = *r.PageUrl
		}
		if r.Browser != nil {
			v.Browser = *r.Browser
		}
		return v, nil
	})
}

// DeleteStale implements app.Repository.
func (Repo) DeleteStale(ctx context.Context, before time.Time) (int64, error) {
	return run(ctx, "delete stale visitors", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int64, error) {
		return q.DeleteStaleVisitors(ctx, sqlcgen.DeleteStaleVisitorsParams{TenantID: tenant, Before: before})
	})
}

// TenantIDs implements app.Repository.
func (Repo) TenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	return run(ctx, "list tenants", func(ctx context.Context, q *sqlcgen.Queries, _ uuid.UUID) ([]uuid.UUID, error) {
		return q.ListTenantIDs(ctx)
	})
}

// SeenSeq implements app.Repository.
func (Repo) SeenSeq(ctx context.Context, conversation uuid.UUID) (int64, error) {
	n, err := run(ctx, "seen seq", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int64, error) {
		r, err := q.GetConversationState(ctx, sqlcgen.GetConversationStateParams{TenantID: tenant, ConversationID: conversation})
		return r.SeenSeq, err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return 0, nil
	}
	return n, err
}

func claimed(err error) (bool, error) {
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// ClaimEmailAsk implements app.Repository.
func (Repo) ClaimEmailAsk(ctx context.Context, conversation uuid.UUID, now time.Time) (bool, error) {
	_, err := run(ctx, "claim email ask", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (uuid.UUID, error) {
		return q.ClaimEmailAsk(ctx, sqlcgen.ClaimEmailAskParams{TenantID: tenant, ConversationID: conversation, Now: now})
	})
	return claimed(err)
}

// ClaimNotice implements app.Repository.
func (Repo) ClaimNotice(ctx context.Context, conversation uuid.UUID, now, notAfter time.Time) (bool, error) {
	_, err := run(ctx, "claim notice", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (uuid.UUID, error) {
		return q.ClaimNotice(ctx, sqlcgen.ClaimNoticeParams{TenantID: tenant, ConversationID: conversation, Now: now, NotAfter: notAfter})
	})
	return claimed(err)
}

// AdvanceSeen implements app.Repository.
func (Repo) AdvanceSeen(ctx context.Context, conversation uuid.UUID, seq int64) (int64, error) {
	return run(ctx, "advance seen", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int64, error) {
		return q.AdvanceSeen(ctx, sqlcgen.AdvanceSeenParams{TenantID: tenant, ConversationID: conversation, Seq: seq})
	})
}

// MoveVisitors implements app.Repository (spec 0037): ids nil moves every visitor of from,
// otherwise those of ids still on from. It returns the ids it moved (nil for the second form).
func (Repo) MoveVisitors(ctx context.Context, from, to uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	return run(ctx, "move visitors", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]uuid.UUID, error) {
		if ids == nil {
			return q.MoveVisitorsOfContact(ctx, sqlcgen.MoveVisitorsOfContactParams{TenantID: tenant, FromID: &from, ToID: &to})
		}
		return nil, q.MoveVisitorsByIDs(ctx, sqlcgen.MoveVisitorsByIDsParams{TenantID: tenant, FromID: &from, ToID: &to, Ids: ids})
	})
}
