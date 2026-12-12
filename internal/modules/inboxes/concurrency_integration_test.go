//go:build integration

package inboxes_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/app"
	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

// Spec 0008 §6 and §11: what PostgreSQL (constraints, row locks, version) guarantees when
// many requests arrive at once. Every test waits at a barrier so that all goroutines start
// together, and checks the invariant in the database, not only in the answers.

// race runs fn n times at once and returns the n errors.
func race(n int, fn func(i int) error) []error {
	start := make(chan struct{})
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = fn(i)
		}()
	}
	close(start)
	wg.Wait()
	return errs
}

// outcome counts the errors: successes, and each error that is one of the allowed ones.
// Any other error fails the test.
func outcome(t *testing.T, errs []error, allowed ...error) (ok int, failed map[error]int) {
	t.Helper()
	failed = map[error]int{}
next:
	for _, err := range errs {
		if err == nil {
			ok++
			continue
		}
		for _, a := range allowed {
			if isErr(err, a) {
				failed[a]++
				continue next
			}
		}
		require.NoError(t, err, "an error that is not one of the expected outcomes")
	}
	return ok, failed
}

// isErr matches sentinel errors with errors.Is and the typed ones by their type.
func isErr(err, target error) bool {
	switch target.(type) {
	case *domain.AlreadyConnectedError:
		var a *domain.AlreadyConnectedError
		return errors.As(err, &a)
	default:
		return errors.Is(err, target)
	}
}

func (e env) scalar(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, e.d.Pool.QueryRow(context.Background(), sql, args...).Scan(&n))
	return n
}

// assertInvariants are the facts that must hold after any mix of operations.
func (e env) assertInvariants(t *testing.T) {
	t.Helper()
	require.Zero(t, e.scalar(t, `SELECT count(*) FROM channel_connections c
		WHERE NOT EXISTS (SELECT 1 FROM inboxes i WHERE i.connection_id = c.id)`), "a connection without an inbox")
	require.Zero(t, e.scalar(t, `SELECT count(*) FROM inboxes i JOIN channel_connections c ON c.id = i.connection_id
		WHERE i.archived_at IS NOT NULL AND c.status = 'active'`), "an archived inbox with its account still active")
	require.Zero(t, e.scalar(t, `SELECT count(*) FROM (SELECT provider, external_id FROM channel_connections
		WHERE status = 'active' GROUP BY 1, 2 HAVING count(*) > 1) d`), "one account active twice")
	require.Zero(t, e.scalar(t, `SELECT count(*) FROM inbox_members m WHERE NOT EXISTS
		(SELECT 1 FROM memberships s WHERE s.tenant_id = m.tenant_id AND s.user_id = m.user_id)`), "a member who left the company")
	require.Zero(t, e.scalar(t, `SELECT count(*) FROM (SELECT tenant_id, lower(name) FROM inboxes
		WHERE archived_at IS NULL GROUP BY 1, 2 HAVING count(*) > 1) d`), "a name twice among active inboxes")
}

func TestConcurrent_TwoCompaniesConnectTheSameAccount(t *testing.T) {
	e := newEnv(t)
	other := newEnv2(t, e)
	const n = 50

	errs := race(2*n, func(i int) error {
		who := e
		if i%2 == 1 {
			who = other
		}
		_, err := who.svc.Create(who.ctx(), create("shared-acct", fmt.Sprintf("Inbox %d", i)))
		return err
	})
	ok, failed := outcome(t, errs, &domain.AlreadyConnectedError{}, domain.ErrExternalIDInUse, domain.ErrNameTaken)

	require.Equal(t, 1, ok, "exactly one winner")
	lost := 0
	for _, c := range failed {
		lost += c
	}
	require.Equal(t, 2*n-1, lost)
	require.Equal(t, 1, e.scalar(t, `SELECT count(*) FROM channel_connections WHERE external_id = 'shared-acct' AND status = 'active'`))
	require.Equal(t, 1, e.count(t, "channel_connections"), "the losers left nothing behind")
	require.Equal(t, 1, e.count(t, "inboxes"))
	e.assertInvariants(t)
}

