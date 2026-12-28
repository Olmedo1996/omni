//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type mergeContact struct {
	ID           string  `json:"id"`
	Name         *string `json:"name"`
	Email        *string `json:"email"`
	Phone        *string `json:"phone"`
	Version      int     `json:"version"`
	Deleted      bool    `json:"deleted"`
	Blocked      bool    `json:"blocked"`
	MergedIntoID *string `json:"merged_into_id"`
	Identities   []struct {
		ExternalID string `json:"external_id"`
	} `json:"identities"`
}

type mergeEnv struct {
	t       *testing.T
	e       *testkit.Env
	tenant  uuid.UUID
	admin   *testkit.Client
	agent   *testkit.Client
	deliver func(evs ...channels.InboundEvent)
	seq     int
}

func newMergeEnv(t *testing.T) *mergeEnv {
	t.Helper()
	e := testkit.New(t)
	e.WithWorker()
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	agent := e.Login(mustUser(e, "agent@example.com", tenant, "agent"))
	admin.Activate(tenant)
	agent.Activate(tenant)
	path := connectSimulator(t, admin, "sim-merge")
	srv := httptest.NewServer(e.Handler)
	t.Cleanup(srv.Close)
	send := &simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}
	w := &mergeEnv{t: t, e: e, tenant: tenant, admin: admin, agent: agent}
	w.deliver = func(evs ...channels.InboundEvent) {
		t.Helper()
		_, err := send.Send(context.Background(), evs, simulator.Plan{Duplicates: 1, Parallel: 4})
		require.NoError(t, err)
		waitFor(t, "receipts processed", func() bool {
			return e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND status = 'pending'`, tenant) == 0
		})
	}
	return w
}

// message delivers one message of the external contact ref and returns its contact id.
func (w *mergeEnv) message(ref string) string {
	w.t.Helper()
	w.seq++
	n := strconv.Itoa(w.seq)
	w.deliver(simulator.Message("ev-"+n, ref, "m-"+n, "hola", time.Now().UTC().Truncate(time.Second)))
	var id string
	require.NoError(w.t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT contact_id::text FROM contact_identities WHERE external_id = $1`, ref).Scan(&id))
	require.NotEmpty(w.t, id)
	return id
}

func (w *mergeEnv) get(c *testkit.Client, id string) mergeContact {
	w.t.Helper()
	return testkit.Decode[mergeContact](w.t, c.Do(http.MethodGet, "/api/v1/contacts/"+id, ""), http.StatusOK)
}

func (w *mergeEnv) merge(c *testkit.Client, kept, other mergeContact, picks string) *httptest.ResponseRecorder {
	return c.Do(http.MethodPost, "/api/v1/contacts/"+kept.ID+"/merge",
		`{"other_id":"`+other.ID+`","kept_version":`+strconv.Itoa(kept.Version)+`,"other_version":`+strconv.Itoa(other.Version)+`,"picks":`+picks+`}`)
}

func (w *mergeEnv) resolveAll(contact string) {
	w.e.Exec(`UPDATE conversations SET status = 'resolved', resolved_at = now() WHERE contact_id = $1 AND status <> 'resolved'`, contact)
}

const keptPicks = `{"name":"kept","email":"kept","phone":"kept"}`

