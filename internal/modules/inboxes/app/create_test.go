package app_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/app"
	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

// A marker that must never reach a log or an error.
var secret = "cred-" + strings.ToUpper("marker") + "-5521"

func input(name string) app.CreateInput {
	return app.CreateInput{Provider: "dev_fake", Config: map[string]string{"account": "acct"}, Credentials: map[string]string{"token": secret}, Name: name}
}

func TestCreate_StepsRunInTheRightOrder(t *testing.T) {
	e := newEnv(t)
	m := e.member()
	in := input("Ventas")
	in.MemberIDs = []uuid.UUID{m}
	*e.log = nil

	v, err := e.svc.Create(e.ctx(), in)
	require.NoError(t, err)
	require.Equal(t, []string{
		"prepare", "verify", // no lock, no transaction yet
		"lock_tenant", "count_inboxes", "connect", "insert_inbox", "add_members",
	}, *e.log, "the network step comes before the company lock, never inside it")
	require.False(t, e.conns.verifyInTx, "Verify ran outside any transaction")
	require.Equal(t, "Ventas", v.Name)
	require.Equal(t, 1, v.MemberCount)
	require.NotNil(t, v.Connection.Admin)
	require.NotNil(t, v.Connection.Admin.WebhookURL, "the creation response shows the URL once")
	require.Empty(t, e.conns.counted, "integrations counts the success inside ConnectTx; inboxes only counts failures")
}

func TestCreate_TheCreatorIsNotAMemberUnlessAdded(t *testing.T) {
	e := newEnv(t)
	v, err := e.svc.Create(e.ctx(), input("Ventas"))
	require.NoError(t, err)
	require.Zero(t, v.MemberCount)
}

func TestCreate_ProviderFailuresWriteNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want error
		rec  string
	}{
		"rejected":    {integrations.ErrRejected, domain.ErrCredentialsRejected, "dev_fake/created/rejected"},
		"unavailable": {integrations.ErrUnavailable, domain.ErrProviderUnavailable, "dev_fake/created/unavailable"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.conns.verifyErr = tc.err
			*e.log = nil
			_, err := e.svc.Create(e.ctx(), input("Ventas"))
			require.ErrorIs(t, err, tc.want)
			require.Equal(t, []string{"prepare", "verify"}, *e.log, "nothing was locked or written")
			require.Equal(t, []string{tc.rec}, e.conns.counted)
		})
	}
}

func TestCreate_Validation(t *testing.T) {
	e := newEnv(t)
	_, err := e.svc.Create(e.ctx(), input("  "))
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)

	in := input("X")
	in.MemberIDs = make([]uuid.UUID, 101)
	_, err = e.svc.Create(e.ctx(), in)
	require.ErrorAs(t, err, &ve)

	// Errors of the provider fields keep the position and lose nothing else.
	e.conns.prepareErr = &integrations.ValidationError{Fields: []integrations.FieldError{{Field: "credentials.token", Code: "required"}}}
	_, err = e.svc.Create(e.ctx(), input("X"))
	require.ErrorAs(t, err, &ve)
	require.Equal(t, []domain.FieldError{{Field: "credentials.token", Code: "required"}}, ve.Fields)

	e.conns.prepareErr = integrations.ErrUnknownProvider
	_, err = e.svc.Create(e.ctx(), input("X"))
	require.ErrorIs(t, err, domain.ErrUnknownProvider)
	require.Empty(t, e.repo.inboxes)
}

func TestCreate_Forbidden(t *testing.T) {
	e := newEnv(t)
	e.as(e.agentActor())
	_, err := e.svc.Create(e.ctx(), input("X"))
	require.ErrorIs(t, err, errForbidden)
	require.Empty(t, *e.log, "nothing ran")
}

func TestCreate_RateLimited(t *testing.T) {
	e := newEnv(t)
	e.lim.deny = true
	_, err := e.svc.Create(e.ctx(), input("X"))
	var rl *domain.RateLimitedError
	require.ErrorAs(t, err, &rl)
	require.NotZero(t, rl.RetryAfter)
	require.Empty(t, *e.log, "the provider was not called")
}