func TestConcurrent_DoubleSubmitMakesOneInbox(t *testing.T) {
	e := newEnv(t)
	errs := race(20, func(int) error {
		_, err := e.svc.Create(e.ctx(), create("acct-dbl", "Ventas"))
		return err
	})
	ok, _ := outcome(t, errs, &domain.AlreadyConnectedError{}, domain.ErrNameTaken)
	require.Equal(t, 1, ok)
	require.Equal(t, 1, e.count(t, "inboxes"))
	require.Equal(t, 1, e.count(t, "channel_connections"))
	e.assertInvariants(t)
}

func TestConcurrent_TheInboxLimitHolds(t *testing.T) {
	e := newEnv(t)
	const n = 150
	errs := race(n, func(i int) error {
		_, err := e.svc.Create(e.ctx(), create(fmt.Sprintf("acct-%d", i), fmt.Sprintf("Inbox %d", i)))
		return err
	})
	ok, failed := outcome(t, errs, domain.ErrLimitReached)
	require.Equal(t, domain.MaxInboxesPerTenant, ok)
	require.Equal(t, n-domain.MaxInboxesPerTenant, failed[domain.ErrLimitReached])
	require.Equal(t, domain.MaxInboxesPerTenant, e.scalar(t, `SELECT count(*) FROM inboxes WHERE archived_at IS NULL`))
	require.Equal(t, domain.MaxInboxesPerTenant, e.count(t, "channel_connections"))
	e.assertInvariants(t)
}

// disconnected makes an inbox and disconnects it, returning it and its account.
func (e env) disconnected(t *testing.T, name, account string) uuid.UUID {
	t.Helper()
	v, err := e.svc.Create(e.ctx(), create(account, name))
	require.NoError(t, err)
	require.NoError(t, e.svc.Disconnect(e.ctx(), v.ID))
	return v.ID
}

func reconnect(account string) app.ReconnectInput {
	return app.ReconnectInput{Config: map[string]string{"account": account}, Credentials: map[string]string{"token": "t2"}}
}

func TestConcurrent_DisconnectVsReconnect(t *testing.T) {
	for round := range 5 {
		e := newEnv(t)
		account := fmt.Sprintf("acct-dr-%d", round)
		inbox := e.disconnected(t, "Ventas", account)
		errs := race(20, func(i int) error {
			if i%2 == 0 {
				_, err := e.svc.Reconnect(e.ctx(), inbox, reconnect(account))
				return err
			}
			return e.svc.Disconnect(e.ctx(), inbox)
		})
		outcome(t, errs, domain.ErrAlreadyActive)

		// Either state is fine, but the row must be coherent: credentials iff active.
		require.Zero(t, e.scalar(t, `SELECT count(*) FROM channel_connections WHERE
			(status = 'active') <> (credentials_enc IS NOT NULL AND webhook_token_hash IS NOT NULL)`))
		require.Equal(t, 1, e.count(t, "channel_connections"))
		e.assertInvariants(t)
	}
}

func TestConcurrent_ReconnectVsAnotherCompanyTakingTheAccount(t *testing.T) {
	for round := range 5 {
		e := newEnv(t)
		other := newEnv2(t, e)
		account := fmt.Sprintf("acct-lost-%d", round)
		inbox := e.disconnected(t, "Ventas", account)

		errs := race(2, func(i int) error {
			if i == 0 {
				_, err := e.svc.Reconnect(e.ctx(), inbox, reconnect(account))
				return err
			}
			_, err := other.svc.Create(other.ctx(), create(account, "Mine"))
			return err
		})
		ok, _ := outcome(t, errs, domain.ErrExternalIDInUse, &domain.AlreadyConnectedError{})
		require.Equal(t, 1, ok, "one of the two gets the account")
		require.Equal(t, 1, e.scalar(t, `SELECT count(*) FROM channel_connections WHERE external_id = $1 AND status = 'active'`, account))
		require.Equal(t, 1, e.scalar(t, `SELECT count(*) FROM inboxes WHERE id = $1 AND archived_at IS NULL`, inbox), "the first inbox is not lost")
		e.assertInvariants(t)
	}
}

