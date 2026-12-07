package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/netip"

	"github.com/google/uuid"
)

// Event is a security log entry of spec 0004 §10. It holds only ids, roles and a
// result: never an email, a token or the installation code.
type Event struct {
	Name     string
	Result   string
	TenantID uuid.UUID
	Actor    uuid.UUID
	Target   uuid.UUID
	// OldRole and NewRole of a role change.
	OldRole, NewRole string
	// IPKey is the HMAC of the client IP (IPKey), for anonymous routes.
	IPKey string
}

func (s *Service) securityEvent(ctx context.Context, e Event) {
	attrs := []slog.Attr{slog.String("event", e.Name), slog.String("result", e.Result)}
	for _, a := range []struct {
		k string
		v uuid.UUID
	}{{"tenant_id", e.TenantID}, {"actor_user_id", e.Actor}, {"target_user_id", e.Target}} {
		if a.v != uuid.Nil {
			attrs = append(attrs, slog.String(a.k, a.v.String()))
		}
	}
	if e.OldRole != "" {
		attrs = append(attrs, slog.String("old_role", e.OldRole))
	}
	if e.NewRole != "" {
		attrs = append(attrs, slog.String("new_role", e.NewRole))
	}
	if e.IPKey != "" {
		attrs = append(attrs, slog.String("ip_hmac", e.IPKey))
	}
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "tenancy event", attrs...)
}

// IPKey is a short HMAC of an IP with key, for logs. Empty for an invalid IP.
func IPKey(key []byte, ip netip.Addr) string {
	if !ip.IsValid() {
		return ""
	}
	mac := hmac.New(sha256.New, key)
	b, _ := ip.Unmap().MarshalBinary()
	mac.Write(b)
	return hex.EncodeToString(mac.Sum(nil))[:16]
}

// result names the outcome of a use case for logs and metrics.
func result(err error) string {
	if err == nil {
		return "ok"
	}
	return errorCode(err)
}
