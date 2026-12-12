package app_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/app"
	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

func ptr[T any](v T) *T { return &v }

func (e env) agentActor() app.Actor { return app.Actor{TenantID: e.tenant, UserID: e.member()} }

func TestList_ByRole(t *testing.T) {
	e := newEnv(t)
	sales, support, old := e.seed(t, "Ventas"), e.seed(t, "Soporte"), e.seed(t, "Antigua")
	agent := e.agentActor()
	e.repo.members[sales.ID][agent.UserID] = t0
	e.repo.members[old.ID][agent.UserID] = t0
	_, _ = e.repo.Archive(e.ctx(), e.tenant, old.ID, t0)

	// The admin sees every non archived inbox, with the admin fields and no webhook URL.
	got, err := e.svc.List(e.ctx(), false)
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.Equal(t, "Soporte", got[0].Name, "sorted by name")
	require.Equal(t, app.AccessAdmin, got[0].MyAccess)
	require.NotNil(t, got[0].Connection.Admin)
	require.NotEmpty(t, got[0].Connection.Admin.ExternalID)
	require.Nil(t, got[0].Connection.Admin.WebhookURL, "lists never carry the webhook URL")
	require.Equal(t, support.ID, got[0].ID)

	got, err = e.svc.List(e.ctx(), true)
	require.NoError(t, err)
	require.Len(t, got, 3, "include_archived")

	// An agent sees only their own, never an archived one, and nothing admin.
	e.as(agent)
	got, err = e.svc.List(e.ctx(), true)
	require.NoError(t, err)
	require.Len(t, got, 1, "include_archived is for admins only")
	require.Equal(t, sales.ID, got[0].ID)
	require.Equal(t, app.AccessMember, got[0].MyAccess)
	require.Equal(t, "dev_fake", got[0].Connection.Provider)
	require.Nil(t, got[0].Connection.Admin, "no external id, config or URL for a member")
}

