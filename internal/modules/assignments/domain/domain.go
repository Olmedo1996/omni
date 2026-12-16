// Package domain holds the rules of automatic assignment (spec 0027): who may receive a
// waiting conversation and who receives it. It knows no infrastructure.
package domain

import (
	"bytes"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
)

// Status is the availability a person chooses.
type Status string

// The availabilities. online receives while connected; busy keeps what it has and receives
// nothing new; offline receives nothing and loses its conversations when the contact
// reopens them.
const (
	StatusOnline  Status = "online"
	StatusBusy    Status = "busy"
	StatusOffline Status = "offline"
)

// Valid reports whether s is a known availability.
func (s Status) Valid() bool { return s == StatusOnline || s == StatusBusy || s == StatusOffline }

// Timing and sizes of spec 0027.
const (
	// PresenceWindow: a person is connected when the app was seen this recently.
	PresenceWindow = 90 * time.Second
	// HeartbeatEvery is how often each API process marks the people with the app open.
	HeartbeatEvery = 30 * time.Second
	// MaxIdle: conversations without activity for longer are not handed out (rule 6).
	MaxIdle = 7 * 24 * time.Hour
	// BatchSize is how many waiting conversations one pass of the job looks at.
	BatchSize = 100
	// MaxPasses bounds the passes of one run: a pass repeats while it handed something out.
	MaxPasses = 10
	// SweepEvery is how often every inbox with waiting conversations is looked at again.
	SweepEvery = 2 * time.Minute
)

// Why a waiting conversation was not handed out. They are the waiting reasons of
// conversations, which stores them.
const (
	ReasonNobodyOnline      = "nobody_online"
	ReasonAllAtLimit        = "all_at_limit"
	ReasonTeamDisabled      = "team_disabled"
	ReasonOnlyPreviousOwner = "only_previous_owner"
)

// ErrInvalidStatus means the availability is not online, busy or offline.
var ErrInvalidStatus = errors.New("assignments: invalid availability")

// Availability is the row of a person in a company. The zero time values mean never.
type Availability struct {
	UserID             uuid.UUID
	Status             Status
	LastSeenAt         *time.Time
	LastAutoAssignedAt *time.Time
}

// Connected reports whether the app was seen within PresenceWindow of now.
func (a Availability) Connected(now time.Time) bool {
	return a.LastSeenAt != nil && now.Sub(*a.LastSeenAt) <= PresenceWindow
}

// Receives reports whether the person can receive conversations automatically now.
func (a Availability) Receives(now time.Time) bool {
	return a.Status == StatusOnline && a.Connected(now)
}

// KeepsReopened reports whether an owner keeps a conversation the contact reopened: not
// offline and connected (busy keeps).
func (a Availability) KeepsReopened(now time.Time) bool {
	return a.Status != StatusOffline && a.Connected(now)
}

// Candidate is a member of the inbox who receives its conversations automatically, with
// their availability and how many active conversations they own.
type Candidate struct {
	Availability
	Load    int // active conversations in the company
	InInbox int // of them, in the inbox (the limit counts these)
}

// Conversation is what the choice needs of a waiting conversation.
type Conversation struct {
	// Team, when set, limits the candidates to TeamMembers; TeamAuto false means the team
	// does not share its conversations automatically.
	Team        bool
	TeamAuto    bool
	TeamMembers []uuid.UUID
	// ReturnedBy last put it back in the queue: they do not get it back (rule 7).
	ReturnedBy *uuid.UUID
}

// UnderLimit reports whether a person with inInbox active conversations of the inbox may
// receive one more; limit nil is no limit.
func UnderLimit(inInbox int, limit *int) bool { return limit == nil || inInbox < *limit }

// Rank returns the people who may receive the conversation, best first (spec 0027 rule 4:
// least load, then who received one automatically longest ago or never, then the lowest
// id), or none and the reason. limit is the limit per person of the inbox (nil: none).
func Rank(cands []Candidate, c Conversation, limit *int, now time.Time) ([]Candidate, string) {
	if c.Team && !c.TeamAuto {
		return nil, ReasonTeamDisabled
	}
	pool := cands
	if c.Team {
		pool = slices.DeleteFunc(slices.Clone(pool), func(x Candidate) bool { return !slices.Contains(c.TeamMembers, x.UserID) })
	}
	pool = slices.DeleteFunc(slices.Clone(pool), func(x Candidate) bool { return !x.Receives(now) })
	if len(pool) == 0 {
		return nil, ReasonNobodyOnline
	}
	pool = slices.DeleteFunc(pool, func(x Candidate) bool { return !UnderLimit(x.InInbox, limit) })
	if len(pool) == 0 {
		return nil, ReasonAllAtLimit
	}
	if c.ReturnedBy != nil {
		pool = slices.DeleteFunc(pool, func(x Candidate) bool { return x.UserID == *c.ReturnedBy })
		if len(pool) == 0 {
			return nil, ReasonOnlyPreviousOwner
		}
	}
	slices.SortFunc(pool, compare)
	return pool, ""
}

func compare(a, b Candidate) int {
	if a.Load != b.Load {
		return a.Load - b.Load
	}
	switch {
	case a.LastAutoAssignedAt == nil && b.LastAutoAssignedAt != nil:
		return -1
	case a.LastAutoAssignedAt != nil && b.LastAutoAssignedAt == nil:
		return 1
	case a.LastAutoAssignedAt != nil && !a.LastAutoAssignedAt.Equal(*b.LastAutoAssignedAt):
		return a.LastAutoAssignedAt.Compare(*b.LastAutoAssignedAt)
	}
	return bytes.Compare(a.UserID[:], b.UserID[:])
}

// Errors of the use cases.
var (
	// ErrNotFound: the inbox is not one of the company, or the person may not see its queue.
	ErrNotFound = errors.New("assignments: not found")
	// ErrJobTenantMismatch: the job's company is not the one of its context.
	ErrJobTenantMismatch = errors.New("assignments: job tenant mismatch")
)
