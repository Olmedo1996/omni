// Package postgres reads and purges the audit log (spec 0050). The filters vary, so the list
// is built here rather than by sqlc; every value is a parameter.
package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/audit/app"
	"github.com/Olmedo1996/omni/internal/modules/audit/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Repo implements app.Repo.
type Repo struct{}

var _ app.Repo = Repo{}

type change struct {
	Old     any  `json:"old"`
	New     any  `json:"new"`
	Changed bool `json:"changed"`
}

// List is the entries of the company of the transaction, newest first.
func (Repo) List(ctx context.Context, f domain.Filter, after *domain.Cursor, limit int) ([]domain.Entry, error) {
	q, err := tx.From(ctx)
	if err != nil {
		return nil, err
	}
	tenant, _, _ := tx.Scope(ctx)
	where := []string{"tenant_id = $1"}
	args := []any{tenant}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.ActorID != uuid.Nil {
		add("actor_id = $%d", f.ActorID)
	}
	if f.Action != "" {
		add("action = $%d", f.Action)
	}
	if f.TargetType != "" {
		add("target_type = $%d", f.TargetType)
	}
	if f.TargetID != uuid.Nil {
		add("target_id = $%d", f.TargetID)
	}
	if !f.From.IsZero() {
		add("at >= $%d", f.From)
	}
	if !f.To.IsZero() {
		add("at < $%d", f.To)
	}
	if after != nil {
		args = append(args, after.At, after.ID)
		where = append(where, fmt.Sprintf("(at, id) < ($%d, $%d)", len(args)-1, len(args)))
	}
	args = append(args, limit)
	rows, err := q.Query(ctx, `SELECT id, at, actor_type, actor_id, actor_label, action, target_type, target_id,
		target_label, changes, ip, user_agent, request_id
		FROM audit_events WHERE `+strings.Join(where, " AND ")+
		fmt.Sprintf(" ORDER BY at DESC, id DESC LIMIT $%d", len(args)), args...)
	if err != nil {
		return nil, fmt.Errorf("audit: list: %w", err)
	}
	defer rows.Close()
	var out []domain.Entry
	for rows.Next() {
		var (
			e                 domain.Entry
			actorID, targetID *uuid.UUID
			raw               []byte
			ip                *netip.Addr
		)
		if err := rows.Scan(&e.ID, &e.At, &e.ActorType, &actorID, &e.ActorLabel, &e.Action, &e.TargetType, &targetID,
			&e.TargetLabel, &raw, &ip, &e.UserAgent, &e.RequestID); err != nil {
			return nil, fmt.Errorf("audit: scan: %w", err)
		}
		if actorID != nil {
			e.ActorID = *actorID
		}
		if targetID != nil {
			e.TargetID = *targetID
		}
		if ip != nil {
			e.IP = ip.String()
		}
		var cs map[string]change
		if err := json.Unmarshal(raw, &cs); err != nil {
			return nil, fmt.Errorf("audit: changes: %w", err)
		}
		e.Changes = make(map[string]domain.Change, len(cs))
		for k, c := range cs {
			e.Changes[k] = domain.Change{Old: c.Old, New: c.New, Secret: c.Changed}
		}
		e.At = e.At.UTC()
		out = append(out, e)
	}
	return out, rows.Err()
}

// Purge deletes up to batch entries older than before, the only delete the table allows.
func (Repo) Purge(ctx context.Context, before time.Time, batch int) (int64, error) {
	q, err := tx.From(ctx)
	if err != nil {
		return 0, err
	}
	if _, err := q.Exec(ctx, `SELECT set_config('omni.audit_purge', 'on', true)`); err != nil {
		return 0, err
	}
	tag, err := q.Exec(ctx, `DELETE FROM audit_events WHERE id IN (
		SELECT id FROM audit_events WHERE tenant_id = current_setting('app.tenant_id')::uuid AND at < $1 LIMIT $2)`, before, batch)
	if err != nil {
		return 0, fmt.Errorf("audit: purge: %w", err)
	}
	return tag.RowsAffected(), nil
}

// TenantIDs are every company (a global table).
func (Repo) TenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	q, err := tx.From(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `SELECT id FROM tenants ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
