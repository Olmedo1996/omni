package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/assignments/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// MyAvailability returns the availability the person chose in their active company.
func (s *Service) MyAvailability(ctx context.Context) (domain.Status, error) {
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return "", err
	}
	var out domain.Status
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, a.TenantID), func(ctx context.Context) error {
		av, err := s.d.Repo.Get(ctx, a.UserID)
		out = av.Status
		return err
	})
	return out, err
}

// SetMyAvailability changes the availability of the person. Going online hands out the
// waiting conversations of their inboxes; busy and offline keep what they own.
func (s *Service) SetMyAvailability(ctx context.Context, st domain.Status) (domain.Status, error) {
	if !st.Valid() {
		return "", domain.ErrInvalidStatus
	}
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return "", err
	}
	var out domain.Status
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, a.TenantID), func(ctx context.Context) error {
		av, err := s.d.Repo.Set(ctx, a.UserID, st, s.d.Clock.Now())
		if err != nil {
			return err
		}
		out = av.Status
		if st != domain.StatusOnline {
			return nil
		}
		return s.enqueueInboxesOf(ctx, a.TenantID, a.UserID, uuid.Nil)
	})
	return out, err
}

// QueueMember is a member of the inbox as the queue screen shows it.
type QueueMember struct {
	UserID        uuid.UUID
	AutoAssign    bool
	Status        domain.Status
	Connected     bool
	Active        int
	ActiveInInbox int
}

// QueueView is the queue of an inbox and who may receive it.
type QueueView struct {
	AutoAssign bool
	Max        *int
	Waiting    int64
	Items      []QueueItem
	Members    []QueueMember
}

// Queue returns what waits in an inbox and the state of its members. An administrator sees
// any inbox; a supervisor the ones they belong to; anyone else gets domain.ErrNotFound.
func (s *Service) Queue(ctx context.Context, inbox uuid.UUID) (QueueView, error) {
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return QueueView{}, err
	}
	var out QueueView
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, a.TenantID), func(ctx context.Context) error {
		in, err := s.d.Inboxes.Get(ctx, inbox)
		if err != nil {
			return err
		}
		if !a.ManageInboxes {
			member, err := s.d.Inboxes.IsMember(ctx, inbox, a.UserID)
			if err != nil {
				return err
			}
			if !a.Supervisor || !member {
				return domain.ErrNotFound
			}
		}
		out.AutoAssign, out.Max = in.AutoAssign, in.Max
		if out.Items, err = s.d.Conversations.ListWaiting(ctx, inbox, domain.BatchSize); err != nil {
			return err
		}
		waiting, err := s.d.Conversations.WaitingByInbox(ctx)
		if err != nil {
			return err
		}
		out.Waiting = waiting[inbox]
		out.Members, err = s.queueMembers(ctx, inbox)
		return err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return QueueView{}, domain.ErrNotFound
	}
	return out, err
}

func (s *Service) queueMembers(ctx context.Context, inbox uuid.UUID) ([]QueueMember, error) {
	users, err := s.d.Inboxes.MemberIDs(ctx, inbox)
	if err != nil || len(users) == 0 {
		return []QueueMember{}, err
	}
	auto, err := s.d.Inboxes.AutoAssignMemberIDs(ctx, inbox)
	if err != nil {
		return nil, err
	}
	receives := make(map[uuid.UUID]bool, len(auto))
	for _, u := range auto {
		receives[u] = true
	}
	av, err := s.d.Repo.List(ctx, users)
	if err != nil {
		return nil, err
	}
	loads, err := s.d.Conversations.Loads(ctx, inbox, users)
	if err != nil {
		return nil, err
	}
	now := s.d.Clock.Now()
	out := make([]QueueMember, len(av))
	for i, a := range av {
		l := loads[a.UserID]
		out[i] = QueueMember{
			UserID: a.UserID, AutoAssign: receives[a.UserID], Status: a.Status, Connected: a.Connected(now),
			Active: l.Total, ActiveInInbox: l.InInbox,
		}
	}
	return out, nil
}
