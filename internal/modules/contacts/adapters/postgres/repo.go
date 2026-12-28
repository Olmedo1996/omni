// Package postgres implements the contacts persistence port with sqlc. Every method runs
// in the transaction of the context (tx.From), so row level security applies, and for the
// company of the context: the tenant never comes from an argument.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Olmedo1996/omni/internal/modules/contacts/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/contacts/app"
	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

// PostgreSQL error codes and constraint names this adapter translates.
const (
	uniqueViolation     = "23505"
	foreignKeyViolation = "23503"
	emailIndex          = "contacts_unique_email"
	phoneIndex          = "contacts_unique_phone"
	// phoneKeyIndex holds every form of one number (spec 0065 §5.1).
	phoneKeyIndex = "contacts_unique_phone_key"
)

// Repo is the contacts repository. It has no state: the transaction and the company are
// in the context of each call.
type Repo struct{}

var _ app.Repository = Repo{}

// savepointKey carries the transaction of the innermost Savepoint, so the queries inside
// it run in the savepoint and not in the outer transaction.
type savepointKey struct{}

// querier returns the queries over the innermost transaction of ctx and the company.
func querier(ctx context.Context) (*sqlcgen.Queries, uuid.UUID, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, uuid.Nil, ptenancy.ErrNoTenant
	}
	if sp, ok := ctx.Value(savepointKey{}).(pgx.Tx); ok {
		return sqlcgen.New(sp), tenant, nil
	}
	t, err := tx.From(ctx)
	if err != nil {
		return nil, uuid.Nil, err
	}
	return sqlcgen.New(t), tenant, nil
}

// run executes fn with the queries and the company, translating errors. fn's "no rows"
// is domain.ErrNotFound.
func run[T any](ctx context.Context, what string, fn func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (T, error)) (T, error) {
	var zero T
	q, tenant, err := querier(ctx)
	if err != nil {
		return zero, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	v, err := fn(ctx, q, tenant)
	if err != nil {
		return zero, translate(what, err)
	}
	return v, nil
}

// translate maps a database error to a domain error. A *pgconn.PgError is never wrapped:
// its Detail holds the email or phone ("Key (tenant_id, email)=(…, ana@x.com) already
// exists") and the error may reach a log. Only the SQLSTATE and the constraint survive.
func translate(what string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch {
		case pg.Code == uniqueViolation && pg.ConstraintName == emailIndex:
			return domain.ErrDuplicateEmail
		case pg.Code == uniqueViolation && (pg.ConstraintName == phoneIndex || pg.ConstraintName == phoneKeyIndex):
			return domain.ErrDuplicatePhone
		case pg.Code == foreignKeyViolation && what == "insert identity" && strings.Contains(pg.ConstraintName, "connection"):
			return domain.ErrConnectionNotInTenant
		}
		return fmt.Errorf("contacts: %s: sqlstate %s (%s)", what, pg.Code, pg.ConstraintName)
	}
	return fmt.Errorf("contacts: %s: %w", what, err)
}

func toContact(c sqlcgen.Contact) domain.Contact {
	return domain.Contact{
		ID: c.ID, TenantID: c.TenantID, Name: c.Name, Email: c.Email, Phone: c.Phone,
		Version: int(c.Version), BlockedAt: c.BlockedAt, BlockedBy: c.BlockedBy, BlockReason: c.BlockReason,
		DeletedAt: c.DeletedAt, DeletedBy: c.DeletedBy, ErasedAt: c.ErasedAt,
		MergedIntoID: c.MergedIntoID, MergedAt: c.MergedAt,
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt, CustomAttributes: attrs(c.CustomAttributes),
		MarketingConsent: c.MarketingConsent, MarketingConsentAt: c.MarketingConsentAt,
		ProvedPhone: c.ProvedPhone, ProvedEmail: c.ProvedEmail, ProvedBy: c.ProvedBy,
	}
}

// attrs decodes the stored values. The column is a JSON object by a CHECK, so a failure means
// a broken row: it reads as no values rather than hiding the contact.
func attrs(raw []byte) map[string]any {
	v, err := customattrs.Decode(raw)
	if err != nil {
		return map[string]any{}
	}
	return v
}

func toContacts(rows []sqlcgen.Contact) []domain.Contact {
	out := make([]domain.Contact, len(rows))
	for i, r := range rows {
		out[i] = toContact(r)
	}
	return out
}

