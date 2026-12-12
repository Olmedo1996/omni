//go:build integration

package contacts_test

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

// The contact API end to end: real HTTP handler, middlewares, permissions and PostgreSQL as
// the application user.

type apiWorld struct {
	env    *testkit.Env
	tenant uuid.UUID
	admin  *testkit.Client
	agent  *testkit.Client
}

func newAPIWorld(t *testing.T) *apiWorld {
	t.Helper()
	env := testkit.New(t)
	t.Cleanup(func() {
		if t.Failed() {
			t.Log("server log:\n" + env.Logs.String())
		}
	})
	adminID := env.User("admin@example.com")
	agentID := env.User("agent@example.com")
	tenant := env.Company("Acme", map[uuid.UUID]string{adminID: "admin", agentID: "agent"})
	w := &apiWorld{env: env, tenant: tenant, admin: env.Login("admin@example.com"), agent: env.Login("agent@example.com")}
	w.admin.Activate(tenant)
	w.agent.Activate(tenant)
	return w
}

// with returns a copy of the client that sends If-Match (copies run in parallel safely).
func with(c *testkit.Client, version string) *testkit.Client {
	cp := *c
	if version != "" {
		cp.Extra = map[string]string{"If-Match": version}
	}
	return &cp
}

type contactJSON struct {
	ID         string  `json:"id"`
	Name       *string `json:"name"`
	Email      *string `json:"email"`
	Phone      *string `json:"phone"`
	Version    int     `json:"version"`
	Deleted    bool    `json:"deleted"`
	Identities []any   `json:"identities"`
}

func (w *apiWorld) create(t *testing.T, c *testkit.Client, body string) *httptest.ResponseRecorder {
	t.Helper()
	return c.Do(http.MethodPost, "/api/v1/contacts", body)
}

