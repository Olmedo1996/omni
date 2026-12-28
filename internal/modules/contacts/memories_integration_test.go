//go:build integration

package contacts_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

// Spec 0064: what the AI remembers of a contact, as people see and change it.
func TestMemories_PeopleManageThemAndAnErasureForgetsThem(t *testing.T) {
	w := newAPIWorld(t)
	c := w.mk(t, `{"name":"Marta"}`)
	path := "/api/v1/contacts/" + c.ID + "/memories"

	type memory struct {
		ID      string `json:"id"`
		Text    string `json:"text"`
		Source  string `json:"source"`
		Version int    `json:"version"`
	}
	m := testkit.Decode[memory](t, w.agent.Do(http.MethodPost, path, `{"text":"Prefiere WhatsApp"}`), http.StatusCreated)
	require.Equal(t, "person", m.Source)
	list := testkit.Decode[struct{ Items []memory }](t, w.agent.Do(http.MethodGet, path, ""), http.StatusOK)
	require.Len(t, list.Items, 1)
	updated := testkit.Decode[memory](t, w.admin.Do(http.MethodPatch, path+"/"+m.ID, `{"text":"Prefiere correo","version":1}`), http.StatusOK)
	require.Equal(t, 2, updated.Version)
	require.Equal(t, "version_conflict", testkit.Code(t, w.agent.Do(http.MethodPatch, path+"/"+m.ID, `{"text":"x","version":1}`), http.StatusConflict))

	// Another contact's memory is not found through this one.
	other := w.mk(t, `{"name":"Otro"}`)
	require.Equal(t, http.StatusNotFound, w.admin.Do(http.MethodPatch, "/api/v1/contacts/"+other.ID+"/memories/"+m.ID, `{"text":"x","version":2}`).Code)
	require.Equal(t, http.StatusNotFound, w.admin.Do(http.MethodDelete, "/api/v1/contacts/"+other.ID+"/memories/"+m.ID, "").Code)

	// Erasing the contact forgets them, also while people are adding more.
	codes := inParallel(11, func(i int) int {
		if i == 5 {
			return w.admin.Do(http.MethodPost, "/api/v1/contacts/"+c.ID+"/erase", `{"confirm":true}`).Code
		}
		return w.agent.Do(http.MethodPost, path, `{"text":"Tiene un perro"}`).Code
	})
	require.Equal(t, 1, countOf(codes, http.StatusNoContent), codes)
	require.Zero(t, w.env.Count(`SELECT count(*) FROM contact_memories WHERE contact_id = $1`, c.ID), "no memory survives an erase")
}