func toIdentity(i sqlcgen.ContactIdentity) domain.Identity {
	return domain.Identity{ID: i.ID, ContactID: i.ContactID, ConnectionID: i.ConnectionID, ExternalID: i.ExternalID, CreatedAt: i.CreatedAt, LastInboundAt: i.LastInboundAt}
}

func toNote(n sqlcgen.ContactNote) domain.Note {
	return domain.Note{ID: n.ID, ContactID: n.ContactID, AuthorID: n.AuthorUserID, Body: n.Body, EditedAt: n.EditedAt, CreatedAt: n.CreatedAt}
}

// maybe turns "no row" of a conditional write into (zero, false, nil).
func maybe(c domain.Contact, err error) (domain.Contact, bool, error) {
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Contact{}, false, nil
	}
	if err != nil {
		return domain.Contact{}, false, err
	}
	return c, true, nil
}

// InsertContact implements app.Repository.
func (Repo) InsertContact(ctx context.Context, n app.NewContact) (domain.Contact, bool, error) {
	c, err := run(ctx, "insert contact", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Contact, error) {
		r, err := q.InsertContact(ctx, sqlcgen.InsertContactParams{
			ID: n.ID, TenantID: tenant, Name: n.Name, Email: n.Email, Phone: n.Phone, CreatedBy: n.CreatedBy, Now: n.Now,
		})
		return toContact(r), err
	})
	return maybe(c, err)
}

// GetContact implements app.Repository.
func (Repo) GetContact(ctx context.Context, id uuid.UUID, lock app.Lock) (domain.Contact, error) {
	return run(ctx, "get contact", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Contact, error) {
		var (
			r   sqlcgen.Contact
			err error
		)
		switch lock {
		case app.LockUpdate:
			r, err = q.GetContactForUpdate(ctx, sqlcgen.GetContactForUpdateParams{TenantID: tenant, ID: id})
		case app.LockShare:
			r, err = q.GetContactForShare(ctx, sqlcgen.GetContactForShareParams{TenantID: tenant, ID: id})
		default:
			r, err = q.GetContact(ctx, sqlcgen.GetContactParams{TenantID: tenant, ID: id})
		}
		return toContact(r), err
	})
}

// FindByPhone implements app.Repository.
func (Repo) FindByPhone(ctx context.Context, phone string) (domain.Contact, error) {
	return run(ctx, "find contact by phone", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Contact, error) {
		r, err := q.FindContactByPhoneForUpdate(ctx, sqlcgen.FindContactByPhoneForUpdateParams{TenantID: tenant, Phone: &phone})
		return toContact(r), err
	})
}

// FindByEmail implements app.Repository.
func (Repo) FindByEmail(ctx context.Context, email string) (domain.Contact, error) {
	return run(ctx, "find contact by email", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Contact, error) {
		r, err := q.FindContactByEmailForUpdate(ctx, sqlcgen.FindContactByEmailForUpdateParams{TenantID: tenant, Email: &email})
		return toContact(r), err
	})
}

// LookupByPhone implements app.Repository.
func (Repo) LookupByPhone(ctx context.Context, phone string) (domain.Contact, error) {
	return run(ctx, "lookup contact by phone", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Contact, error) {
		r, err := q.FindContactByPhone(ctx, sqlcgen.FindContactByPhoneParams{TenantID: tenant, Phone: &phone})
		return toContact(r), err
	})
}

// LookupByEmail implements app.Repository.
func (Repo) LookupByEmail(ctx context.Context, email string) (domain.Contact, error) {
	return run(ctx, "lookup contact by email", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Contact, error) {
		r, err := q.FindContactByEmail(ctx, sqlcgen.FindContactByEmailParams{TenantID: tenant, Email: &email})
		return toContact(r), err
	})
}

// UpdateContact implements app.Repository.
func (Repo) UpdateContact(ctx context.Context, c app.ContactChange) (domain.Contact, error) {
	out, err := run(ctx, "update contact", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Contact, error) {
		r, err := q.UpdateContact(ctx, sqlcgen.UpdateContactParams{
			Name: c.Name, Email: c.Email, Phone: c.Phone, Now: c.Now,
			TenantID: tenant, ID: c.ID, Version: int32(c.Version), //nolint:gosec // versions start at 1 and grow by 1
		})
		return toContact(r), err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Contact{}, domain.ErrVersionConflict
	}
	return out, err
}

