package replies

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/replies/app"
	"github.com/Olmedo1996/omni/internal/modules/replies/domain"
	"github.com/Olmedo1996/omni/internal/modules/teams"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
)

// authAdapter is the app.Authorizer over the tenancy module.
type authAdapter struct{}

var _ app.Authorizer = authAdapter{}

func (authAdapter) Authorize(ctx context.Context, p app.Perm) (app.Actor, error) {
	perm := tenancy.PermRepliesRead
	switch p {
	case app.PermWriteOwn:
		perm = tenancy.PermRepliesWriteOwn
	case app.PermManage:
		perm = tenancy.PermRepliesManage
	}
	m, err := tenancy.Authorize(ctx, perm) // returns an *httpx.Error as is
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID, Manager: m.Role.Can(tenancy.PermRepliesManage)}, nil
}

// tenantsAdapter is the app.Tenants port over the tenancy module.
type tenantsAdapter struct{ m *tenancy.Module }

func (a tenantsAdapter) LockTenantTx(ctx context.Context) error { return a.m.LockTenantTx(ctx) }

// referencesAdapter checks the teams and people of a macro.
type referencesAdapter struct {
	teams   *teams.Module
	tenancy *tenancy.Module
}

var _ app.References = referencesAdapter{}

func (a referencesAdapter) TeamExists(ctx context.Context, team uuid.UUID) (bool, error) {
	return a.teams.Exists(ctx, team)
}

func (a referencesAdapter) IsCompanyMember(ctx context.Context, user uuid.UUID) (bool, error) {
	roles, err := a.tenancy.RolesByUsersTx(ctx, []uuid.UUID{user})
	if err != nil {
		return false, err
	}
	_, ok := roles[user]
	return ok, nil
}

// directoryAdapter reads the values of the variables from the other modules.
type directoryAdapter struct {
	contacts *contacts.Module
	inboxes  *inboxes.Module
	identity *identity.Module
}

var _ app.Directory = directoryAdapter{}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (a directoryAdapter) Contact(ctx context.Context, id uuid.UUID) (string, string, string, error) {
	c, err := a.contacts.Get(ctx, id)
	if err != nil {
		return "", "", "", err
	}
	if c.ErasedAt != nil {
		return "", "", "", nil
	}
	return deref(c.Name), deref(c.Email), deref(c.Phone), nil
}

func (a directoryAdapter) InboxName(ctx context.Context, id uuid.UUID) (string, error) {
	in, err := a.inboxes.Get(ctx, id)
	if err != nil {
		return "", err
	}
	return in.Name, nil
}

func (a directoryAdapter) UserName(ctx context.Context, id uuid.UUID) (string, error) {
	us, err := a.identity.UsersByIDsTx(ctx, []uuid.UUID{id})
	if err != nil {
		return "", err
	}
	return us[id].DisplayName, nil
}

// conversationsAdapter runs the steps of a macro with the conversations module.
type conversationsAdapter struct{ m *conversations.Module }

var _ app.Conversations = conversationsAdapter{}

func (a conversationsAdapter) Lock(ctx context.Context, id uuid.UUID) (app.Target, error) {
	t, err := a.m.LockForMacro(ctx, id)
	if errors.Is(err, conversations.ErrNotFound) {
		return app.Target{}, domain.ErrNotFound
	}
	if err != nil {
		return app.Target{}, err
	}
	return app.Target{ID: t.ID, InboxID: t.InboxID, ContactID: t.ContactID, Number: t.Number}, nil
}

func (a conversationsAdapter) Apply(ctx context.Context, id, macro uuid.UUID, steps []app.Step) ([]app.StepResult, error) {
	in := make([]conversations.MacroStep, len(steps))
	for i, s := range steps {
		in[i] = conversations.MacroStep{
			Kind: stepKind(s), Body: s.Body, ClientMessageID: s.ClientMessageID, Tags: s.Tags,
			Priority: s.Priority, Team: s.Team, User: s.User,
		}
	}
	res, err := a.m.ApplyMacroSteps(ctx, id, macro, in)
	if errors.Is(err, conversations.ErrNotFound) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	out := make([]app.StepResult, len(res))
	for i, r := range res {
		out[i] = app.StepResult{Applied: r.Applied, Problem: r.Problem}
	}
	return out, nil
}

func stepKind(s app.Step) string {
	switch s.Action {
	case domain.ActionSendMessage:
		return conversations.StepSendMessage
	case domain.ActionAddNote:
		return conversations.StepAddNote
	case domain.ActionAddTags:
		return conversations.StepAddTags
	case domain.ActionRemoveTags:
		return conversations.StepRemoveTags
	case domain.ActionSetPriority:
		return conversations.StepSetPriority
	case domain.ActionSetTeam:
		return conversations.StepSetTeam
	case domain.ActionResolve:
		return conversations.StepResolve
	case domain.ActionAssign:
		switch s.AssignTo {
		case domain.AssignMe:
			return conversations.StepAssignMe
		case domain.AssignUser:
			return conversations.StepAssignUser
		}
		return conversations.StepAssignNobody
	}
	return string(s.Action)
}