// Spec 0037 end to end: preview, the open-conversation conflict, picks, what moves, the
// merged contact's page, a message after the merge, undo and its window.
func TestContactMerge_MergeAndUndo(t *testing.T) {
	w := newMergeEnv(t)
	anaID, bobID := w.message("ana"), w.message("bob")
	require.NotEqual(t, anaID, bobID)
	w.e.Exec(`UPDATE contacts SET name = 'Ana', email = 'ana@example.com' WHERE id = $1`, anaID)
	w.e.Exec(`UPDATE contacts SET name = 'Ana Pérez', phone = '+34600123456' WHERE id = $1`, bobID)
	w.e.Exec(`INSERT INTO contact_notes (id, tenant_id, contact_id, author_user_id, body)
		SELECT gen_random_uuid(), tenant_id, id, $2, 'nota' FROM contacts WHERE id = $1`, bobID, w.admin.UserID)
	// Spec 0064: what the AI remembers moves with the merge and comes back with the undo.
	w.e.Exec(`INSERT INTO contact_memories (id, tenant_id, contact_id, text, source)
		SELECT gen_random_uuid(), tenant_id, id, 'Usa el plan Pro', 'ai' FROM contacts WHERE id = $1`, bobID)
	ana, bob := w.get(w.admin, anaID), w.get(w.admin, bobID)

	// Agents cannot merge or preview.
	require.Equal(t, "forbidden", testkit.Code(t, w.agent.Do(http.MethodGet, "/api/v1/contacts/"+ana.ID+"/merge-preview?other="+bob.ID, ""), http.StatusForbidden))
	require.Equal(t, "forbidden", testkit.Code(t, w.merge(w.agent, ana, bob, keptPicks), http.StatusForbidden))
	require.Equal(t, "same_contact", testkit.Code(t, w.merge(w.admin, ana, ana, keptPicks), http.StatusUnprocessableEntity))

	// Both have an open conversation in the same inbox: the preview names it, merging is refused.
	type preview struct {
		Picks           map[string]string `json:"picks"`
		ConflictInboxes []struct {
			Name string `json:"name"`
		} `json:"conflict_inboxes"`
		Kept struct {
			Notes int `json:"notes"`
		} `json:"kept"`
		Other struct {
			Notes, Conversations int
		} `json:"other"`
	}
	p := testkit.Decode[preview](t, w.admin.Do(http.MethodGet, "/api/v1/contacts/"+ana.ID+"/merge-preview?other="+bob.ID, ""), http.StatusOK)
	require.Len(t, p.ConflictInboxes, 1)
	require.Equal(t, "sim-merge", p.ConflictInboxes[0].Name)
	require.Equal(t, map[string]string{"name": "kept", "email": "kept", "phone": "other"}, p.Picks, "the kept value, or the other's when empty")
	require.Equal(t, 1, p.Other.Notes)
	require.Equal(t, "merge_open_conversation", testkit.Code(t, w.merge(w.admin, ana, bob, keptPicks), http.StatusConflict))

	w.resolveAll(bob.ID)
	require.Equal(t, "version_conflict", testkit.Code(t, w.merge(w.admin, mergeContact{ID: ana.ID, Version: 99}, bob, keptPicks), http.StatusConflict))
	rec := w.merge(w.admin, ana, bob, `{"name":"other","email":"kept","phone":"other"}`)
	kept := testkit.Decode[mergeContact](t, rec, http.StatusOK)
	require.Equal(t, `"`+strconv.Itoa(kept.Version)+`"`, rec.Header().Get("ETag"))
	require.Equal(t, "Ana Pérez", *kept.Name)
	require.Equal(t, "ana@example.com", *kept.Email)
	require.Equal(t, "+34600123456", *kept.Phone)
	require.Len(t, kept.Identities, 2)
	require.Equal(t, 2, w.e.Count(`SELECT count(*) FROM conversations WHERE contact_id = $1`, ana.ID))
	require.Zero(t, w.e.Count(`SELECT count(*) FROM conversations WHERE contact_id = $1`, bob.ID))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM contact_notes WHERE contact_id = $1`, ana.ID))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM contact_memories WHERE contact_id = $1`, ana.ID))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM contact_events WHERE contact_id = $1 AND kind = 'merged'`, ana.ID))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM contact_events WHERE contact_id = $1 AND kind = 'merged'`, bob.ID))

	// The merged contact is deleted, without email or phone, and even an agent sees where it went.
	gone := w.get(w.agent, bob.ID)
	require.True(t, gone.Deleted)
	require.Equal(t, ana.ID, *gone.MergedIntoID)
	require.Nil(t, gone.Phone)
	require.Equal(t, "contact_merged", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/contacts/"+bob.ID+"/restore", ""), http.StatusConflict))
	list := testkit.Decode[struct {
		Items []mergeContact `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/contacts?deleted=true", ""), http.StatusOK)
	for _, c := range list.Items {
		require.NotEqual(t, bob.ID, c.ID, "a merged contact is not listed")
	}

	// Repeating the same merge returns the kept contact; nothing more happens.
	require.Equal(t, http.StatusOK, w.merge(w.admin, ana, bob, keptPicks).Code)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM contact_merges WHERE kept_id = $1`, ana.ID))

	// A message of the duplicate's identity now lands on the kept contact.
	require.Equal(t, ana.ID, w.message("bob"))

	// History names the other contact; the merge can be undone.
	type history struct {
		Items []struct {
			Kind         string `json:"kind"`
			MergeID      string `json:"merge_id"`
			OtherContact *struct {
				ID   string  `json:"id"`
				Name *string `json:"name"`
			} `json:"other_contact"`
		} `json:"items"`
	}
	h := testkit.Decode[history](t, w.agent.Do(http.MethodGet, "/api/v1/contacts/"+ana.ID+"/history", ""), http.StatusOK)
	require.Equal(t, "merged", h.Items[0].Kind)
	require.Equal(t, bob.ID, h.Items[0].OtherContact.ID)
	merges := testkit.Decode[struct {
		Items []struct {
			ID       string `json:"id"`
			MergedID string `json:"merged_id"`
		} `json:"items"`
	}](t, w.agent.Do(http.MethodGet, "/api/v1/contacts/"+ana.ID+"/merges", ""), http.StatusOK)
	require.Len(t, merges.Items, 1)
	require.Equal(t, h.Items[0].MergeID, merges.Items[0].ID)
	undo := "/api/v1/contacts/" + ana.ID + "/merges/" + merges.Items[0].ID + "/undo"
	require.Equal(t, "forbidden", testkit.Code(t, w.agent.Do(http.MethodPost, undo, ""), http.StatusForbidden))

	type undone struct {
		Kept, Restored mergeContact
		ClearedFields  []string `json:"cleared_fields"`
	}
	u := testkit.Decode[undone](t, w.admin.Do(http.MethodPost, undo, ""), http.StatusOK)
	require.False(t, u.Restored.Deleted)
	require.Nil(t, u.Restored.MergedIntoID)
	require.Equal(t, "+34600123456", *u.Restored.Phone)
	require.Equal(t, "Ana Pérez", *u.Restored.Name)
	require.Equal(t, "Ana", *u.Kept.Name, "the kept contact gets its values back")
	require.Nil(t, u.Kept.Phone)
	require.Empty(t, u.ClearedFields)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM contact_identities WHERE contact_id = $1`, bob.ID))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE contact_id = $1`, bob.ID), "its own conversation goes back")
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM contact_notes WHERE contact_id = $1`, bob.ID))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM contact_memories WHERE contact_id = $1`, bob.ID))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM contact_events WHERE contact_id = $1 AND kind = 'unmerged'`, ana.ID))
	require.Equal(t, "merge_not_undoable", testkit.Code(t, w.admin.Do(http.MethodPost, undo, ""), http.StatusConflict))
}

// After undo, a field another contact took meanwhile comes back empty and is named.
func TestContactMerge_UndoClearsTakenFieldsAndWindow(t *testing.T) {
	w := newMergeEnv(t)
	anaID, bobID := w.message("ana"), w.message("bob")
	w.resolveAll(anaID)
	w.resolveAll(bobID)
	w.e.Exec(`UPDATE contacts SET phone = '+34600123456' WHERE id = $1`, bobID)
	ana, bob := w.get(w.admin, anaID), w.get(w.admin, bobID)
	kept := testkit.Decode[mergeContact](t, w.merge(w.admin, ana, bob, keptPicks), http.StatusOK)
	require.Nil(t, kept.Phone, "picks kept: the empty value stays empty")

	// Another contact takes the phone while bob is merged.
	carla := testkit.Decode[mergeContact](t, w.admin.Do(http.MethodPost, "/api/v1/contacts", `{"name":"Carla","phone":"+34600123456"}`), http.StatusCreated)
	require.NotEmpty(t, carla.ID)
	var mergeID string
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT id::text FROM contact_merges WHERE kept_id = $1`, ana.ID).Scan(&mergeID))
	u := testkit.Decode[struct {
		Restored      mergeContact
		ClearedFields []string `json:"cleared_fields"`
	}](t, w.admin.Do(http.MethodPost, "/api/v1/contacts/"+ana.ID+"/merges/"+mergeID+"/undo", ""), http.StatusOK)
	require.Nil(t, u.Restored.Phone)
	require.Equal(t, []string{"phone"}, u.ClearedFields)

	// Merge again and move the merge out of the 7-day window: no undo, not listed.
	ana, bob = w.get(w.admin, anaID), w.get(w.admin, bobID)
	require.Equal(t, http.StatusOK, w.merge(w.admin, ana, bob, keptPicks).Code)
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT id::text FROM contact_merges WHERE kept_id = $1 AND undone_at IS NULL`, ana.ID).Scan(&mergeID))
	w.e.Exec(`UPDATE contact_merges SET created_at = now() - interval '8 days' WHERE id = $1`, mergeID)
	require.Equal(t, "merge_not_undoable", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/contacts/"+ana.ID+"/merges/"+mergeID+"/undo", ""), http.StatusConflict))
	require.Contains(t, w.admin.Do(http.MethodGet, "/api/v1/contacts/"+ana.ID+"/merges", "").Body.String(), `"items":[]`)
}

// A blocked contact on either side leaves the kept one blocked.
func TestContactMerge_BlockedSideBlocksTheKeptContact(t *testing.T) {
	w := newMergeEnv(t)
	anaID, bobID := w.message("ana"), w.message("bob")
	w.resolveAll(anaID)
	w.resolveAll(bobID)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, "/api/v1/contacts/"+bobID+"/block", `{"reason":"spam"}`).Code)
	kept := testkit.Decode[mergeContact](t, w.merge(w.admin, w.get(w.admin, anaID), w.get(w.admin, bobID), keptPicks), http.StatusOK)
	require.True(t, kept.Blocked)
}

// Crossed merges at once: exactly one wins. Two undos at once: exactly one works.
func TestContactMerge_Concurrency(t *testing.T) {
	w := newMergeEnv(t)
	anaID, bobID := w.message("ana"), w.message("bob")
	w.resolveAll(anaID)
	w.resolveAll(bobID)
	ana, bob := w.get(w.admin, anaID), w.get(w.admin, bobID)

	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i, pair := range [][2]mergeContact{{ana, bob}, {bob, ana}} {
		wg.Add(1)
		go func(i int, kept, other mergeContact) {
			defer wg.Done()
			c := *w.admin
			codes[i] = w.merge(&c, kept, other, keptPicks).Code
		}(i, pair[0], pair[1])
	}
	wg.Wait()
	require.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, codes)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM contact_merges`))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM contacts WHERE merged_into_id IS NOT NULL`))

	var keptID, mergeID string
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT kept_id::text, id::text FROM contact_merges`).Scan(&keptID, &mergeID))
	undo := "/api/v1/contacts/" + keptID + "/merges/" + mergeID + "/undo"
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c := *w.admin
			codes[i] = c.Do(http.MethodPost, undo, "").Code
		}(i)
	}
	wg.Wait()
	require.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, codes)
	require.Zero(t, w.e.Count(`SELECT count(*) FROM contacts WHERE merged_into_id IS NOT NULL`))
}

