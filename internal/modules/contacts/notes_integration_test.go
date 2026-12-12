//go:build integration

package contacts_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type noteJSON struct {
	ID     string `json:"id"`
	Body   string `json:"body"`
	Author struct {
		DisplayName string `json:"display_name"`
	} `json:"author"`
	EditedAt *string `json:"edited_at"`
}

type notesPage struct {
	Items      []noteJSON `json:"items"`
	NextCursor *string    `json:"next_cursor"`
}

func TestNotes_CreateListEditDelete(t *testing.T) {
	w := newAPIWorld(t)
	c := w.mk(t, `{"name":"Ana"}`)
	notes := "/api/v1/contacts/" + c.ID + "/notes"

	rec := w.agent.Do(http.MethodPost, notes, `{"body":"  first note\nwith a line break  "}`)
	n := testkit.Decode[noteJSON](t, rec, http.StatusCreated)
	require.Equal(t, "first note\nwith a line break", n.Body)
	require.Equal(t, "agent", n.Author.DisplayName)
	require.Nil(t, n.EditedAt)

	// Validation: empty, too long, control characters.
	for _, body := range []string{`{"body":"   "}`, `{"body":"` + strings.Repeat("x", 5001) + `"}`, `{"body":"bad\u0000text"}`} {
		require.Equal(t, "validation_failed", testkit.Code(t, w.agent.Do(http.MethodPost, notes, body), http.StatusUnprocessableEntity), len(body))
	}
	require.Equal(t, http.StatusCreated, w.agent.Do(http.MethodPost, notes, `{"body":"`+strings.Repeat("x", 5000)+`"}`).Code)

	// Newest first.
	list := testkit.Decode[notesPage](t, w.admin.Do(http.MethodGet, notes, ""), http.StatusOK)
	require.Len(t, list.Items, 2)
	require.Equal(t, 5000, len(list.Items[0].Body))

	// Only the author edits; the edit marks edited_at.
	one := notes + "/" + n.ID
	require.Equal(t, "forbidden", testkit.Code(t, w.admin.Do(http.MethodPatch, one, `{"body":"hijacked"}`), http.StatusForbidden))
	edited := testkit.Decode[noteJSON](t, w.agent.Do(http.MethodPatch, one, `{"body":"edited"}`), http.StatusOK)
	require.Equal(t, "edited", edited.Body)
	require.NotNil(t, edited.EditedAt)

	// The author deletes; so does an administrator. The note is really gone.
	other := testkit.Decode[noteJSON](t, w.agent.Do(http.MethodPost, notes, `{"body":"to delete"}`), http.StatusCreated)
	require.Equal(t, http.StatusNoContent, w.agent.Do(http.MethodDelete, one, "").Code)
	require.Equal(t, http.StatusNotFound, w.agent.Do(http.MethodDelete, one, "").Code)
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, notes+"/"+other.ID, "").Code)
	require.Zero(t, w.env.Count(`SELECT count(*) FROM contact_notes WHERE id IN ($1, $2)`, n.ID, other.ID))
	// Another contact's id never reaches a note.
	third := w.mk(t, `{"name":"Beto"}`)
	require.Equal(t, http.StatusNotFound, w.agent.Do(http.MethodPatch, "/api/v1/contacts/"+third.ID+"/notes/"+list.Items[0].ID, `{"body":"x"}`).Code)

	// A person who is not the author but may delete contacts also deletes.
	mine := testkit.Decode[noteJSON](t, w.agent.Do(http.MethodPost, notes, `{"body":"agent's"}`), http.StatusCreated)
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, notes+"/"+mine.ID, "").Code)
}

func TestNotes_PagesAndTheDeletedContact(t *testing.T) {
	w := newAPIWorld(t)
	c := w.mk(t, `{"name":"Ana"}`)
	notes := "/api/v1/contacts/" + c.ID + "/notes"
	for range 55 {
		require.Equal(t, http.StatusCreated, w.agent.Do(http.MethodPost, notes, `{"body":"n"}`).Code)
	}
	first := testkit.Decode[notesPage](t, w.agent.Do(http.MethodGet, notes, ""), http.StatusOK)
	require.Len(t, first.Items, 50)
	require.NotNil(t, first.NextCursor)
	second := testkit.Decode[notesPage](t, w.agent.Do(http.MethodGet, notes+"?cursor="+*first.NextCursor, ""), http.StatusOK)
	require.Len(t, second.Items, 5)
	require.Nil(t, second.NextCursor)
	require.Equal(t, "invalid_cursor", testkit.Code(t, w.agent.Do(http.MethodGet, notes+"?cursor=garbage", ""), http.StatusUnprocessableEntity))

	// Deleted: an agent gets 404 everywhere; an administrator reads and deletes notes but
	// cannot add or edit until it is restored.
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, "/api/v1/contacts/"+c.ID, "").Code)
	require.Equal(t, http.StatusNotFound, w.agent.Do(http.MethodGet, notes, "").Code)
	require.Equal(t, http.StatusNotFound, w.agent.Do(http.MethodPost, notes, `{"body":"x"}`).Code)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodGet, notes, "").Code)
	require.Equal(t, "contact_deleted", testkit.Code(t, w.admin.Do(http.MethodPost, notes, `{"body":"x"}`), http.StatusConflict))
	require.Equal(t, "contact_deleted", testkit.Code(t, w.admin.Do(http.MethodPatch, notes+"/"+first.Items[0].ID, `{"body":"x"}`), http.StatusConflict))
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, notes+"/"+first.Items[0].ID, "").Code)

	// Erased: no notes can be added either (409), and its notes are gone.
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodPost, "/api/v1/contacts/"+c.ID+"/erase", `{"confirm":true}`).Code)
	require.Equal(t, "contact_deleted", testkit.Code(t, w.admin.Do(http.MethodPost, notes, `{"body":"x"}`), http.StatusConflict))
	require.Zero(t, w.env.Count(`SELECT count(*) FROM contact_notes WHERE contact_id = $1`, c.ID))
}