func TestGet(t *testing.T) {
	e := newEnv(t)
	in := e.seed(t, "Ventas")
	other := e.seed(t, "Otra")
	agent := e.agentActor()
	e.repo.members[in.ID][agent.UserID] = t0

	v, err := e.svc.Get(e.ctx(), in.ID)
	require.NoError(t, err)
	require.NotNil(t, v.Connection.Admin)
	require.NotNil(t, v.Connection.Admin.WebhookURL, "Get gives the admin the URL")

	e.as(agent)
	v, err = e.svc.Get(e.ctx(), in.ID)
	require.NoError(t, err)
	require.Nil(t, v.Connection.Admin)

	// Not theirs and missing look the same.
	_, err = e.svc.Get(e.ctx(), other.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = e.svc.Get(e.ctx(), uuid.New())
	require.ErrorIs(t, err, domain.ErrNotFound)

	// An archived inbox is gone for a member.
	_, _ = e.repo.Archive(e.ctx(), e.tenant, in.ID, t0)
	_, err = e.svc.Get(e.ctx(), in.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestGet_OfAnotherCompanyDoesNotExist(t *testing.T) {
	e := newEnv(t)
	in := e.seed(t, "Ventas")
	foreign := app.Actor{TenantID: uuid.New(), UserID: id.New(), Admin: true}
	e.as(foreign)
	_, err := e.svc.Get(e.ctx(), in.ID)
	require.ErrorIs(t, err, domain.ErrNotFound, "ids are checked against the company of the request")
}

func TestProviders_AdminOnly(t *testing.T) {
	e := newEnv(t)
	ps, err := e.svc.Providers(e.ctx())
	require.NoError(t, err)
	require.Len(t, ps, 1)
	e.as(e.agentActor())
	_, err = e.svc.Providers(e.ctx())
	require.ErrorIs(t, err, errForbidden)
}

func TestUpdate(t *testing.T) {
	e := newEnv(t)
	in := e.seed(t, "Ventas")

	v, err := e.svc.Update(e.ctx(), in.ID, 1, domain.Patch{Name: ptr("Ventas 2"), ReopenWindowDays: ptr(30), ReplyPolicy: ptr(domain.ReplyAssigneeOnly)})
	require.NoError(t, err)
	require.Equal(t, "Ventas 2", v.Name)
	require.EqualValues(t, 2, v.Version)
	require.Equal(t, 30, v.ReopenWindowDays)
	require.Contains(t, e.logs.String(), "inbox.settings_changed")
	require.Contains(t, e.logs.String(), "reopen_window_days", "field names are logged")
	require.NotContains(t, e.logs.String(), "Ventas 2", "never the values")

	t.Run("stale version", func(t *testing.T) {
		_, err := e.svc.Update(e.ctx(), in.ID, 1, domain.Patch{Name: ptr("Otro")})
		require.ErrorIs(t, err, domain.ErrVersionConflict)
	})
	t.Run("invalid", func(t *testing.T) {
		_, err := e.svc.Update(e.ctx(), in.ID, 2, domain.Patch{ReopenWindowDays: ptr(999)})
		var ve *domain.ValidationError
		require.ErrorAs(t, err, &ve)
	})
	t.Run("name taken", func(t *testing.T) {
		e.seed(t, "Soporte")
		_, err := e.svc.Update(e.ctx(), in.ID, 2, domain.Patch{Name: ptr("soporte")})
		require.ErrorIs(t, err, domain.ErrNameTaken, "case insensitive")
	})
	t.Run("nothing to change", func(t *testing.T) {
		v, err := e.svc.Update(e.ctx(), in.ID, 2, domain.Patch{})
		require.NoError(t, err)
		require.EqualValues(t, 2, v.Version, "no write, no version bump")
		_, err = e.svc.Update(e.ctx(), in.ID, 1, domain.Patch{})
		require.ErrorIs(t, err, domain.ErrVersionConflict)
	})
	t.Run("archived", func(t *testing.T) {
		_, _ = e.repo.Archive(e.ctx(), e.tenant, in.ID, t0)
		_, err := e.svc.Update(e.ctx(), in.ID, 2, domain.Patch{Name: ptr("Z")})
		require.ErrorIs(t, err, domain.ErrArchived)
	})
	t.Run("not found and forbidden", func(t *testing.T) {
		_, err := e.svc.Update(e.ctx(), uuid.New(), 1, domain.Patch{Name: ptr("Z")})
		require.ErrorIs(t, err, domain.ErrNotFound)
		e.as(e.agentActor())
		_, err = e.svc.Update(e.ctx(), in.ID, 2, domain.Patch{Name: ptr("Z")})
		require.ErrorIs(t, err, errForbidden)
	})
}

func TestMembers(t *testing.T) {
	e := newEnv(t)
	in := e.seed(t, "Ventas")
	a, b := e.member(), e.member()
	e.svcTenantRole(a, "agent")
	e.svcTenantRole(b, "supervisor")

	got, err := e.svc.AddMembers(e.ctx(), in.ID, []uuid.UUID{a, b, a})
	require.NoError(t, err)
	require.Len(t, got, 2, "duplicates in the request are one")
	for _, m := range got {
		require.NotEmpty(t, m.Email)
		require.NotEmpty(t, m.Role)
	}

	again, err := e.svc.AddMembers(e.ctx(), in.ID, []uuid.UUID{a})
	require.NoError(t, err, "idempotent")
	require.Len(t, again, 2)

	// All or nothing: one stranger fails the request and adds nobody.
	c := e.member()
	_, err = e.svc.AddMembers(e.ctx(), in.ID, []uuid.UUID{c, id.New()})
	require.ErrorIs(t, err, domain.ErrInvalidMember)
	ok, _ := e.repo.IsMember(e.ctx(), e.tenant, in.ID, c)
	require.False(t, ok)

	_, err = e.svc.AddMembers(e.ctx(), in.ID, make([]uuid.UUID, 101))
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve, "at most 100 per request")

	require.NoError(t, e.svc.RemoveMember(e.ctx(), in.ID, a))
	require.NoError(t, e.svc.RemoveMember(e.ctx(), in.ID, a), "idempotent")
	list, err := e.svc.ListMembers(e.ctx(), in.ID)
	require.NoError(t, err)
	require.Len(t, list, 1)

	t.Run("an archived inbox takes no changes", func(t *testing.T) {
		_, _ = e.repo.Archive(e.ctx(), e.tenant, in.ID, t0)
		_, err := e.svc.AddMembers(e.ctx(), in.ID, []uuid.UUID{a})
		require.ErrorIs(t, err, domain.ErrArchived)
		require.ErrorIs(t, e.svc.RemoveMember(e.ctx(), in.ID, b), domain.ErrArchived)
	})
	t.Run("who may look", func(t *testing.T) {
		in2 := e.seed(t, "Otra")
		agent := e.agentActor()
		e.as(agent)
		_, err := e.svc.ListMembers(e.ctx(), in2.ID)
		require.ErrorIs(t, err, domain.ErrNotFound, "not their inbox")
		_, err = e.svc.AddMembers(e.ctx(), in2.ID, []uuid.UUID{a})
		require.ErrorIs(t, err, errForbidden)
		require.ErrorIs(t, e.svc.RemoveMember(e.ctx(), in2.ID, a), errForbidden)
	})
}

func TestMemberAdditionLocksTheInboxForShare(t *testing.T) {
	e := newEnv(t)
	in := e.seed(t, "Ventas")
	*e.log = nil
	_, err := e.svc.AddMembers(e.ctx(), in.ID, []uuid.UUID{e.member()})
	require.NoError(t, err)
	require.Equal(t, []string{"lock_inbox_share", "add_members"}, *e.log)
}

func TestPublicAPI(t *testing.T) {
	e := newEnv(t)
	in := e.seed(t, "Ventas")
	m := e.member()
	e.repo.members[in.ID][m] = t0
	ctx := e.ctx()

	got, err := e.svc.GetInbox(ctx, in.ID)
	require.NoError(t, err)
	require.Equal(t, "Ventas", got.Name)

	byConn, err := e.svc.ByConnection(ctx, in.ConnectionID)
	require.NoError(t, err)
	require.Equal(t, in.ID, byConn.ID)
	_, err = e.svc.ByConnection(ctx, uuid.New())
	require.ErrorIs(t, err, domain.ErrNotFound)

	yes, _ := e.svc.IsMember(ctx, in.ID, m)
	no, _ := e.svc.IsMember(ctx, in.ID, e.admin.UserID)
	require.True(t, yes)
	require.False(t, no, "an admin who was not added is not a member")

	ids, err := e.svc.MemberUserIDs(ctx, in.ID)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{m}, ids)

	pol, err := e.svc.Policy(ctx, in.ID)
	require.NoError(t, err)
	require.Equal(t, domain.Policy{ReplyPolicy: domain.ReplyOpen, ReopenWindowDays: 7}, pol)
}