func TestCreate_LimitOf100Inboxes(t *testing.T) {
	e := newEnv(t)
	for i := range domain.MaxInboxesPerTenant {
		e.seed(t, "Inbox "+string(rune('A'+i%26))+string(rune('a'+i/26)))
	}
	*e.log = nil
	_, err := e.svc.Create(e.ctx(), input("One more"))
	require.ErrorIs(t, err, domain.ErrLimitReached)
	require.Equal(t, []string{"prepare", "verify", "lock_tenant", "count_inboxes"}, *e.log, "refused before storing anything")

	// Archived inboxes do not count.
	for _, in := range e.repo.inboxes {
		_, _ = e.repo.Archive(e.ctx(), e.tenant, in.ID, t0)
		break
	}
	_, err = e.svc.Create(e.ctx(), input("One more"))
	require.NoError(t, err)
}

func TestCreate_AccountConflicts(t *testing.T) {
	t.Run("own company, found by the pre-check", func(t *testing.T) {
		e := newEnv(t)
		existing := e.seed(t, "Ventas")
		e.conns.prepareErr = &integrations.AccountInUseError{ConnectionID: existing.ConnectionID}
		_, err := e.svc.Create(e.ctx(), input("Otra"))
		var already *domain.AlreadyConnectedError
		require.ErrorAs(t, err, &already)
		require.Equal(t, existing.ID, already.InboxID, "the connection is translated to its inbox")
		require.Equal(t, []string{"dev_fake/created/conflict"}, e.conns.counted)
	})
	t.Run("own company, found when connecting", func(t *testing.T) {
		e := newEnv(t)
		existing := e.seed(t, "Ventas")
		e.conns.connectErr = &integrations.AccountInUseError{ConnectionID: existing.ConnectionID}
		_, err := e.svc.Create(e.ctx(), input("Otra"))
		var already *domain.AlreadyConnectedError
		require.ErrorAs(t, err, &already)
		require.Equal(t, existing.ID, already.InboxID)
	})
	t.Run("another company: a fixed answer", func(t *testing.T) {
		e := newEnv(t)
		e.conns.connectErr = &integrations.AccountInUseError{}
		_, err := e.svc.Create(e.ctx(), input("Otra"))
		require.ErrorIs(t, err, domain.ErrExternalIDInUse)
		var already *domain.AlreadyConnectedError
		require.NotErrorAs(t, err, &already)
		require.NotContains(t, err.Error(), "dev_fake")
	})
}

func TestCreate_NameTaken(t *testing.T) {
	e := newEnv(t)
	e.seed(t, "Ventas")
	_, err := e.svc.Create(e.ctx(), input("ventas"))
	require.ErrorIs(t, err, domain.ErrNameTaken, "the transaction fails as a whole: the connection is undone with it")
}

func TestCreate_InvalidMemberFailsTheWholeRequest(t *testing.T) {
	e := newEnv(t)
	in := input("Ventas")
	in.MemberIDs = []uuid.UUID{id.New()}
	_, err := e.svc.Create(e.ctx(), in)
	require.ErrorIs(t, err, domain.ErrInvalidMember)
}

func TestNothingSecretIsLoggedOrReturned(t *testing.T) {
	e := newEnv(t)
	_, err := e.svc.Create(e.ctx(), input("Ventas"))
	require.NoError(t, err)
	e.conns.verifyErr = integrations.ErrRejected
	_, err = e.svc.Create(e.ctx(), input("Otra"))
	require.Error(t, err)
	require.NotContains(t, err.Error(), secret)
	require.NotContains(t, e.logs.String(), secret)
	require.NotContains(t, e.logs.String(), "acct", "not even the account id")
	require.Contains(t, e.logs.String(), "inbox.created")
}

func TestDisconnect(t *testing.T) {
	e := newEnv(t)
	in := e.seed(t, "Ventas")
	require.NoError(t, e.svc.Disconnect(e.ctx(), in.ID))
	require.Equal(t, integrations.StatusDisconnected, e.conns.conns[in.ConnectionID].Status)
	require.NoError(t, e.svc.Disconnect(e.ctx(), in.ID), "idempotent")

	require.ErrorIs(t, e.svc.Disconnect(e.ctx(), uuid.New()), domain.ErrNotFound)
	e.as(e.agentActor())
	require.ErrorIs(t, e.svc.Disconnect(e.ctx(), in.ID), errForbidden)
}