// Messages of the duplicate arriving while it is merged never land on the merged contact.
func TestContactMerge_MessagesDuringTheMerge(t *testing.T) {
	w := newMergeEnv(t)
	anaID, bobID := w.message("ana"), w.message("bob")
	w.resolveAll(anaID)
	w.resolveAll(bobID)
	ana, bob := w.get(w.admin, anaID), w.get(w.admin, bobID)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		c := *w.admin
		require.Equal(t, http.StatusOK, w.merge(&c, ana, bob, keptPicks).Code)
	}()
	evs := make([]channels.InboundEvent, 0, 10)
	for i := range 10 {
		n := "during-" + strconv.Itoa(i)
		evs = append(evs, simulator.Message(n, "bob", n, "hola", time.Now().UTC()))
	}
	w.deliver(evs...)
	wg.Wait()
	waitFor(t, "receipts processed", func() bool {
		return w.e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND status = 'pending'`, w.tenant) == 0
	})
	require.Zero(t, w.e.Count(`SELECT count(*) FROM contact_identities WHERE contact_id = $1`, bob.ID))
	require.Zero(t, w.e.Count(`SELECT count(*) FROM conversations WHERE contact_id = $1`, bob.ID))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM contacts WHERE id = $1 AND merged_into_id IS NOT NULL AND deleted_at IS NOT NULL`, bob.ID))
}
