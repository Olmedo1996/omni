//go:build integration

package contacts_test

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type summary struct {
	ID      string  `json:"id"`
	Name    *string `json:"name"`
	Email   *string `json:"email"`
	Phone   *string `json:"phone"`
	Blocked bool    `json:"blocked"`
	Deleted bool    `json:"deleted"`
}

type page struct {
	Items      []summary `json:"items"`
	NextCursor *string   `json:"next_cursor"`
}

func (w *apiWorld) list(t *testing.T, c *testkit.Client, query url.Values) *page {
	t.Helper()
	rec := c.Do(http.MethodGet, "/api/v1/contacts?"+query.Encode(), "")
	p := testkit.Decode[page](t, rec, http.StatusOK)
	return &p
}

// walk follows next_cursor until the end and returns every row, failing on a repeated id.
func (w *apiWorld) walk(t *testing.T, c *testkit.Client, query url.Values) []summary {
	t.Helper()
	var all []summary
	seen := map[string]bool{}
	for range 100 {
		p := w.list(t, c, query)
		for _, s := range p.Items {
			require.False(t, seen[s.ID], "contact %s listed twice", s.ID)
			seen[s.ID] = true
		}
		all = append(all, p.Items...)
		if p.NextCursor == nil {
			return all
		}
		query.Set("cursor", *p.NextCursor)
	}
	t.Fatal("pagination did not end")
	return nil
}

// seed inserts n contacts as the owner: every third one without a name, spread over time.
func (w *apiWorld) seed(t *testing.T, tenant uuid.UUID, n int) {
	t.Helper()
	_, err := w.env.DB.Pool.Exec(context.Background(), `
		INSERT INTO contacts (id, tenant_id, name, email, phone, created_at)
		SELECT gen_random_uuid(), $1,
		       CASE WHEN i % 3 = 0 THEN NULL ELSE 'Person ' || lpad((i % 40)::text, 3, '0') END,
		       'person' || i || '@example.com',
		       '+34600' || lpad(i::text, 6, '0'),
		       now() - (i || ' seconds')::interval
		FROM generate_series(1, $2) AS i`, tenant, n)
	require.NoError(t, err)
}

func TestList_PagesByNameAndRecentWithoutRepeatsOrGaps(t *testing.T) {
	w := newAPIWorld(t)
	w.seed(t, w.tenant, 130)

	for _, sort := range []string{"name", "recent"} {
		q := url.Values{"sort": {sort}, "limit": {"17"}}
		all := w.walk(t, w.agent, q)
		require.Len(t, all, 130, "sort=%s: every contact once", sort)
		if sort == "name" {
			// Named ones in order, then the ones without a name (spread over several pages).
			seenNull := false
			prev := ""
			for _, s := range all {
				if s.Name == nil {
					seenNull = true
					continue
				}
				require.False(t, seenNull, "a named contact after an unnamed one")
				require.GreaterOrEqual(t, strings.ToLower(*s.Name), prev)
				prev = strings.ToLower(*s.Name)
			}
			require.True(t, seenNull)
		}
	}
	// The default page is 50 and there is a next one.
	p := w.list(t, w.agent, url.Values{})
	require.Len(t, p.Items, 50)
	require.NotNil(t, p.NextCursor)
	// Too big a page is a client error.
	rec := w.agent.Do(http.MethodGet, "/api/v1/contacts?limit=101", "")
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body)
	rec = w.agent.Do(http.MethodGet, "/api/v1/contacts?sort=other", "")
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body)
}

