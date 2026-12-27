package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Olmedo1996/omni/internal/modules/contacts/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/contacts/app"
	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
	"github.com/Olmedo1996/omni/internal/platform/listfilter"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// The two orders of the contacts list (db/queries/contacts ListContactsByName and
// ListContactsByCreated) with the condition of a filter of spec 0038 in place of %s. Their
// parameters come first; the filter's after.
const (
	filteredByNameSQL = `SELECT ct.*, COALESCE(lower(ct.name), '')::text AS sort_key FROM contacts ct
WHERE ct.tenant_id = $1
  AND (ct.deleted_at IS NOT NULL) = $2::bool
  AND ct.merged_into_id IS NULL
  AND ($3::bool IS NULL OR (ct.blocked_at IS NOT NULL) = $3::bool)
  AND ($4::text IS NULL
       OR lower(ct.name) LIKE $4::text
       OR ct.email LIKE $4::text
       OR ($5::text IS NOT NULL AND ct.phone LIKE $5::text))
  AND (
    NOT $6::bool
    OR (NOT $7::bool AND (
         ct.name IS NULL
         OR lower(ct.name) COLLATE "C" > $8::text
         OR (lower(ct.name) COLLATE "C" = $8::text AND ct.id > $9::uuid)))
    OR ($7::bool AND ct.name IS NULL AND ct.id > $9::uuid)
  )
  AND (%s)
ORDER BY (ct.name IS NULL), (lower(ct.name) COLLATE "C"), ct.id
LIMIT $10`
	filteredByNameParams = 10

	filteredByCreatedSQL = `SELECT ct.* FROM contacts ct
WHERE ct.tenant_id = $1
  AND (ct.deleted_at IS NOT NULL) = $2::bool
  AND ct.merged_into_id IS NULL
  AND ($3::bool IS NULL OR (ct.blocked_at IS NOT NULL) = $3::bool)
  AND ($4::text IS NULL
       OR lower(ct.name) LIKE $4::text
       OR ct.email LIKE $4::text
       OR ($5::text IS NOT NULL AND ct.phone LIKE $5::text))
  AND (NOT $6::bool OR (ct.created_at, ct.id) < ($7::timestamptz, $8::uuid))
  AND (%s)
ORDER BY ct.created_at DESC, ct.id DESC
LIMIT $9`
	filteredByCreatedParams = 9
)

// channelCondition holds when the contact has an identity on a connection of one of the
// providers of the parameter.
const channelCondition = `EXISTS (SELECT 1 FROM contact_identities i
  JOIN channel_connections cc ON cc.tenant_id = i.tenant_id AND cc.id = i.connection_id
  WHERE i.tenant_id = ct.tenant_id AND i.contact_id = %s AND cc.provider = ANY(%s::text[]))`

// filterFields are the fields of a filter of the contacts list (spec 0038 §7).
func filterFields(f *app.AdvancedFilter) listfilter.Fields {
	return func(name string) (listfilter.Spec, bool) {
		switch name {
		case "created_at":
			return listfilter.Spec{Kind: listfilter.KindTimestamp, Column: "ct.created_at"}, true
		case "blocked":
			return listfilter.Spec{Kind: listfilter.KindBool, Column: "(ct.blocked_at IS NOT NULL)"}, true
		case "channel":
			return listfilter.Spec{Kind: listfilter.KindTag, Column: "ct.id", Tags: channelCondition}, true
		}
		if key, ok := strings.CutPrefix(name, "attr."); ok {
			t, ok := f.Attributes[key]
			if !ok {
				// A deleted attribute a saved view still names: its condition is left out (spec 0038 §4).
				return listfilter.Spec{Kind: listfilter.KindIgnored}, true
			}
			return listfilter.Spec{Kind: listfilter.KindAttr, Column: "ct.custom_attributes", Key: key, Attr: t}, true
		}
		return listfilter.Spec{}, false
	}
}

