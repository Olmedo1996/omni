package app

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
)

// Actions of the security log (spec 0007 §7).
const (
	ActionBlock   = "block"
	ActionUnblock = "unblock"
	ActionDelete  = "delete"
	ActionRestore = "restore"
	ActionErase   = "erase"
	ActionMerge   = "merge"
	ActionUnmerge = "unmerge"
)

// SecurityEvent is a log entry about a sensitive action. It holds only ids, the action and
// a result: never a name, an email, a phone, a block reason or an external id.
type SecurityEvent struct {
	Action   string
	Result   string
	TenantID uuid.UUID
	Actor    uuid.UUID
	Contact  uuid.UUID
}

func (s *Service) securityEvent(ctx context.Context, e SecurityEvent) {
	attrs := []slog.Attr{slog.String("action", e.Action), slog.String("result", e.Result)}
	for _, a := range []struct {
		k string
		v uuid.UUID
	}{{"tenant_id", e.TenantID}, {"actor_user_id", e.Actor}, {"contact_id", e.Contact}} {
		if a.v != uuid.Nil {
			attrs = append(attrs, slog.String(a.k, a.v.String()))
		}
	}
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "contacts event", attrs...)
}
