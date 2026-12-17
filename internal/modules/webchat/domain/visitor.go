package domain

import (
	"time"

	"github.com/google/uuid"
)

// Visitor is a browser of a site that holds a token of the widget. It becomes a contact
// with its first message or form, and a verified one when the site signs its user.
type Visitor struct {
	ID, ConnectionID   uuid.UUID
	ContactID          *uuid.UUID
	VerifiedIdentifier *string
	// Origin is the site that opened the session (scheme, host and port); the token only
	// works while that site is still allowed.
	Origin       string
	PageURL      *string
	ExpiresAt    time.Time
	CreatedAt    time.Time
	LastActiveAt time.Time
}

// Verified reports whether the site signed the visitor's user.
func (v Visitor) Verified() bool { return v.VerifiedIdentifier != nil }

// Meta is what a session or a message tells about the browser. Only what the spec allows:
// no IP address, the browser family and system only.
type Meta struct {
	PageURL, Locale, Browser string
}