func compileFilter(f *app.AdvancedFilter, first int) (string, []any, error) {
	b := listfilter.NewBuilder(first)
	cond, err := listfilter.Compile(f.Filter, filterFields(f), b, f.Now)
	if err != nil {
		return "", nil, err
	}
	if cond == "" {
		cond = "true"
	}
	return cond, b.Args(), nil
}

type namedRow struct {
	sqlcgen.Contact
	SortKey string
}

var (
	nilUUID = uuid.Nil
	epoch   = time.Time{}
)

func tenantOf(ctx context.Context) (uuid.UUID, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return uuid.Nil, ptenancy.ErrNoTenant
	}
	return tenant, nil
}

func queryFiltered[T any](ctx context.Context, sqlText string, args []any) ([]T, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	rows, err := t.Query(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("contacts: filtered list: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[T])
	if err != nil {
		return nil, fmt.Errorf("contacts: filtered list: %w", err)
	}
	return out, nil
}

// ListByNameFiltered implements app.Repository.
func (Repo) ListByNameFiltered(ctx context.Context, f app.ListFilter, adv *app.AdvancedFilter) ([]app.NamedContact, error) {
	tenant, err := tenantOf(ctx)
	if err != nil {
		return nil, err
	}
	cond, extra, err := compileFilter(adv, filteredByNameParams+1)
	if err != nil {
		return nil, err
	}
	pattern, digits := searchArgs(f.Search)
	args := []any{tenant, f.Deleted, blockedFilter(f.Blocked), pattern, digits, false, false, "", nilUUID, int32(f.Limit)} //nolint:gosec // bounded by the caller
	if f.After != nil {
		args[5], args[6], args[7], args[8] = true, f.After.NameIsNull, f.After.Key, f.After.ID
	}
	rows, err := queryFiltered[namedRow](ctx, fmt.Sprintf(filteredByNameSQL, cond), append(args, extra...))
	if err != nil {
		return nil, err
	}
	out := make([]app.NamedContact, len(rows))
	for i, r := range rows {
		out[i] = app.NamedContact{Contact: toContact(r.Contact), SortKey: r.SortKey}
	}
	return out, nil
}

// ListByCreatedFiltered implements app.Repository.
func (Repo) ListByCreatedFiltered(ctx context.Context, f app.ListFilter, adv *app.AdvancedFilter) ([]domain.Contact, error) {
	tenant, err := tenantOf(ctx)
	if err != nil {
		return nil, err
	}
	cond, extra, err := compileFilter(adv, filteredByCreatedParams+1)
	if err != nil {
		return nil, err
	}
	pattern, digits := searchArgs(f.Search)
	args := []any{tenant, f.Deleted, blockedFilter(f.Blocked), pattern, digits, false, epoch, nilUUID, int32(f.Limit)} //nolint:gosec // bounded by the caller
	if f.After != nil {
		args[5], args[6], args[7] = true, f.After.CreatedAt, f.After.ID
	}
	rows, err := queryFiltered[sqlcgen.Contact](ctx, fmt.Sprintf(filteredByCreatedSQL, cond), append(args, extra...))
	if err != nil {
		return nil, err
	}
	return toContacts(rows), nil
}

// The contacts of a campaign (spec 0059): in id order after $2, and their counts. Deleted and
// merged contacts are never part of an audience.
const (
	audienceSQL = `SELECT ct.id, ct.name, ct.email, ct.phone, ct.marketing_consent, (ct.blocked_at IS NOT NULL), ct.custom_attributes
FROM contacts ct
WHERE ct.tenant_id = $1 AND ct.deleted_at IS NULL AND ct.merged_into_id IS NULL AND ct.id > $2::uuid
  AND (%s)
ORDER BY ct.id
LIMIT $3`
	audienceParams = 3

	countAudienceSQL = `SELECT count(*),
  count(*) FILTER (WHERE ct.blocked_at IS NOT NULL),
  count(*) FILTER (WHERE ct.phone IS NULL),
  count(*) FILTER (WHERE ct.email IS NULL),
  count(*) FILTER (WHERE ct.blocked_at IS NULL AND ct.marketing_consent = 'granted'),
  count(*) FILTER (WHERE ct.blocked_at IS NULL AND ct.marketing_consent = 'unknown'),
  count(*) FILTER (WHERE ct.blocked_at IS NULL AND ct.marketing_consent = 'revoked'),
  count(*) FILTER (WHERE ct.blocked_at IS NULL AND ct.phone IS NOT NULL AND ct.marketing_consent = 'granted'),
  count(*) FILTER (WHERE ct.blocked_at IS NULL AND ct.phone IS NOT NULL AND ct.marketing_consent <> 'revoked'),
  count(*) FILTER (WHERE ct.blocked_at IS NULL AND ct.email IS NOT NULL AND ct.marketing_consent = 'granted'),
  count(*) FILTER (WHERE ct.blocked_at IS NULL AND ct.email IS NOT NULL AND ct.marketing_consent <> 'revoked')
FROM contacts ct
WHERE ct.tenant_id = $1 AND ct.deleted_at IS NULL AND ct.merged_into_id IS NULL
  AND (%s)`
	countAudienceParams = 1
)

type audienceRow struct {
	ID                 uuid.UUID
	Name, Email, Phone *string
	Consent            string
	Blocked            bool
	Attrs              []byte
}

// Audience implements app.Repository.
func (Repo) Audience(ctx context.Context, adv *app.AdvancedFilter, after uuid.UUID, limit int) ([]app.AudienceContact, error) {
	tenant, err := tenantOf(ctx)
	if err != nil {
		return nil, err
	}
	cond, fargs, err := compileFilter(adv, audienceParams+1)
	if err != nil {
		return nil, err
	}
	args := append([]any{tenant, after, limit}, fargs...)
	rows, err := queryFiltered[audienceRow](ctx, fmt.Sprintf(audienceSQL, cond), args)
	if err != nil {
		return nil, err
	}
	out := make([]app.AudienceContact, len(rows))
	for i, r := range rows {
		out[i] = app.AudienceContact{ID: r.ID, Name: r.Name, Email: r.Email, Phone: r.Phone, Consent: r.Consent,
			Blocked: r.Blocked, CustomAttributes: attrs(r.Attrs)}
	}
	return out, nil
}

type countRow struct {
	Total, Blocked, NoPhone, NoEmail, Granted, Unknown, Revoked, PhoneGranted, PhoneNotRevoked, EmailGranted, EmailNotRevoked int64
}

// CountAudience implements app.Repository.
func (Repo) CountAudience(ctx context.Context, adv *app.AdvancedFilter) (app.AudienceCounts, error) {
	tenant, err := tenantOf(ctx)
	if err != nil {
		return app.AudienceCounts{}, err
	}
	cond, fargs, err := compileFilter(adv, countAudienceParams+1)
	if err != nil {
		return app.AudienceCounts{}, err
	}
	args := append([]any{tenant}, fargs...)
	rows, err := queryFiltered[countRow](ctx, fmt.Sprintf(countAudienceSQL, cond), args)
	if err != nil || len(rows) == 0 {
		return app.AudienceCounts{}, err
	}
	r := rows[0]
	return app.AudienceCounts{Total: int(r.Total), Blocked: int(r.Blocked), NoPhone: int(r.NoPhone), NoEmail: int(r.NoEmail),
		Granted: int(r.Granted), Unknown: int(r.Unknown), Revoked: int(r.Revoked),
		PhoneGranted: int(r.PhoneGranted), PhoneNotRevoked: int(r.PhoneNotRevoked),
		EmailGranted: int(r.EmailGranted), EmailNotRevoked: int(r.EmailNotRevoked)}, nil
}
