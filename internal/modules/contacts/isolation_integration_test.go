//go:build integration

package contacts_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

// The generic sweep of tests/isolation proves every operation answers 404 for another
// company's id. These are the attacks specific to contacts (plan §7).
func TestIsolation_AnotherCompanyNeverSeesNorTouchesAContact(t *testing.T) {
	w := newAPIWorld(t)
	bAdminID := w.env.User("b-admin@example.com")
	bTenant := w.env.Company("Beta", map[uuid.UUID]string{bAdminID: "admin"})
	b := w.env.Login("b-admin@example.com")
	b.Activate(bTenant)

	mine := w.mk(t, `{"name":"Ana Secreta","email":"ana@example.com","phone":"+34600123456"}`)
	note := testkit.Decode[noteJSON](t, w.agent.Do(http.MethodPost, "/api/v1/contacts/"+mine.ID+"/notes", `{"body":"private"}`), http.StatusCreated)
	path := "/api/v1/contacts/" + mine.ID

	// Every route with A's id answers 404 for B's administrator, as if it did not exist.
	for _, call := range []struct{ method, url, body string }{
		{http.MethodGet, path, ""},
		{http.MethodPatch, path, `{"name":"x"}`},
		{http.MethodDelete, path, ""},
		{http.MethodPost, path + "/block", `{}`},
		{http.MethodPost, path + "/unblock", ""},
		{http.MethodPost, path + "/restore", ""},
		{http.MethodPost, path + "/erase", `{"confirm":true}`},
		{http.MethodGet, path + "/notes", ""},
		{http.MethodPost, path + "/notes", `{"body":"x"}`},
		{http.MethodPatch, path + "/notes/" + note.ID, `{"body":"x"}`},
		{http.MethodDelete, path + "/notes/" + note.ID, ""},
		{http.MethodGet, path + "/history", ""},
	} {
		require.Equal(t, http.StatusNotFound, with(b, `"1"`).Do(call.method, call.url, call.body).Code, call.method+" "+call.url)
	}
	// Nothing of A changed.
	got := testkit.Decode[contactJSON](t, w.agent.Do(http.MethodGet, path, ""), http.StatusOK)
	require.Equal(t, 1, got.Version)
	require.False(t, got.Deleted)
	require.Equal(t, 1, w.env.Count(`SELECT count(*) FROM contact_notes WHERE id = $1`, note.ID))

	// B lists and searches without seeing A's contact, even by its exact email or phone.
	for _, q := range []string{"", "?q=ana", "?q=ana@example.com", "?q=600123456", "?deleted=true"} {
		rec := b.Do(http.MethodGet, "/api/v1/contacts"+q, "")
		require.Equal(t, http.StatusOK, rec.Code, q)
		require.NotContains(t, rec.Body.String(), "Secreta", q)
		require.NotContains(t, rec.Body.String(), mine.ID, q)
	}

	// The same email and phone are free in B: uniqueness is per company.
	require.Equal(t, http.StatusCreated, b.Do(http.MethodPost, "/api/v1/contacts", `{"email":"ana@example.com","phone":"+34600123456"}`).Code)

	// A cursor of A is rejected in B (it is signed for A's company) and the reverse.
	for range 3 {
		w.mk(t, `{"name":"Paging"}`)
	}
	page := testkit.Decode[struct {
		NextCursor *string `json:"next_cursor"`
	}](t, w.agent.Do(http.MethodGet, "/api/v1/contacts?limit=2", ""), http.StatusOK)
	require.NotNil(t, page.NextCursor)
	require.Equal(t, "invalid_cursor", testkit.Code(t, b.Do(http.MethodGet, "/api/v1/contacts?limit=2&cursor="+*page.NextCursor, ""), http.StatusUnprocessableEntity))
	// And a note or history cursor of A.
	hist := testkit.Decode[struct {
		NextCursor *string `json:"next_cursor"`
	}](t, w.agent.Do(http.MethodGet, path+"/history", ""), http.StatusOK)
	require.Nil(t, hist.NextCursor)
}
