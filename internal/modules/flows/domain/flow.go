package domain

import (
	"time"

	"github.com/google/uuid"
)

// Flow is a flow of the company: its draft, which the builder saves as it goes, and the
// version that runs (spec 0063 §8).
type Flow struct {
	ID, TenantID       uuid.UUID
	Name, Description  string
	Draft              Graph
	Version            int
	PublishedVersionID *uuid.UUID
	// PublishedNumber is the number of the published version (0 = never published).
	PublishedNumber int
	ArchivedAt      *time.Time
	CreatedBy       *uuid.UUID
	CreatedAt       time.Time
	UpdatedAt       time.Time
	// ActiveRuns is how many conversations walk it now (lists only).
	ActiveRuns int64
}

// Published reports whether the flow has a version that runs.
func (f Flow) Published() bool { return f.PublishedVersionID != nil }

// Archived reports whether the flow was archived.
func (f Flow) Archived() bool { return f.ArchivedAt != nil }

// Version is a published graph of a flow; it never changes.
type Version struct {
	ID, TenantID, FlowID uuid.UUID
	Number               int
	Name                 string
	Graph                Graph
	PublishedBy          *uuid.UUID
	PublishedAt          time.Time
}

// Reasons a flow cannot start in a conversation, for the history of the rule.
const (
	StartFlowNotFound     = "flow_not_found"
	StartFlowNotPublished = "flow_not_published"
)

// RunRetention is how long ended runs are kept.
const RunRetention = 13 * 30 * 24 * time.Hour
