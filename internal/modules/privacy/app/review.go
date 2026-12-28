package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/privacy/domain"
	"github.com/Olmedo1996/omni/internal/platform/audit"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// The stages of a history review, in the order it goes through them (spec 0066 §4.6).
const (
	StageMessages = "messages"
	StageReceipts = "receipts"
	StageReadings = "readings"
	StageDone     = "done"
)

// The states of a review.
const (
	ReviewRunning = "running"
	ReviewDone    = "done"
	ReviewFailed  = "failed"
)

// ReviewBatch is how many rows one transaction of the review reads.
const ReviewBatch = 500

// ReviewStale is how long a running review may go without a batch before a new one may take
// its place: its job gave up or was lost.
const ReviewStale = 30 * time.Minute

// Errors of the review.
var (
	ErrReviewRunning      = errors.New("privacy: a review is running")
	ErrJobTenantMismatch  = errors.New("privacy: job tenant mismatch")
	errNoReviewSourceWire = errors.New("privacy: review sources not wired")
)

// Review is a history review of a company.
type Review struct {
	ID                             uuid.UUID
	Status, Stage                  string
	Cursor                         *uuid.UUID
	Scanned, Changed, ChangedOther int
	RequestedBy                    *uuid.UUID
	CreatedAt, UpdatedAt           time.Time
	FinishedAt                     *time.Time
}

// RedactFunc hides, with rules already read, sensitive data in the texts and HTML in place and
// returns the kinds it found.
type RedactFunc func(plain []*string, html []*string) []string

// ReviewPage is what one batch of a stage read: the last row (nil when the stage had nothing
// left), how many rows and how many changed.
type ReviewPage struct {
	Last             *uuid.UUID
	Scanned, Changed int
}

// ReviewSource reads one stage of the history after a cursor, in the transaction of ctx, and
// hides with redact what the rules find (the conversations, channels and ai modules).
type ReviewSource interface {
	ReviewStage(ctx context.Context, tenant uuid.UUID, stage string, after *uuid.UUID, limit int, redact RedactFunc) (ReviewPage, error)
}

// ReviewEnqueuer enqueues the job that runs a review, in the transaction of ctx.
type ReviewEnqueuer interface {
	EnqueueReview(ctx context.Context, tenant, review uuid.UUID) error
}

// ReviewRepository is the persistence of the reviews, in the transaction of ctx.
type ReviewRepository interface {
	// InsertReview returns ErrReviewRunning when one already runs.
	InsertReview(ctx context.Context, id uuid.UUID, by uuid.UUID, now time.Time) (Review, error)
	// LatestReview returns found false when the company never ran one.
	LatestReview(ctx context.Context) (Review, bool, error)
	// LockReview returns found false when there is no such review.
	LockReview(ctx context.Context, id uuid.UUID) (Review, bool, error)
	AdvanceReview(ctx context.Context, id uuid.UUID, stage string, cursor *uuid.UUID, scanned, changed, changedOther int, now time.Time) (Review, error)
	FailReview(ctx context.Context, id uuid.UUID, now time.Time) error
}

// UseReview connects the sources the review reads and the job that runs it, wired after the
// modules it reads.
func (s *Service) UseReview(src ReviewSource, q ReviewEnqueuer) { s.review, s.reviewJobs = src, q }

// StartReview starts a review of the history with the rules on now (spec 0066 §4.6). One runs
// at a time per company; a running one that made no progress for ReviewStale is marked failed.
func (s *Service) StartReview(ctx context.Context) (Review, error) {
	a, err := s.d.Auth.Authorize(ctx)
	if err != nil {
		return Review{}, err
	}
	if s.review == nil || s.reviewJobs == nil || s.d.Reviews == nil {
		return Review{}, errNoReviewSourceWire
	}
	var out Review
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		now := s.d.Clock.Now()
		last, found, err := s.d.Reviews.LatestReview(ctx)
		if err != nil {
			return err
		}
		if found && last.Status == ReviewRunning {
			if now.Sub(last.UpdatedAt) < ReviewStale {
				return ErrReviewRunning
			}
			if err := s.d.Reviews.FailReview(ctx, last.ID, now); err != nil {
				return err
			}
		}
		out, err = s.d.Reviews.InsertReview(ctx, s.d.IDs.New(), a.UserID, now)
		if err != nil {
			return err
		}
		if err := s.reviewJobs.EnqueueReview(ctx, a.TenantID, out.ID); err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "privacy.history_review_started", TargetType: audit.TargetCompany, TargetID: a.TenantID})
	})
	return out, err
}

