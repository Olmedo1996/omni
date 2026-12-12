package domain

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Orders (and lists) a cursor belongs to. A cursor only works for the one it was made for.
const (
	SortName    = "name"
	SortRecent  = "recent"
	SortNotes   = "notes"
	SortHistory = "history"
)

// cursorLabel makes the signing key different from any other use of AUTH_SECRET.
const cursorLabel = "omni-contacts-cursor-v1"

// maxCursorLen bounds what we decode: ours are far shorter.
const maxCursorLen = 1024

// Cursor is the position after the last row of a page (keyset pagination): the sort
// key of that row and its id. NameIsNull says whether it had no name (rows without a
// name go last and cannot be compared with <).
type Cursor struct {
	Sort       string    `json:"s"`
	NameIsNull bool      `json:"n,omitempty"`
	Key        string    `json:"k,omitempty"`
	CreatedAt  time.Time `json:"c,omitzero"`
	ID         uuid.UUID `json:"i"`
}

func cursorKey(secret []byte) []byte {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(cursorLabel))
	return mac.Sum(nil)
}

func sign(secret []byte, tenant uuid.UUID, sort string, payload []byte) []byte {
	mac := hmac.New(sha256.New, cursorKey(secret))
	mac.Write([]byte(tenant.String()))
	mac.Write([]byte{'|'})
	mac.Write([]byte(sort))
	mac.Write([]byte{'|'})
	mac.Write(payload)
	return mac.Sum(nil)
}

// EncodeCursor returns the opaque, signed text the client sends back. The signature
// covers the company and the order, so a cursor cannot be used in another company or
// with another sort (spec 0007 §7).
func EncodeCursor(secret []byte, tenant uuid.UUID, c Cursor) string {
	payload, _ := json.Marshal(c) // a struct of plain fields cannot fail to marshal
	enc := base64.RawURLEncoding
	return enc.EncodeToString(payload) + "." + enc.EncodeToString(sign(secret, tenant, c.Sort, payload))
}

// DecodeCursor checks the signature for this company and order and returns the cursor.
// Anything wrong is ErrInvalidCursor, and says nothing about why.
func DecodeCursor(secret []byte, tenant uuid.UUID, sort, s string) (Cursor, error) {
	if s == "" || len(s) > maxCursorLen {
		return Cursor{}, ErrInvalidCursor
	}
	p, sig, ok := strings.Cut(s, ".")
	if !ok {
		return Cursor{}, ErrInvalidCursor
	}
	enc := base64.RawURLEncoding
	payload, err1 := enc.DecodeString(p)
	got, err2 := enc.DecodeString(sig)
	if err1 != nil || err2 != nil || !hmac.Equal(got, sign(secret, tenant, sort, payload)) {
		return Cursor{}, ErrInvalidCursor
	}
	var c Cursor
	if err := json.Unmarshal(payload, &c); err != nil || c.Sort != sort {
		return Cursor{}, ErrInvalidCursor
	}
	return c, nil
}
