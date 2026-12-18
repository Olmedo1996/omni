package assignments

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/assignments/app"
	"github.com/Olmedo1996/omni/internal/modules/assignments/domain"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
)

// authAdapter is the app.Auth over the tenancy module: any member may see and change their
// own availability.
type authAdapter struct{}

var _ app.Auth = authAdapter{}

func (authAdapter) Member(ctx context.Context) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, tenancy.PermConversationsRead) // returns an *httpx.Error as is
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{
		TenantID: m.TenantID, UserID: m.UserID,
		ManageInboxes: m.Role.Can(tenancy.PermInboxesManage), Supervisor: m.Role == tenancy.RoleSupervisor,
	}, nil
}

// noEnqueuer leaves the queues to the sweep when the process has no job client.
type noEnqueuer struct{}

func (noEnqueuer) AssignInbox(context.Context, uuid.UUID, uuid.UUID) error { return nil }

// inboxesAdapter is the app.Inboxes port over the inboxes module.
type inboxesAdapter struct{ m *inboxes.Module }

var _ app.Inboxes = inboxesAdapter{}

func (a inboxesAdapter) Get(ctx context.Context, inbox uuid.UUID) (app.Inbox, error) {
	in, err := a.m.Get(ctx, inbox)
	return toInbox(in, err)
}

func (a inboxesAdapter) Lock(ctx context.Context, inbox uuid.UUID) (app.Inbox, error) {
	in, err := a.m.LockForAssignment(ctx, inbox)
	return toInbox(in, err)
}

func toInbox(in inboxes.Inbox, err error) (app.Inbox, error) {
	switch {
	case errors.Is(err, inboxes.ErrNotFound):
		return app.Inbox{}, domain.ErrNotFound
	case err != nil:
		return app.Inbox{}, err
	}
	return app.Inbox{AutoAssign: in.AutoAssign, Max: in.AutoAssignMax, Archived: in.Archived()}, nil
}

func (a inboxesAdapter) IsMember(ctx context.Context, inbox, user uuid.UUID) (bool, error) {
	return a.m.IsMember(ctx, inbox, user)
}

func (a inboxesAdapter) MemberIDs(ctx context.Context, inbox uuid.UUID) ([]uuid.UUID, error) {
	return a.m.MemberUserIDs(ctx, inbox)
}

func (a inboxesAdapter) AutoAssignMemberIDs(ctx context.Context, inbox uuid.UUID) ([]uuid.UUID, error) {
	return a.m.AutoAssignMemberIDs(ctx, inbox)
}

func (a inboxesAdapter) AutoAssignInboxesOf(ctx context.Context, user uuid.UUID) ([]uuid.UUID, error) {
	return a.m.AutoAssignInboxesOf(ctx, user)
}

func (a inboxesAdapter) AutoAssignInboxIDs(ctx context.Context) ([]uuid.UUID, error) {
	return a.m.AutoAssignInboxIDs(ctx)
}

// conversationsAdapter is the app.Conversations port over the conversations module.
type conversationsAdapter struct{ m *conversations.Module }

var _ app.Conversations = conversationsAdapter{}

func (a conversationsAdapter) WaitingIDs(ctx context.Context, inbox uuid.UUID, activeSince time.Time, limit int) ([]uuid.UUID, error) {
	return a.m.WaitingIDs(ctx, inbox, activeSince, limit)
}

func (a conversationsAdapter) MarkTooOld(ctx context.Context, inbox uuid.UUID, activeSince time.Time) error {
	return a.m.MarkTooOld(ctx, inbox, activeSince)
}

func (a conversationsAdapter) LockWaiting(ctx context.Context, id uuid.UUID) (app.Waiting, bool, error) {
	w, ok, err := a.m.LockWaiting(ctx, id)
	if err != nil || !ok {
		return app.Waiting{}, ok, err
	}
	return app.Waiting{ID: w.ID, TeamID: w.TeamID, ReturnedBy: w.ReturnedBy}, true, nil
}

func (a conversationsAdapter) Loads(ctx context.Context, inbox uuid.UUID, users []uuid.UUID) (map[uuid.UUID]app.Load, error) {
	ls, err := a.m.Loads(ctx, inbox, users)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]app.Load, len(ls))
	for u, l := range ls {
		out[u] = app.Load{Total: l.Total, InInbox: l.InInbox}
	}
	return out, nil
}

func (a conversationsAdapter) AutoAssign(ctx context.Context, id, user uuid.UUID, active int) error {
	return a.m.AutoAssign(ctx, id, user, active)
}

func (a conversationsAdapter) SetWaitingReason(ctx context.Context, id, inbox uuid.UUID, reason string) error {
	return a.m.SetWaitingReason(ctx, id, inbox, reason)
}

func (a conversationsAdapter) WaitingByInbox(ctx context.Context) (map[uuid.UUID]int64, error) {
	return a.m.WaitingByInbox(ctx)
}

func (a conversationsAdapter) ReturnToQueue(ctx context.Context, inbox, user uuid.UUID) error {
	return a.m.ReturnToQueue(ctx, inbox, user)
}

func (a conversationsAdapter) ListWaiting(ctx context.Context, inbox uuid.UUID, limit int) ([]app.QueueItem, error) {
	cs, err := a.m.ListWaiting(ctx, inbox, limit)
	if err != nil {
		return nil, err
	}
	out := make([]app.QueueItem, len(cs))
	for i, c := range cs {
		out[i] = app.QueueItem{
			ID: c.ID, ContactID: c.ContactID, Number: c.Number, TeamID: c.TeamID,
			Priority: string(c.Priority), WaitingSince: c.WaitingSince, WaitingReason: c.WaitingReason,
		}
	}
	return out, nil
}