func TestAPI_CreateGetAndUpdateWithETag(t *testing.T) {
	w := newAPIWorld(t)
	rec := w.create(t, w.agent, `{"name":"  Ana Pérez ","email":" ANA@Example.com ","phone":"+34 600-123-456"}`)
	created := testkit.Decode[contactJSON](t, rec, http.StatusCreated)
	require.Equal(t, `"1"`, rec.Header().Get("ETag"))
	require.Equal(t, "Ana Pérez", *created.Name)
	require.Equal(t, "ana@example.com", *created.Email)
	require.Equal(t, "+34600123456", *created.Phone)
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	require.NotNil(t, created.Identities)
	require.Empty(t, created.Identities)

	rec = w.agent.Do(http.MethodGet, "/api/v1/contacts/"+created.ID, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body)
	require.Equal(t, `"1"`, rec.Header().Get("ETag"))

	path := "/api/v1/contacts/" + created.ID
	// No If-Match: 428. A malformed one: 422.
	require.Equal(t, "precondition_required", testkit.Code(t, w.agent.Do(http.MethodPatch, path, `{"name":"X"}`), http.StatusPreconditionRequired))
	require.Equal(t, "validation_failed", testkit.Code(t, with(w.agent, "W/\"1\"").Do(http.MethodPatch, path, `{"name":"X"}`), http.StatusUnprocessableEntity))

	rec = with(w.agent, `"1"`).Do(http.MethodPatch, path, `{"name":"Ana M."}`)
	updated := testkit.Decode[contactJSON](t, rec, http.StatusOK)
	require.Equal(t, `"2"`, rec.Header().Get("ETag"))
	require.Equal(t, "Ana M.", *updated.Name)
	require.Equal(t, "ana@example.com", *updated.Email, "absent fields stay")

	// The old version is stale now.
	require.Equal(t, "version_conflict", testkit.Code(t, with(w.agent, `"1"`).Do(http.MethodPatch, path, `{"name":"Late"}`), http.StatusConflict))

	// Changing nothing keeps the version and writes no history entry.
	events := w.env.Count(`SELECT count(*) FROM contact_events WHERE contact_id = $1`, created.ID)
	rec = with(w.agent, `"2"`).Do(http.MethodPatch, path, `{"name":"Ana M.","email":"ana@example.com"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body)
	require.Equal(t, `"2"`, rec.Header().Get("ETag"))
	require.Equal(t, events, w.env.Count(`SELECT count(*) FROM contact_events WHERE contact_id = $1`, created.ID))

	// An empty string clears a field.
	rec = with(w.agent, `"2"`).Do(http.MethodPatch, path, `{"phone":""}`)
	cleared := testkit.Decode[contactJSON](t, rec, http.StatusOK)
	require.Nil(t, cleared.Phone)

	// The history keeps the names of the changed fields, never their values.
	var fields []string
	rows, err := w.env.DB.Pool.Query(t.Context(), `SELECT unnest(fields) FROM contact_events WHERE contact_id = $1 AND kind = 'updated' ORDER BY created_at, id`, created.ID)
	require.NoError(t, err)
	for rows.Next() {
		var f string
		require.NoError(t, rows.Scan(&f))
		fields = append(fields, f)
	}
	rows.Close()
	require.Equal(t, []string{"name", "phone"}, fields)
}

func TestAPI_ContactWithOnlyANameIsValidAndBadDataIsRejected(t *testing.T) {
	w := newAPIWorld(t)
	require.Equal(t, http.StatusCreated, w.create(t, w.agent, `{"name":"Only name"}`).Code)
	require.Equal(t, http.StatusCreated, w.create(t, w.agent, `{}`).Code)

	rec := w.create(t, w.agent, `{"email":"not-an-email","phone":"600123456"}`)
	p := testkit.Decode[map[string]any](t, rec, http.StatusUnprocessableEntity)
	require.Equal(t, "validation_failed", p["code"])
	got := map[string]string{}
	for _, f := range p["errors"].([]any) {
		m := f.(map[string]any)
		got[m["field"].(string)] = m["code"].(string)
	}
	require.Equal(t, map[string]string{"email": "invalid_email", "phone": "invalid_phone"}, got)
	require.Equal(t, http.StatusUnprocessableEntity, w.create(t, w.agent, `{"email":"añ@example.com"}`).Code, "email is ASCII only")
}

func TestAPI_DuplicatesAndDeletedContacts(t *testing.T) {
	w := newAPIWorld(t)
	first := testkit.Decode[contactJSON](t, w.create(t, w.agent, `{"email":"ana@example.com","phone":"+34600123456"}`), http.StatusCreated)

	rec := w.create(t, w.agent, `{"email":"ANA@example.com"}`)
	p := testkit.Decode[map[string]any](t, rec, http.StatusConflict)
	require.Equal(t, "duplicate_contact", p["code"])
	require.Equal(t, first.ID, p["meta"].(map[string]any)["contact_id"])
	require.Equal(t, "duplicate_contact", testkit.Code(t, w.create(t, w.agent, `{"phone":"+34 600 123 456"}`), http.StatusConflict))

	// A deleted contact still holds its email and phone, and nobody without contacts.delete
	// learns which one.
	w.env.Exec(`UPDATE contacts SET deleted_at = now() WHERE id = $1`, first.ID)
	rec = w.create(t, w.agent, `{"email":"ana@example.com"}`)
	p = testkit.Decode[map[string]any](t, rec, http.StatusConflict)
	require.Equal(t, "duplicate_deleted_contact", p["code"])
	require.NotContains(t, rec.Body.String(), first.ID)

	// A deleted contact does not exist for an agent, and does for an admin.
	require.Equal(t, http.StatusNotFound, w.agent.Do(http.MethodGet, "/api/v1/contacts/"+first.ID, "").Code)
	require.Equal(t, "not_found", testkit.Code(t, with(w.agent, `"1"`).Do(http.MethodPatch, "/api/v1/contacts/"+first.ID, `{"name":"X"}`), http.StatusNotFound))
	adminView := testkit.Decode[contactJSON](t, w.admin.Do(http.MethodGet, "/api/v1/contacts/"+first.ID, ""), http.StatusOK)
	require.True(t, adminView.Deleted)
	// But nobody edits a deleted contact: restore it first.
	require.Equal(t, "contact_deleted", testkit.Code(t, with(w.admin, `"1"`).Do(http.MethodPatch, "/api/v1/contacts/"+first.ID, `{"name":"X"}`), http.StatusConflict))
}

func TestAPI_PatchRejectsTakenValuesWithoutLosingTheContact(t *testing.T) {
	w := newAPIWorld(t)
	a := testkit.Decode[contactJSON](t, w.create(t, w.agent, `{"email":"a@example.com"}`), http.StatusCreated)
	b := testkit.Decode[contactJSON](t, w.create(t, w.agent, `{"email":"b@example.com","phone":"+34600000002"}`), http.StatusCreated)

	rec := with(w.agent, `"1"`).Do(http.MethodPatch, "/api/v1/contacts/"+a.ID, `{"email":"b@example.com"}`)
	p := testkit.Decode[map[string]any](t, rec, http.StatusConflict)
	require.Equal(t, "duplicate_contact", p["code"])
	require.Equal(t, b.ID, p["meta"].(map[string]any)["contact_id"])
	require.Equal(t, "duplicate_contact", testkit.Code(t, with(w.agent, `"1"`).Do(http.MethodPatch, "/api/v1/contacts/"+a.ID, `{"phone":"+34600000002"}`), http.StatusConflict))

	// Nothing changed, and the contact can still be edited with the same version.
	got := testkit.Decode[contactJSON](t, w.agent.Do(http.MethodGet, "/api/v1/contacts/"+a.ID, ""), http.StatusOK)
	require.Equal(t, 1, got.Version)
	require.Equal(t, http.StatusOK, with(w.agent, `"1"`).Do(http.MethodPatch, "/api/v1/contacts/"+a.ID, `{"name":"A"}`).Code)
}

func TestAPI_ConcurrentCreatesOfTheSameEmailMakeOneContact(t *testing.T) {
	w := newAPIWorld(t)
	codes := inParallel(10, func(int) int {
		return w.create(t, with(w.agent, ""), `{"email":"same@example.com","name":"Racer"}`).Code
	})
	require.Equal(t, 1, countOf(codes, http.StatusCreated))
	require.Equal(t, 9, countOf(codes, http.StatusConflict))
	require.Equal(t, 1, w.env.Count(`SELECT count(*) FROM contacts WHERE email = 'same@example.com'`))
	require.Equal(t, 1, w.env.Count(`SELECT count(*) FROM contact_events WHERE kind = 'created'`), "only the winner writes history")
}

func TestAPI_TwoPatchesWithTheSameVersionOneWins(t *testing.T) {
	w := newAPIWorld(t)
	c := testkit.Decode[contactJSON](t, w.create(t, w.agent, `{"name":"Start"}`), http.StatusCreated)
	codes := inParallel(2, func(i int) int {
		return with(w.agent, `"1"`).Do(http.MethodPatch, "/api/v1/contacts/"+c.ID, `{"name":"Writer `+string(rune('A'+i))+`"}`).Code
	})
	require.Equal(t, 1, countOf(codes, http.StatusOK))
	require.Equal(t, 1, countOf(codes, http.StatusConflict))
	require.Equal(t, 2, w.env.Count(`SELECT version FROM contacts WHERE id = $1`, c.ID))
}

func TestAPI_TwoPatchesToTheSameNewEmailOneWins(t *testing.T) {
	w := newAPIWorld(t)
	a := testkit.Decode[contactJSON](t, w.create(t, w.agent, `{"name":"A"}`), http.StatusCreated)
	b := testkit.Decode[contactJSON](t, w.create(t, w.agent, `{"name":"B"}`), http.StatusCreated)
	ids := []string{a.ID, b.ID}
	codes := inParallel(2, func(i int) int {
		return with(w.agent, `"1"`).Do(http.MethodPatch, "/api/v1/contacts/"+ids[i], `{"email":"shared@example.com"}`).Code
	})
	require.Equal(t, 1, countOf(codes, http.StatusOK))
	require.Equal(t, 1, countOf(codes, http.StatusConflict))
	require.Equal(t, 1, w.env.Count(`SELECT count(*) FROM contacts WHERE email = 'shared@example.com'`))
}

func TestAPI_NeedsASessionAndACompany(t *testing.T) {
	w := newAPIWorld(t)
	require.Equal(t, http.StatusUnauthorized, w.env.Anon().Do(http.MethodGet, "/api/v1/contacts/"+uuid.NewString(), "").Code)
	require.Equal(t, http.StatusNotFound, w.agent.Do(http.MethodGet, "/api/v1/contacts/"+uuid.NewString(), "").Code)
	// A path that is not an id is a client error, not a server error.
	require.Less(t, w.agent.Do(http.MethodGet, "/api/v1/contacts/not-a-uuid", "").Code, http.StatusInternalServerError)
}

func inParallel(n int, fn func(i int) int) []int {
	out := make([]int, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			out[i] = fn(i)
		}()
	}
	close(start)
	wg.Wait()
	return out
}

func countOf(codes []int, want int) int {
	n := 0
	for _, c := range codes {
		if c == want {
			n++
		}
	}
	return n
}