func TestList_Search(t *testing.T) {
	w := newAPIWorld(t)
	w.env.Exec(`INSERT INTO contacts (id, tenant_id, name, email, phone) VALUES
		(gen_random_uuid(), $1, 'Ana María López', 'ana@example.com', '+34600123456'),
		(gen_random_uuid(), $1, 'Beto 100% real', 'beto@example.com', '+34611222333'),
		(gen_random_uuid(), $1, 'Carla_Diaz', NULL, NULL),
		(gen_random_uuid(), $1, NULL, 'sin.nombre@example.com', '+14155550100')`, w.tenant)
	count := func(q string) int {
		return len(w.list(t, w.agent, url.Values{"q": {q}}).Items)
	}
	require.Equal(t, 1, count("ana m"), "contains, any case")
	require.Equal(t, 1, count("LÓPEZ"), "accents lower-case with the name")
	require.Equal(t, 1, count("sin.nombre@"), "inside the email")
	require.Equal(t, 1, count("600 123"), "digits of the phone ignore spaces")
	require.Equal(t, 1, count("+34-600-1"), "and hyphens")
	require.Equal(t, 1, count("415 555"))
	// % and _ are text, not wildcards.
	require.Equal(t, 1, count("100%"))
	require.Equal(t, 1, count("a_D"))
	require.Zero(t, count("%%"), "%% does not match everything")
	require.Zero(t, count("__"), "__ does not match everything")
	require.Zero(t, count("zzz"))
	rec := w.agent.Do(http.MethodGet, "/api/v1/contacts?q=a", "")
	require.Equal(t, "validation_failed", testkit.Code(t, rec, http.StatusUnprocessableEntity))
}

func TestList_BlockedAndDeletedFilters(t *testing.T) {
	w := newAPIWorld(t)
	admin := w.env.Count(`SELECT count(*) FROM users WHERE email = 'admin@example.com'`)
	require.Equal(t, 1, admin)
	var adminID uuid.UUID
	require.NoError(t, w.env.DB.Pool.QueryRow(context.Background(), `SELECT id FROM users WHERE email = 'admin@example.com'`).Scan(&adminID))
	w.env.Exec(`INSERT INTO contacts (id, tenant_id, name, blocked_at, blocked_by) VALUES (gen_random_uuid(), $1, 'Blocked one', now(), $2)`, w.tenant, adminID)
	w.env.Exec(`INSERT INTO contacts (id, tenant_id, name, deleted_at) VALUES (gen_random_uuid(), $1, 'Deleted one', now())`, w.tenant)
	w.env.Exec(`INSERT INTO contacts (id, tenant_id, name) VALUES (gen_random_uuid(), $1, 'Plain one')`, w.tenant)

	names := func(p *page) []string {
		var out []string
		for _, s := range p.Items {
			out = append(out, *s.Name)
		}
		return out
	}
	require.Equal(t, []string{"Blocked one", "Plain one"}, names(w.list(t, w.agent, url.Values{})), "deleted ones are not listed")
	require.Equal(t, []string{"Blocked one"}, names(w.list(t, w.agent, url.Values{"blocked": {"true"}})))
	require.Equal(t, []string{"Plain one"}, names(w.list(t, w.agent, url.Values{"blocked": {"false"}})))

	// Deleted ones need contacts.delete.
	rec := w.agent.Do(http.MethodGet, "/api/v1/contacts?deleted=true", "")
	require.Equal(t, "forbidden", testkit.Code(t, rec, http.StatusForbidden))
	deleted := w.list(t, w.admin, url.Values{"deleted": {"true"}})
	require.Equal(t, []string{"Deleted one"}, names(deleted))
	require.True(t, deleted.Items[0].Deleted)
}

