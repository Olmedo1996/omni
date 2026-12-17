package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// The methods below are for other modules (conversations, assignment, webhooks). They
// run in the transaction of ctx, check no permission (the caller did what it needed to)
// and are scoped to the company of ctx.

// GetInbox returns an inbox of the company, archived or not.
func (s *Service) GetInbox(ctx context.Context, id uuid.UUID) (domain.Inbox, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return domain.Inbox{}, ptenancy.ErrNoTenant
	}
	return s.d.Repo.Get(ctx, t, id)
}

// LockForAssignment returns the inbox and takes the lock that automatic assignments of the
// inbox take turns on (spec 0027), in the transaction of ctx.
func (s *Service) LockForAssignment(ctx context.Context, id uuid.UUID) (domain.Inbox, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return domain.Inbox{}, ptenancy.ErrNoTenant
	}
	return s.d.Repo.GetForAssignment(ctx, t, id)
}

// ByConnection returns the inbox fed by a connection.
func (s *Service) ByConnection(ctx context.Context, connectionID uuid.UUID) (domain.Inbox, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return domain.Inbox{}, ptenancy.ErrNoTenant
	}
	return s.d.Repo.ByConnection(ctx, t, connectionID)
}

// IsMember reports whether the person was added to the inbox. Administrators who were
// not added are not members: only explicit members count for assignment.
func (s *Service) IsMember(ctx context.Context, inbox, user uuid.UUID) (bool, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return false, ptenancy.ErrNoTenant
	}
	return s.d.Repo.IsMember(ctx, t, inbox, user)
}

// MemberUserIDs returns the people added to the inbox.
func (s *Service) MemberUserIDs(ctx context.Context, inbox uuid.UUID) ([]uuid.UUID, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, ptenancy.ErrNoTenant
	}
	rows, err := s.d.Repo.ListMembers(ctx, t, inbox)
	if err != nil {
		return nil, err
	}
	out := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		out[i] = r.UserID
	}
	return out, nil
}

// Policy returns the reply policy and the reopen window of an inbox.
func (s *Service) Policy(ctx context.Context, inbox uuid.UUID) (domain.Policy, error) {
	in, err := s.GetInbox(ctx, inbox)
	if err != nil {
		return domain.Policy{}, err
	}
	return domain.Policy{ReplyPolicy: in.ReplyPolicy, ReopenWindowDays: in.ReopenWindowDays}, nil
}

// VisibleIDs returns the ids of the inboxes a person may see conversations of: every inbox
// (archived ones too: their history stays readable) for an administrator, the ones they
// belong to otherwise.
func (s *Service) VisibleIDs(ctx context.Context, user uuid.UUID, admin bool) ([]uuid.UUID, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, ptenancy.ErrNoTenant
	}
	var list []domain.Inbox
	var err error
	if admin {
		list, err = s.d.Repo.ListAll(ctx, t, true)
	} else {
		list, err = s.d.Repo.ListForUser(ctx, t, user)
	}
	if err != nil {
		return nil, err
	}
	out := make([]uuid.UUID, len(list))
	for i, in := range list {
		out[i] = in.ID
	}
	return out, nil
}

// Spec 0027: what automatic assignment (module assignments) needs of inboxes.

// AutoAssignMemberIDs returns the members who receive conversations automatically.
func (s *Service) AutoAssignMemberIDs(ctx context.Context, inbox uuid.UUID) ([]uuid.UUID, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, ptenancy.ErrNoTenant
	}
	return s.d.Repo.AutoAssignMemberIDs(ctx, t, inbox)
}

// AutoAssignInboxesOf returns the inboxes that assign automatically to the person.
func (s *Service) AutoAssignInboxesOf(ctx context.Context, user uuid.UUID) ([]uuid.UUID, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, ptenancy.ErrNoTenant
	}
	return s.d.Repo.AutoAssignInboxesOf(ctx, t, user)
}

// AutoAssignInboxIDs returns the inboxes of the company that assign automatically.
func (s *Service) AutoAssignInboxIDs(ctx context.Context) ([]uuid.UUID, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, ptenancy.ErrNoTenant
	}
	return s.d.Repo.AutoAssignInboxIDs(ctx, t)
}