// SetNameIfEmpty implements app.Repository.
func (Repo) SetNameIfEmpty(ctx context.Context, id uuid.UUID, name string, now time.Time) error {
	_, err := run(ctx, "set name", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.SetContactNameIfEmpty(ctx, sqlcgen.SetContactNameIfEmptyParams{Name: &name, Now: now, TenantID: tenant, ID: id})
	})
	return err
}

// Block implements app.Repository.
func (Repo) Block(ctx context.Context, id, by uuid.UUID, reason *string, now time.Time) (domain.Contact, bool, error) {
	c, err := run(ctx, "block contact", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Contact, error) {
		r, err := q.BlockContact(ctx, sqlcgen.BlockContactParams{Now: now, BlockedBy: &by, BlockReason: reason, TenantID: tenant, ID: id})
		return toContact(r), err
	})
	return maybe(c, err)
}

// Unblock implements app.Repository.
func (Repo) Unblock(ctx context.Context, id uuid.UUID, now time.Time) (domain.Contact, bool, error) {
	c, err := run(ctx, "unblock contact", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Contact, error) {
		r, err := q.UnblockContact(ctx, sqlcgen.UnblockContactParams{Now: now, TenantID: tenant, ID: id})
		return toContact(r), err
	})
	return maybe(c, err)
}

// SoftDelete implements app.Repository.
func (Repo) SoftDelete(ctx context.Context, id, by uuid.UUID, now time.Time) (domain.Contact, bool, error) {
	c, err := run(ctx, "delete contact", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Contact, error) {
		r, err := q.SoftDeleteContact(ctx, sqlcgen.SoftDeleteContactParams{Now: now, DeletedBy: &by, TenantID: tenant, ID: id})
		return toContact(r), err
	})
	return maybe(c, err)
}

// Restore implements app.Repository.
func (Repo) Restore(ctx context.Context, id uuid.UUID, now time.Time) (domain.Contact, bool, error) {
	c, err := run(ctx, "restore contact", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Contact, error) {
		r, err := q.RestoreContact(ctx, sqlcgen.RestoreContactParams{Now: now, TenantID: tenant, ID: id})
		return toContact(r), err
	})
	return maybe(c, err)
}

// RestoreByMessage implements app.Repository.
func (Repo) RestoreByMessage(ctx context.Context, id uuid.UUID, now time.Time) (domain.Contact, bool, error) {
	c, err := run(ctx, "restore contact by message", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Contact, error) {
		r, err := q.RestoreContactByMessage(ctx, sqlcgen.RestoreContactByMessageParams{Now: now, TenantID: tenant, ID: id})
		return toContact(r), err
	})
	return maybe(c, err)
}

// Erase implements app.Repository.
func (Repo) Erase(ctx context.Context, id, by uuid.UUID, now time.Time) (domain.Contact, bool, error) {
	c, err := run(ctx, "erase contact", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Contact, error) {
		r, err := q.EraseContact(ctx, sqlcgen.EraseContactParams{Now: now, ErasedBy: &by, TenantID: tenant, ID: id})
		return toContact(r), err
	})
	return maybe(c, err)
}

func blockedFilter(b *bool) pgtype.Bool {
	if b == nil {
		return pgtype.Bool{}
	}
	return pgtype.Bool{Bool: *b, Valid: true}
}

// searchArgs returns the LIKE patterns of the search, or nil when there is none.
func searchArgs(s domain.Search) (pattern, digits *string) {
	if s.None() {
		return nil, nil
	}
	pattern = &s.Pattern
	if s.Digits != "" {
		digits = &s.Digits
	}
	return pattern, digits
}

// ListByName implements app.Repository.
func (Repo) ListByName(ctx context.Context, f app.ListFilter) ([]app.NamedContact, error) {
	rows, err := run(ctx, "list contacts by name", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.ListContactsByNameRow, error) {
		p := sqlcgen.ListContactsByNameParams{
			TenantID: tenant, Deleted: f.Deleted, Blocked: blockedFilter(f.Blocked), RowLimit: int32(f.Limit), //nolint:gosec // page size is bounded by the caller
		}
		p.QPattern, p.QDigits = searchArgs(f.Search)
		if f.After != nil {
			p.AfterSet, p.AfterNameNull, p.AfterKey, p.AfterID = true, f.After.NameIsNull, f.After.Key, f.After.ID
		}
		return q.ListContactsByName(ctx, p)
	})
	out := make([]app.NamedContact, len(rows))
	for i, r := range rows {
		out[i] = app.NamedContact{Contact: toContact(r.Contact), SortKey: r.SortKey}
	}
	return out, err
}