type eventJSON struct {
	Kind   string   `json:"kind"`
	Fields []string `json:"fields"`
	Actor  *struct {
		DisplayName string `json:"display_name"`
	} `json:"actor"`
}

func TestHistory_ListsChangesWithoutValues(t *testing.T) {
	w := newAPIWorld(t)
	c := w.mk(t, `{"name":"Ana","email":"ana@example.com"}`)
	path := "/api/v1/contacts/" + c.ID
	require.Equal(t, http.StatusOK, with(w.agent, `"1"`).Do(http.MethodPatch, path, `{"name":"Ana M","phone":"+34600123456"}`).Code)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, path+"/block", `{"reason":"secret reason"}`).Code)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, path+"/unblock", "").Code)

	rec := w.agent.Do(http.MethodGet, path+"/history", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body)
	var page struct {
		Items []eventJSON `json:"items"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &page))
	var kinds []string
	for _, e := range page.Items {
		kinds = append(kinds, e.Kind)
	}
	require.Equal(t, []string{"unblocked", "blocked", "updated", "created"}, kinds, "newest first")
	require.Equal(t, []string{"name", "phone"}, page.Items[2].Fields)
	require.Equal(t, "admin", page.Items[0].Actor.DisplayName)
	require.NotContains(t, rec.Body.String(), "ana@example.com")
	require.NotContains(t, rec.Body.String(), "secret reason")
	require.Nil(t, page.Items[3].Fields, "fields only for updated")

	// A deleted contact's history is for administrators; the history of an erased one stays.
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, path, "").Code)
	require.Equal(t, http.StatusNotFound, w.agent.Do(http.MethodGet, path+"/history", "").Code)
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodPost, path+"/erase", `{"confirm":true}`).Code)
	rec = w.admin.Do(http.MethodGet, path+"/history", "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"erased"`)
	require.Equal(t, "invalid_cursor", testkit.Code(t, w.admin.Do(http.MethodGet, path+"/history?cursor=bad", ""), http.StatusUnprocessableEntity))
}

// The notes of an erased contact must be gone whatever the order of arrival: a note that is
// being added while the contact is erased either waits and is erased with it, or is refused.
func TestNotes_ConcurrentWithErasingLeavesNoNote(t *testing.T) {
	for range 5 {
		w := newAPIWorld(t)
		c := w.mk(t, `{"name":"Racer"}`)
		path := "/api/v1/contacts/" + c.ID
		codes := inParallel(11, func(i int) int {
			if i == 5 {
				return w.admin.Do(http.MethodPost, path+"/erase", `{"confirm":true}`).Code
			}
			return w.agent.Do(http.MethodPost, path+"/notes", `{"body":"secret note"}`).Code
		})
		require.Equal(t, 1, countOf(codes, http.StatusNoContent), codes)
		require.Zero(t, w.env.Count(`SELECT count(*) FROM contact_notes WHERE contact_id = $1`, c.ID), "no note survives an erase")
	}
}

func TestNotes_CursorsBelongToTheirContact(t *testing.T) {
	w := newAPIWorld(t)
	a := w.mk(t, `{"name":"A"}`)
	b := w.mk(t, `{"name":"B"}`)
	for range 55 {
		require.Equal(t, http.StatusCreated, w.agent.Do(http.MethodPost, "/api/v1/contacts/"+a.ID+"/notes", `{"body":"n"}`).Code)
	}
	page := testkit.Decode[notesPage](t, w.agent.Do(http.MethodGet, "/api/v1/contacts/"+a.ID+"/notes", ""), http.StatusOK)
	require.NotNil(t, page.NextCursor)
	require.Equal(t, "invalid_cursor", testkit.Code(t, w.agent.Do(http.MethodGet, "/api/v1/contacts/"+b.ID+"/notes?cursor="+*page.NextCursor, ""), http.StatusUnprocessableEntity))
}