// LatestReview returns the last review of the company; found false when it never ran one.
func (s *Service) LatestReview(ctx context.Context) (Review, bool, error) {
	if _, err := s.d.Auth.Authorize(ctx); err != nil {
		return Review{}, false, err
	}
	if s.d.Reviews == nil {
		return Review{}, false, nil
	}
	var (
		out   Review
		found bool
	)
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, found, err = s.d.Reviews.LatestReview(ctx)
		return err
	})
	return out, found, err
}

// RunReview goes on with review id in batches until it is done or budget passes; done false
// asks the job to run again. Each batch is its own transaction, so a stop loses at most one.
func (s *Service) RunReview(ctx context.Context, tenant, id uuid.UUID, budget time.Duration) (done bool, err error) {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenant {
		return false, ErrJobTenantMismatch
	}
	if s.review == nil || s.d.Reviews == nil {
		return false, errNoReviewSourceWire
	}
	start := s.d.Clock.Now()
	for {
		var finished bool
		err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
			var err error
			finished, err = s.reviewBatch(ctx, tenant, id)
			return err
		})
		if err != nil || finished {
			return finished, err
		}
		if s.d.Clock.Now().Sub(start) >= budget {
			return false, nil
		}
	}
}

func (s *Service) reviewBatch(ctx context.Context, tenant, id uuid.UUID) (bool, error) {
	r, found, err := s.d.Reviews.LockReview(ctx, id)
	if err != nil {
		return false, err
	}
	if !found || r.Status != ReviewRunning {
		return true, nil
	}
	rs, err := s.Rules(ctx)
	if err != nil {
		return false, err
	}
	redact := func(plain []*string, html []*string) []string { return applyRules(rs, plain, html) }
	page, err := s.review.ReviewStage(ctx, tenant, r.Stage, r.Cursor, ReviewBatch, redact)
	if err != nil {
		return false, err
	}
	stage, cursor := r.Stage, page.Last
	if page.Last == nil {
		stage, cursor = nextStage(r.Stage), nil
	}
	changed, other := 0, page.Changed
	if r.Stage == StageMessages {
		changed, other = page.Changed, 0
	}
	now := s.d.Clock.Now()
	out, err := s.d.Reviews.AdvanceReview(ctx, id, stage, cursor, page.Scanned, changed, other, now)
	if err != nil {
		return false, err
	}
	if out.Status != ReviewDone {
		return false, nil
	}
	// Counts only: the review never writes what it hid.
	return true, audit.Record(ctx, audit.Event{Action: "privacy.history_review_finished", TargetType: audit.TargetCompany, TargetID: tenant,
		Changes: []audit.Change{{Field: "messages_changed", New: out.Changed}, {Field: "other_changed", New: out.ChangedOther}}})
}

func nextStage(stage string) string {
	switch stage {
	case StageMessages:
		return StageReceipts
	case StageReceipts:
		return StageReadings
	default:
		return StageDone
	}
}

func applyRules(rs *domain.Ruleset, plain []*string, html []*string) []string {
	var kinds []string
	for _, p := range plain {
		if p == nil || *p == "" {
			continue
		}
		out, k := rs.Apply(*p)
		*p = out
		kinds = domain.Merge(kinds, k)
	}
	for _, h := range html {
		if h == nil || *h == "" {
			continue
		}
		out, k := rs.ApplyHTML(*h)
		*h = out
		kinds = domain.Merge(kinds, k)
	}
	return kinds
}
