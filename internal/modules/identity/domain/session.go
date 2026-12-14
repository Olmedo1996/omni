package domain

import (
	"net/netip"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

// Session lifetimes (spec 0003 §5): a session ends after 7 days without use or 30 days
// after the login, whichever comes first. last_seen_at is written at most once a minute.
const (
	SessionIdleTTL    = 7 * 24 * time.Hour
	SessionMaxTTL     = 30 * 24 * time.Hour
	SessionTouchEvery = time.Minute
	// MaxUserAgentLen is how much of the User-Agent a session keeps.
	MaxUserAgentLen = 256
)

// Session is one login of a user on one browser.
type Session struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	UserAgent  string
	IP         netip.Addr
	CreatedAt  time.Time
	LastSeenAt time.Time
	Current    bool
}

// ActiveSince returns the bounds of an active session at now: last seen after idleSince
// and created after createdSince.
func ActiveSince(now time.Time) (idleSince, createdSince time.Time) {
	return now.Add(-SessionIdleTTL), now.Add(-SessionMaxTTL)
}

// CutUserAgent keeps the first MaxUserAgentLen characters of ua, on a valid UTF-8
// boundary, without control characters or invalid bytes (PostgreSQL text rejects NUL and
// invalid UTF-8: a crafted header must not turn a login into a 503).
func CutUserAgent(ua string) string {
	ua = StripControl(strings.ToValidUTF8(ua, ""))
	r := []rune(ua)
	if len(r) <= MaxUserAgentLen {
		return ua
	}
	return string(r[:MaxUserAgentLen])
}

// StripControl removes Unicode control characters (C0, DEL, C1) from s.
func StripControl(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

// How a session was authenticated (sessions.auth_method, spec 0022).
const (
	AuthLocal = "local"
	AuthOIDC  = "oidc"
)
