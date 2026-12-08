//go:build integration

package isolation_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/tx"
	"github.com/Olmedo1996/omni/tests/isolation"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// perCompany is how many goroutines work for each company at the same time.
const perCompany = 20

// leftover reads the company set on a connection and the memberships it can see: without
// a company, none.
const leftover = `SELECT coalesce(current_setting('app.tenant_id', true), ''), (SELECT count(*) FROM memberships)`

// Milestone H1, acceptance criterion 11: two companies working at once over the same two
// connections never see or change each other's data, and the company set in a transaction
// does not survive into the next one on that connection (spec 0005 §6).
func TestTwoCompaniesInParallel(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)

	// Two connections for everybody, to force their reuse.
	u, err := url.Parse(w.Env.DB.AppURL)
	require.NoError(t, err)
	q := u.Query()
	q.Set("pool_max_conns", "2")
	u.RawQuery = q.Encode()
	pool, err := db.Open(ctx, u.String())
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	require.EqualValues(t, 2, pool.Config().MaxConns)
	w.Env.DB.AppPool = pool
	w.Env.Build()

	a, b := w.A, w.B
	sides := []struct {
		own, other isolation.Company
		admin      *testkit.Client
	}{{a, b, w.Admin(a)}, {b, a, w.Admin(b)}}

	// The HTTP requests set the company on every transaction, so they would not notice
	// one left on the connection: a transaction without company, right after, would.
	runner := tx.NewRunner(pool, testkit.Discard)
	withoutCompany := func() error {
		return runner.WithoutTenant(ctx, "test.leftover_company", func(ctx context.Context) error {
			q, err := tx.From(ctx)
			if err != nil {
				return err
			}
			var setting string
			var rows int
			if err := q.QueryRow(ctx, leftover).Scan(&setting, &rows); err != nil {
				return err
			}
			if setting != "" || rows != 0 {
				return fmt.Errorf("a transaction without company sees app.tenant_id=%q and %d memberships", setting, rows)
			}
			return nil
		})
	}

	// Goroutines report errors: require must only be called from the test's own goroutine.
	var wg sync.WaitGroup
	failures := make(chan error, 10*perCompany*len(sides))
	for _, side := range sides {
		for i := range perCompany {
			wg.Go(func() {
				for _, call := range []struct {
					method, path, body string
					status             int
				}{
					{http.MethodGet, "/api/v1/tenant/members", "", http.StatusOK},
					{http.MethodGet, "/api/v1/tenant", "", http.StatusOK},
					{http.MethodPost, "/api/v1/tenant/invitations",
						fmt.Sprintf(`{"email":"%s-parallel-%d@example.com","role":"agent"}`, side.own.Mark, i), http.StatusCreated},
				} {
					rec := side.admin.Do(call.method, call.path, call.body)
					if rec.Code != call.status {
						failures <- fmt.Errorf("%s %s %s: %d %s", side.own.Mark, call.method, call.path, rec.Code, rec.Body)
					}
					if leaks := isolation.Leaks(rec, side.other); len(leaks) > 0 {
						failures <- fmt.Errorf("%s %s %s shows %v", side.own.Mark, call.method, call.path, leaks)
					}
					if err := withoutCompany(); err != nil {
						failures <- err
					}
				}
			})
		}
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Error(err)
	}

	// And at the end, neither of the two connections keeps a company.
	conns := make([]*pgxpool.Conn, 2)
	for i := range conns {
		conns[i], err = pool.Acquire(ctx)
		require.NoError(t, err)
		defer conns[i].Release()
		var setting string
		var rows int
		require.NoError(t, conns[i].QueryRow(ctx, leftover).Scan(&setting, &rows))
		require.Empty(t, setting, "connection %d keeps a company", i)
		require.Zero(t, rows)
	}

	for _, side := range sides {
		require.Equal(t, perCompany, w.Env.Count(
			`SELECT count(*) FROM invitations WHERE tenant_id = $1 AND email LIKE $2`, side.own.ID, side.own.Mark+"-parallel-%"))
		require.Zero(t, w.Env.Count(
			`SELECT count(*) FROM invitations WHERE tenant_id = $1 AND email LIKE $2`, side.other.ID, side.own.Mark+"-parallel-%"))
	}
}