// ListByCreated implements app.Repository.
func (Repo) ListByCreated(ctx context.Context, f app.ListFilter) ([]domain.Contact, error) {
	rows, err := run(ctx, "list contacts by created", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.Contact, error) {
		p := sqlcgen.ListContactsByCreatedParams{
			TenantID: tenant, Deleted: f.Deleted, Blocked: blockedFilter(f.Blocked), RowLimit: int32(f.Limit), //nolint:gosec // page size is bounded by the caller
		}
		p.QPattern, p.QDigits = searchArgs(f.Search)
		if f.After != nil {
			p.AfterSet, p.AfterCreatedAt, p.AfterID = true, f.After.CreatedAt, f.After.ID
		}
		return q.ListContactsByCreated(ctx, p)
	})
	return toContacts(rows), err
}

// FindIdentity implements app.Repository.
func (Repo) FindIdentity(ctx context.Context, connectionID uuid.UUID, externalID string) (domain.Identity, error) {
	return run(ctx, "find identity", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Identity, error) {
		r, err := q.FindIdentity(ctx, sqlcgen.FindIdentityParams{TenantID: tenant, ConnectionID: connectionID, ExternalID: externalID})
		return toIdentity(r), err
	})
}

// TouchInbound implements app.Repository.
func (Repo) TouchInbound(ctx context.Context, connectionID uuid.UUID, externalID string, at time.Time) error {
	_, err := run(ctx, "touch identity inbound", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.TouchIdentityInbound(ctx, sqlcgen.TouchIdentityInboundParams{
			At: at, TenantID: tenant, ConnectionID: connectionID, ExternalID: externalID,
		})
	})
	return err
}

// ReplyIdentity implements app.Repository.
func (Repo) ReplyIdentity(ctx context.Context, contactID, connectionID uuid.UUID) (domain.Identity, error) {
	return run(ctx, "reply identity", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Identity, error) {
		r, err := q.ReplyIdentity(ctx, sqlcgen.ReplyIdentityParams{TenantID: tenant, ContactID: contactID, ConnectionID: connectionID})
		return toIdentity(r), err
	})
}

// InsertIdentity implements app.Repository.
func (Repo) InsertIdentity(ctx context.Context, n app.NewIdentity) (domain.Identity, bool, error) {
	i, err := run(ctx, "insert identity", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Identity, error) {
		r, err := q.InsertIdentity(ctx, sqlcgen.InsertIdentityParams{
			ID: n.ID, TenantID: tenant, ContactID: n.ContactID, ConnectionID: n.ConnectionID, ExternalID: n.ExternalID, Now: n.Now,
		})
		return toIdentity(r), err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Identity{}, false, nil
	}
	return i, err == nil, err
}

// ListIdentities implements app.Repository.
func (Repo) ListIdentities(ctx context.Context, contactID uuid.UUID) ([]domain.Identity, error) {
	rows, err := run(ctx, "list identities", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.ContactIdentity, error) {
		return q.ListIdentitiesByContact(ctx, sqlcgen.ListIdentitiesByContactParams{TenantID: tenant, ContactID: contactID})
	})
	out := make([]domain.Identity, len(rows))
	for i, r := range rows {
		out[i] = toIdentity(r)
	}
	return out, err
}

// DeleteIdentities implements app.Repository.
func (Repo) DeleteIdentities(ctx context.Context, contactID uuid.UUID) error {
	_, err := run(ctx, "delete identities", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.DeleteIdentitiesByContact(ctx, sqlcgen.DeleteIdentitiesByContactParams{TenantID: tenant, ContactID: contactID})
	})
	return err
}

// InsertNote implements app.Repository.
func (Repo) InsertNote(ctx context.Context, n app.NewNote) (domain.Note, error) {
	return run(ctx, "insert note", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Note, error) {
		r, err := q.InsertNote(ctx, sqlcgen.InsertNoteParams{
			ID: n.ID, TenantID: tenant, ContactID: n.ContactID, AuthorUserID: n.AuthorID, Body: n.Body, Now: n.Now,
		})
		return toNote(r), err
	})
}