func TestReconnect(t *testing.T) {
	e := newEnv(t)
	in := e.seed(t, "Ventas")

	_, err := e.svc.Reconnect(e.ctx(), in.ID, app.ReconnectInput{Config: map[string]string{"account": "x"}, Credentials: map[string]string{"token": secret}})
	require.ErrorIs(t, err, domain.ErrAlreadyActive, "an active inbox is not reconnected")

	require.NoError(t, e.svc.Disconnect(e.ctx(), in.ID))
	*e.log = nil
	v, err := e.svc.Reconnect(e.ctx(), in.ID, app.ReconnectInput{Config: map[string]string{"account": "x"}, Credentials: map[string]string{"token": secret}})
	require.NoError(t, err)
	require.Equal(t, "active", v.Connection.Status)
	require.Equal(t, []string{"prepare", "verify", "lock_inbox_update", "reconnect"}, *e.log,
		"the inbox lock is the first lock, and it comes after the network")
	require.False(t, e.conns.verifyInTx)

	t.Run("another account", func(t *testing.T) {
		require.NoError(t, e.svc.Disconnect(e.ctx(), in.ID))
		e.conns.reconnectErr = integrations.ErrExternalIDMismatch
		_, err := e.svc.Reconnect(e.ctx(), in.ID, app.ReconnectInput{})
		require.ErrorIs(t, err, domain.ErrExternalIDMismatch)
	})
	t.Run("the account was taken meanwhile", func(t *testing.T) {
		e.conns.reconnectErr = &integrations.AccountInUseError{}
		_, err := e.svc.Reconnect(e.ctx(), in.ID, app.ReconnectInput{})
		require.ErrorIs(t, err, domain.ErrExternalIDInUse)
		e.conns.reconnectErr = nil
	})
	t.Run("provider failures", func(t *testing.T) {
		e.conns.verifyErr = integrations.ErrRejected
		_, err := e.svc.Reconnect(e.ctx(), in.ID, app.ReconnectInput{})
		require.ErrorIs(t, err, domain.ErrCredentialsRejected)
		e.conns.verifyErr = integrations.ErrUnavailable
		_, err = e.svc.Reconnect(e.ctx(), in.ID, app.ReconnectInput{})
		require.ErrorIs(t, err, domain.ErrProviderUnavailable)
		e.conns.verifyErr = nil
	})
	t.Run("archived", func(t *testing.T) {
		_, _ = e.repo.Archive(e.ctx(), e.tenant, in.ID, t0)
		_, err := e.svc.Reconnect(e.ctx(), in.ID, app.ReconnectInput{})
		require.ErrorIs(t, err, domain.ErrArchived)
	})
	t.Run("rate limited, not found, forbidden", func(t *testing.T) {
		e.lim.deny = true
		var rl *domain.RateLimitedError
		_, err := e.svc.Reconnect(e.ctx(), in.ID, app.ReconnectInput{})
		require.ErrorAs(t, err, &rl)
		e.lim.deny = false
		_, err = e.svc.Reconnect(e.ctx(), uuid.New(), app.ReconnectInput{})
		require.ErrorIs(t, err, domain.ErrNotFound)
		e.as(e.agentActor())
		_, err = e.svc.Reconnect(e.ctx(), in.ID, app.ReconnectInput{})
		require.ErrorIs(t, err, errForbidden)
	})
}

func TestArchive(t *testing.T) {
	e := newEnv(t)
	in := e.seed(t, "Ventas")
	*e.log = nil
	require.NoError(t, e.svc.Archive(e.ctx(), in.ID))
	require.Equal(t, []string{"lock_inbox_update", "disconnect", "archive_inbox"}, *e.log, "inbox lock, then connection, then the inbox")
	require.Equal(t, integrations.StatusDisconnected, e.conns.conns[in.ConnectionID].Status)
	got, _ := e.repo.Get(e.ctx(), e.tenant, in.ID)
	require.True(t, got.Archived())
	require.Equal(t, []string{"dev_fake/archived/ok"}, e.conns.counted)

	*e.log = nil
	require.NoError(t, e.svc.Archive(e.ctx(), in.ID), "idempotent")
	require.Equal(t, []string{"lock_inbox_update"}, *e.log, "nothing else happened")

	// The name is free again.
	_, err := e.svc.Create(e.ctx(), input("Ventas"))
	require.NoError(t, err)

	require.ErrorIs(t, e.svc.Archive(e.ctx(), uuid.New()), domain.ErrNotFound)
	e.as(e.agentActor())
	require.ErrorIs(t, e.svc.Archive(e.ctx(), in.ID), errForbidden)
}
