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

// securityEvent logs an authentication event (spec 0003 §10). It accepts only ids and a
// result: never an email, a password, a token or a clear IP. ipKey is the HMAC of the IP
// (see IPKey), so events of one client can be correlated without storing its address.
func (s *Service) securityEvent(ctx context.Context, event, result string, userID, sessionID uuid.UUID, ipKey string) {
	attrs := []slog.Attr{slog.String("event", event), slog.String("result", result)}
	if userID != uuid.Nil {
		attrs = append(attrs, slog.String("user_id", userID.String()))
	}
	if sessionID != uuid.Nil {
		attrs = append(attrs, slog.String("session_id", sessionID.String()))
	}
	if ipKey != "" {
		attrs = append(attrs, slog.String("ip_hmac", ipKey))
	}
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "auth event", attrs...)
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
