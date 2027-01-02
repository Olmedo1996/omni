package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
)

// AutoResolveDue are the open conversations of the inbox with no activity since before,
// oldest first, read in the transaction of ctx (spec 0082). Without waiting, those whose
// contact waits for a reply of a person are left out.
func (s *Service) AutoResolveDue(ctx context.Context, inbox uuid.UUID, before time.Time, waiting bool, limit int) ([]uuid.UUID, error) {
	if _, ok := AutomationOf(ctx); !ok {
		return nil, domain.ErrForbidden
	}
	return s.d.Repo.AutoResolveDue(ctx, inbox, before, waiting, limit)
}

// AutoResolve resolves an idle conversation as the inbox's automatic close, acting in ctx
// (WithAutomation), after sending message to the contact when there is one and the channel
// takes it (spec 0082 §5). It checks again under the row lock that the conversation is still
// open and idle since before, and that its contact does not wait unless waiting; a
// conversation with a required attribute empty stays open. False: nothing was done.
func (s *Service) AutoResolve(ctx context.Context, id uuid.UUID, before time.Time, waiting bool, message string) (bool, error) {
	if _, ok := AutomationOf(ctx); !ok {
		return false, domain.ErrForbidden
	}
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return false, err
	}
	done := false
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, err := s.d.Repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if c.Status != domain.StatusOpen || !c.LastActivityAt.Before(before) || (!waiting && c.AwaitingReplySince != nil) {
			return nil // a message or a person came first
		}
		if n, err := s.d.Scheduled.CountPendingScheduled(ctx, id); err != nil || n > 0 {
			return err // a reply scheduled to go keeps it open (spec 0083)
		}
		var missing *customattrs.MissingError
		if err := s.requireToResolve(ctx, a, c); errors.As(err, &missing) {
			return nil // a person has to fill the required attributes (spec 0053)
		} else if err != nil {
			return err
		}
		if strings.TrimSpace(message) != "" {
			// One closing message per idle period: the id names the activity it closes.
			cid := "auto-resolve:" + id.String() + ":" + c.LastActivityAt.UTC().Format("20060102T150405.000000")
			if _, err := s.step(ctx, a, id, Step{Kind: StepSendMessage, Body: message, ClientMessageID: cid}); err != nil && stepProblem(err) == "" {
				return err
			}
		}
		ok, err := s.step(ctx, a, id, Step{Kind: StepResolve})
		if reason := stepProblem(err); reason != "" {
			return nil
		}
		done = ok
		return err
	})
	return done, err
}