// GetNote implements app.Repository.
func (Repo) GetNote(ctx context.Context, contactID, id uuid.UUID) (domain.Note, error) {
	return run(ctx, "get note", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Note, error) {
		r, err := q.GetNote(ctx, sqlcgen.GetNoteParams{TenantID: tenant, ContactID: contactID, ID: id})
		return toNote(r), err
	})
}

// ListNotes implements app.Repository.
func (Repo) ListNotes(ctx context.Context, contactID uuid.UUID, after *app.PageAfter, limit int) ([]domain.Note, error) {
	rows, err := run(ctx, "list notes", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.ContactNote, error) {
		p := sqlcgen.ListNotesParams{TenantID: tenant, ContactID: contactID, RowLimit: int32(limit)} //nolint:gosec // page size is bounded by the caller
		if after != nil {
			p.AfterSet, p.AfterCreatedAt, p.AfterID = true, after.CreatedAt, after.ID
		}
		return q.ListNotes(ctx, p)
	})
	out := make([]domain.Note, len(rows))
	for i, r := range rows {
		out[i] = toNote(r)
	}
	return out, err
}

// UpdateNote implements app.Repository.
func (Repo) UpdateNote(ctx context.Context, contactID, id uuid.UUID, body string, now time.Time) (domain.Note, error) {
	return run(ctx, "update note", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Note, error) {
		r, err := q.UpdateNote(ctx, sqlcgen.UpdateNoteParams{Body: body, Now: now, TenantID: tenant, ContactID: contactID, ID: id})
		return toNote(r), err
	})
}

// DeleteNote implements app.Repository.
func (Repo) DeleteNote(ctx context.Context, contactID, id uuid.UUID) (bool, error) {
	return run(ctx, "delete note", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (bool, error) {
		n, err := q.DeleteNote(ctx, sqlcgen.DeleteNoteParams{TenantID: tenant, ContactID: contactID, ID: id})
		return n > 0, err
	})
}

// DeleteNotes implements app.Repository.
func (Repo) DeleteNotes(ctx context.Context, contactID uuid.UUID) error {
	_, err := run(ctx, "delete notes", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.DeleteNotesByContact(ctx, sqlcgen.DeleteNotesByContactParams{TenantID: tenant, ContactID: contactID})
	})
	return err
}

// InsertEvent implements app.Repository.
func (Repo) InsertEvent(ctx context.Context, n app.NewEvent) error {
	_, err := run(ctx, "insert event", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.InsertEvent(ctx, sqlcgen.InsertEventParams{
			ID: n.ID, TenantID: tenant, ContactID: n.ContactID, Kind: string(n.Kind), Fields: n.Fields, ActorUserID: n.ActorID, Now: n.Now,
			OtherContactID: n.OtherContactID, MergeID: n.MergeID,
		})
	})
	return err
}

// ListEvents implements app.Repository.
func (Repo) ListEvents(ctx context.Context, contactID uuid.UUID, after *app.PageAfter, limit int) ([]domain.HistoryEntry, error) {
	rows, err := run(ctx, "list events", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.ContactEvent, error) {
		p := sqlcgen.ListEventsParams{TenantID: tenant, ContactID: contactID, RowLimit: int32(limit)} //nolint:gosec // page size is bounded by the caller
		if after != nil {
			p.AfterSet, p.AfterCreatedAt, p.AfterID = true, after.CreatedAt, after.ID
		}
		return q.ListEvents(ctx, p)
	})
	out := make([]domain.HistoryEntry, len(rows))
	for i, r := range rows {
		out[i] = domain.HistoryEntry{
			ID: r.ID, ContactID: r.ContactID, Kind: domain.EventKind(r.Kind), Fields: r.Fields, ActorID: r.ActorUserID, CreatedAt: r.CreatedAt,
			OtherContactID: r.OtherContactID, MergeID: r.MergeID,
		}
	}
	return out, err
}