func TestList_CursorsAreSignedAndBoundToCompanyAndSort(t *testing.T) {
	w := newAPIWorld(t)
	w.seed(t, w.tenant, 30)
	first := w.list(t, w.agent, url.Values{"sort": {"name"}, "limit": {"5"}})
	require.NotNil(t, first.NextCursor)
	cursor := *first.NextCursor

	bad := func(q url.Values) {
		t.Helper()
		rec := w.agent.Do(http.MethodGet, "/api/v1/contacts?"+q.Encode(), "")
		require.Equal(t, "invalid_cursor", testkit.Code(t, rec, http.StatusUnprocessableEntity), q.Encode())
	}
	bad(url.Values{"sort": {"recent"}, "cursor": {cursor}}) // another order
	tampered := "xx"
	if strings.HasSuffix(cursor, tampered) {
		tampered = "yy"
	}
	bad(url.Values{"sort": {"name"}, "cursor": {cursor[:len(cursor)-2] + tampered}})
	bad(url.Values{"sort": {"name"}, "cursor": {"not-a-cursor"}})
	bad(url.Values{"sort": {"name"}, "cursor": {strings.Repeat("a", 5000)}})

	// A cursor of another company.
	otherAdmin := w.env.User("other@example.com")
	other := w.env.Company("Other", map[uuid.UUID]string{otherAdmin: "admin"})
	w.seed(t, other, 30)
	oc := w.env.Login("other@example.com")
	oc.Activate(other)
	foreign := w.list(t, oc, url.Values{"sort": {"name"}, "limit": {"5"}})
	require.NotNil(t, foreign.NextCursor)
	bad(url.Values{"sort": {"name"}, "cursor": {*foreign.NextCursor}})
	// And the cursor of this company still works.
	require.Equal(t, http.StatusOK, w.agent.Do(http.MethodGet, "/api/v1/contacts?"+url.Values{"sort": {"name"}, "cursor": {cursor}}.Encode(), "").Code)
}

// Plan §5 asked to check that the search uses the trigram indexes with the application
// role and row level security. It cannot: LIKE is not leakproof, so under RLS the planner
// refuses to use an index for it (as the owner, which RLS does not filter in this
// test database, the same query does use the GIN indexes). What this test pins down is what
// the search costs instead: it reads only the rows of the company (tenant_id index), never
// the whole table, and stays fast at 10,000 contacts of the company.
func TestList_SearchIsBoundedByTheCompanyUnderRLS(t *testing.T) {
	w := newAPIWorld(t)
	w.seed(t, w.tenant, 10000)
	other := uuid.New()
	w.env.Exec(`INSERT INTO tenants (id, name) VALUES ($1, 'Noise')`, other)
	w.seed(t, other, 10000)
	w.env.Exec(`ANALYZE contacts`)

	explain := func(analyze bool, setup string) string {
		ctx := context.Background()
		tx, err := w.env.DB.AppPool.Begin(ctx)
		require.NoError(t, err)
		defer func() { _ = tx.Rollback(ctx) }()
		_, err = tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, w.tenant.String())
		require.NoError(t, err)
		if setup != "" {
			_, err = tx.Exec(ctx, setup)
			require.NoError(t, err)
		}
		prefix := "EXPLAIN "
		if analyze {
			prefix = "EXPLAIN (ANALYZE) "
		}
		rows, err := tx.Query(ctx, prefix+`SELECT * FROM contacts
			WHERE tenant_id = $1 AND deleted_at IS NULL
			  AND (lower(name) LIKE $2 OR email LIKE $2 OR phone LIKE $2)
			ORDER BY (name IS NULL), (lower(name) COLLATE "C"), id LIMIT 51`, w.tenant, "%person 017%")
		require.NoError(t, err)
		var plan []string
		for rows.Next() {
			var line string
			require.NoError(t, rows.Scan(&line))
			plan = append(plan, line)
		}
		require.NoError(t, rows.Err())
		return strings.Join(plan, "\n")
	}
	// Without sequential scans the plan must be bounded by the company: an index condition
	// on tenant_id, not a read of the 20,000 rows of the table.
	bounded := explain(false, `SET LOCAL enable_seqscan = off`)
	require.Regexp(t, `Index Cond: \(tenant_id =`, bounded)

	analyzed := explain(true, "")
	t.Log(analyzed)
	m := regexp.MustCompile(`Execution Time: ([0-9.]+) ms`).FindStringSubmatch(analyzed)
	require.NotNil(t, m, analyzed)
	ms, err := strconv.ParseFloat(m[1], 64)
	require.NoError(t, err)
	require.Less(t, ms, 250.0, "a search over 10,000 contacts of the company took too long:\n%s", analyzed)
}