func TestConcurrent_ReconnectVsArchiveNeverLeavesAnArchivedInboxActive(t *testing.T) {
	for round := range 10 {
		e := newEnv(t)
		account := fmt.Sprintf("acct-ra-%d", round)
		inbox := e.disconnected(t, "Ventas", account)
		errs := race(10, func(i int) error {
			if i%2 == 0 {
				_, err := e.svc.Reconnect(e.ctx(), inbox, reconnect(account))
				return err
			}
			return e.svc.Archive(e.ctx(), inbox)
		})
		outcome(t, errs, domain.ErrArchived, domain.ErrAlreadyActive)
		e.assertInvariants(t)
		if e.scalar(t, `SELECT count(*) FROM inboxes WHERE id = $1 AND archived_at IS NOT NULL`, inbox) == 1 {
			require.Zero(t, e.scalar(t, `SELECT count(*) FROM channel_connections WHERE status = 'active'`))
		}
	}
}

func TestConcurrent_AddMemberVsLeavingTheCompany(t *testing.T) {
	for range 10 {
		e := newEnv(t)
		in := e.inbox(t, "Ventas")
		agent := id.New()
		e.user(t, agent, "agent")
		errs := race(2, func(i int) error {
			if i == 0 {
				_, err := e.svc.AddMembers(e.ctx(), in.ID, []uuid.UUID{agent})
				return err
			}
			_, err := e.d.Pool.Exec(context.Background(), `DELETE FROM memberships WHERE tenant_id = $1 AND user_id = $2`, e.tenant, agent)
			return err
		})
		outcome(t, errs, domain.ErrInvalidMember)
		require.Zero(t, e.scalar(t, `SELECT count(*) FROM inbox_members WHERE user_id = $1`, agent),
			"the person left the company, so they are in no inbox, whatever the order")
		e.assertInvariants(t)
	}
}

func TestConcurrent_AddMemberVsArchive(t *testing.T) {
	for range 10 {
		e := newEnv(t)
		in := e.inbox(t, "Ventas")
		agent := id.New()
		e.user(t, agent, "agent")
		errs := race(2, func(i int) error {
			if i == 0 {
				_, err := e.svc.AddMembers(e.ctx(), in.ID, []uuid.UUID{agent})
				return err
			}
			return e.svc.Archive(e.ctx(), in.ID)
		})
		ok, failed := outcome(t, errs, domain.ErrArchived)
		members := e.scalar(t, `SELECT count(*) FROM inbox_members WHERE inbox_id = $1`, in.ID)
		require.Equal(t, 1, e.scalar(t, `SELECT count(*) FROM inboxes WHERE id = $1 AND archived_at IS NOT NULL`, in.ID), "archived in the end")
		if failed[domain.ErrArchived] == 1 {
			require.Zero(t, members, "the refused add left nothing")
			require.Equal(t, 1, ok)
		} else {
			require.Equal(t, 1, members, "added first, then archived: the data is kept")
		}
		e.assertInvariants(t)
	}
}

func TestConcurrent_TwoPatchesWithTheSameVersion(t *testing.T) {
	e := newEnv(t)
	in := e.inbox(t, "Ventas")
	errs := race(20, func(i int) error {
		name := fmt.Sprintf("Name %d", i)
		_, err := e.svc.Update(e.ctx(), in.ID, 1, domain.Patch{Name: &name})
		return err
	})
	ok, failed := outcome(t, errs, domain.ErrVersionConflict)
	require.Equal(t, 1, ok, "one PATCH wins")
	require.Equal(t, 19, failed[domain.ErrVersionConflict])
	require.Equal(t, 2, e.scalar(t, `SELECT version FROM inboxes WHERE id = $1`, in.ID), "the version moved once")
	e.assertInvariants(t)
}

func TestConcurrent_ArchiveVsCreateWithTheSameName(t *testing.T) {
	for round := range 10 {
		e := newEnv(t)
		in := e.inbox(t, "Ventas")
		errs := race(2, func(i int) error {
			if i == 0 {
				return e.svc.Archive(e.ctx(), in.ID)
			}
			_, err := e.svc.Create(e.ctx(), create(fmt.Sprintf("acct-new-%d", round), "Ventas"))
			return err
		})
		outcome(t, errs, domain.ErrNameTaken)
		require.Equal(t, 1, e.scalar(t, `SELECT count(*) FROM inboxes WHERE id = $1 AND archived_at IS NOT NULL`, in.ID))
		require.LessOrEqual(t, e.scalar(t, `SELECT count(*) FROM inboxes WHERE archived_at IS NULL AND lower(name) = 'ventas'`), 1)
		e.assertInvariants(t)
	}
}