// Savepoint implements app.Repository: pgx opens a SAVEPOINT when Begin is called on a
// transaction.
func (Repo) Savepoint(ctx context.Context, fn func(ctx context.Context) error) error {
	var parent pgx.Tx
	if sp, ok := ctx.Value(savepointKey{}).(pgx.Tx); ok {
		parent = sp
	} else {
		t, err := tx.From(ctx)
		if err != nil {
			return err
		}
		parent = t
	}
	sp, err := parent.Begin(ctx)
	if err != nil {
		return translate("savepoint", err)
	}
	if err := fn(context.WithValue(ctx, savepointKey{}, sp)); err != nil {
		// The rollback runs even if ctx was cancelled, so the connection is left usable.
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), QueryTimeout)
		defer cancel()
		if rbErr := sp.Rollback(rctx); rbErr != nil {
			return errors.Join(err, translate("rollback savepoint", rbErr))
		}
		return err
	}
	if err := sp.Commit(ctx); err != nil {
		return translate("release savepoint", err)
	}
	return nil
}

// SetAttributes implements app.Repository. No row: the contact is deleted.
func (Repo) SetAttributes(ctx context.Context, id uuid.UUID, set []byte, unset []string, now time.Time) (domain.Contact, error) {
	if unset == nil {
		unset = []string{}
	}
	c, err := run(ctx, "set attributes", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.Contact, error) {
		return q.SetContactAttributes(ctx, sqlcgen.SetContactAttributesParams{Set: set, Unset: unset, Now: now, TenantID: tenant, ID: id})
	})
	return toContact(c), err
}

// ReplaceAttributes implements app.Repository.
func (Repo) ReplaceAttributes(ctx context.Context, id uuid.UUID, values map[string]any) error {
	_, err := run(ctx, "replace attributes", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.ReplaceContactAttributes(ctx, sqlcgen.ReplaceContactAttributesParams{Attrs: customattrs.Encode(values), TenantID: tenant, ID: id})
	})
	return err
}

// CountAttribute implements app.Repository.
func (Repo) CountAttribute(ctx context.Context, key string) (int64, error) {
	return run(ctx, "count attribute", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int64, error) {
		return q.CountContactAttribute(ctx, sqlcgen.CountContactAttributeParams{TenantID: tenant, Path: customattrs.Path(key)})
	})
}

// CountAttributeOptions implements app.Repository.
func (Repo) CountAttributeOptions(ctx context.Context, key string, options []string) (int64, error) {
	return run(ctx, "count attribute options", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int64, error) {
		return q.CountContactAttributeOptions(ctx, sqlcgen.CountContactAttributeOptionsParams{TenantID: tenant, Key: key, Options: options})
	})
}

// PurgeAttribute implements app.Repository.
func (Repo) PurgeAttribute(ctx context.Context, key string, limit int) (int64, error) {
	return run(ctx, "purge attribute", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int64, error) {
		return q.PurgeContactAttribute(ctx, sqlcgen.PurgeContactAttributeParams{
			Key: key, TenantID: tenant, Path: customattrs.Path(key), Lim: int32(limit), //nolint:gosec // bounded by the caller
		})
	})
}

// SetConsent implements app.Repository (spec 0059).
func (Repo) SetConsent(ctx context.Context, id uuid.UUID, status string, now time.Time) (domain.Contact, bool, error) {
	c, err := run(ctx, "set contact consent", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Contact, error) {
		r, err := q.SetContactConsent(ctx, sqlcgen.SetContactConsentParams{Status: status, Now: now, TenantID: tenant, ID: id})
		return toContact(r), err
	})
	return maybe(c, err)
}

// InsertConsentEvent implements app.Repository.
func (Repo) InsertConsentEvent(ctx context.Context, e app.NewConsentEvent) error {
	_, err := run(ctx, "insert consent event", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.InsertConsentEvent(ctx, sqlcgen.InsertConsentEventParams{
			ID: e.ID, TenantID: tenant, ContactID: e.ContactID, Status: e.Status, Source: e.Source,
			ActorID: e.ActorID, Note: e.Note, Now: e.Now,
		})
	})
	return err
}

// ListConsentEvents implements app.Repository.
func (Repo) ListConsentEvents(ctx context.Context, contact uuid.UUID) ([]app.ConsentEvent, error) {
	return run(ctx, "list consent events", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]app.ConsentEvent, error) {
		rows, err := q.ListConsentEvents(ctx, sqlcgen.ListConsentEventsParams{TenantID: tenant, ContactID: contact})
		out := make([]app.ConsentEvent, len(rows))
		for i, r := range rows {
			out[i] = app.ConsentEvent{ID: r.ID, Status: r.Status, Source: r.Source, ActorID: r.ActorID, Note: r.Note, CreatedAt: r.CreatedAt}
		}
		return out, err
	})
}
