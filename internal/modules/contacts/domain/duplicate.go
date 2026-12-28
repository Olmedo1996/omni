package domain

import (
	"bytes"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
)

// Spec 0065: possible duplicates and the values a channel proved.

// Who proves a value: WhatsApp proves the phone of its sender, the site proves what it signs.
const (
	ProvedByWhatsApp = "whatsapp"
	ProvedBySite     = "site"
)

// PhoneProved reports whether the current phone is the one a channel proved.
func (c Contact) PhoneProved() bool {
	return c.Phone != nil && c.ProvedPhone != nil && *c.Phone == *c.ProvedPhone
}

// EmailProved reports whether the current email is the one a channel proved.
func (c Contact) EmailProved() bool {
	return c.Email != nil && c.ProvedEmail != nil && *c.Email == *c.ProvedEmail
}

// DuplicateReason is the value two contacts share.
type DuplicateReason string

// The values a pair can share. Never the name (decision D7).
const (
	DuplicateByPhone DuplicateReason = "phone"
	DuplicateByEmail DuplicateReason = "email"
)

// DuplicateSource is where the shared value came from.
type DuplicateSource string

// Where a pair is noted.
const (
	SourceChannel DuplicateSource = "channel"
	SourceAI      DuplicateSource = "ai"
	SourceWidget  DuplicateSource = "widget"
	SourceAgent   DuplicateSource = "agent"
	SourceScan    DuplicateSource = "scan"
)

// DuplicateState is where a pair stands.
type DuplicateState string

// A pair is open until a person dismisses it or the two contacts are merged.
const (
	DuplicateOpen      DuplicateState = "open"
	DuplicateDismissed DuplicateState = "dismissed"
	DuplicateMerged    DuplicateState = "merged"
)

// DuplicateRetention is how long a decided pair is kept.
const DuplicateRetention = 365 * 24 * time.Hour

// AutoMergesPerHour bounds the merges omni makes on its own per company (spec 0065 §5.4).
const AutoMergesPerHour = 50

// ErrDuplicateClosed means the pair was already dismissed or merged.
var ErrDuplicateClosed = errors.New("contacts: the pair was already decided")

// Duplicate is a pair of contacts that share a phone or an email.
type Duplicate struct {
	ID        uuid.UUID
	Low, High uuid.UUID
	Reason    DuplicateReason
	Value     string
	Source    DuplicateSource
	// ValueProvedBy is what proved the value on the contact that could not take it ("" when
	// it was only written): the other contact holds the value and carries its own mark.
	ValueProvedBy string
	State         DuplicateState
	CreatedAt     time.Time
	DecidedAt     *time.Time
	DecidedBy     *uuid.UUID
}

// Pair orders two contacts the way they are stored: the lower id first, as PostgreSQL
// compares uuids (byte by byte).
func Pair(a, b uuid.UUID) (low, high uuid.UUID) {
	if bytes.Compare(a[:], b[:]) <= 0 {
		return a, b
	}
	return b, a
}

// Other is the contact of the pair that is not id.
func (d Duplicate) Other(id uuid.UUID) uuid.UUID {
	if d.Low == id {
		return d.High
	}
	return d.Low
}

// ProvedOnBoth reports whether the shared value is proved on both contacts, which is the only
// case omni merges on its own: the holder (the contact that has the value; one phone, in any
// form, or email belongs to one contact) proved it, and so did the channel of the one that
// could not take it.
func (d Duplicate) ProvedOnBoth(holder Contact) bool {
	if d.ValueProvedBy == "" {
		return false
	}
	switch d.Reason {
	case DuplicateByPhone:
		return holder.PhoneProved()
	case DuplicateByEmail:
		return holder.EmailProved() && *holder.Email == d.Value
	}
	return false
}

// AutoMergePicks are the field choices of a merge omni makes: the older contact stays and
// keeps its values, the other fills what it lacks. ok is false when both have a different
// value in a field other than the shared one: a person has to choose.
func AutoMergePicks(kept, other Contact, reason DuplicateReason) (MergePicks, bool) {
	clash := func(a, b *string) bool { return a != nil && b != nil && *a != *b }
	if clash(kept.Name, other.Name) {
		return MergePicks{}, false
	}
	if reason != DuplicateByEmail && clash(kept.Email, other.Email) {
		return MergePicks{}, false
	}
	if reason != DuplicateByPhone && clash(kept.Phone, other.Phone) {
		return MergePicks{}, false
	}
	return ProposePicks(kept, other), true
}

// ProvedBy joins two lists of channels without repeats, sorted.
func ProvedBy(a, b []string) []string {
	out := slices.Concat(a, b)
	slices.Sort(out)
	return slices.Compact(out)
}

// Settings are the contact settings of a company.
type Settings struct {
	// AutoMerge merges, without a person, pairs whose value both contacts have proved.
	AutoMerge bool
	Version   int
	UpdatedBy *uuid.UUID
	UpdatedAt time.Time
}
