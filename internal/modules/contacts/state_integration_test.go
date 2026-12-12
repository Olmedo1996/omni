//go:build integration

package contacts_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type fullContact struct {
	contactJSON
	Blocked     bool    `json:"blocked"`
	BlockReason *string `json:"block_reason"`
	BlockedBy   *struct {
		DisplayName string `json:"display_name"`
	} `json:"blocked_by"`
	Erased bool `json:"erased"`
}

func (w *apiWorld) mk(t *testing.T, body string) fullContact {
	t.Helper()
	return testkit.Decode[fullContact](t, w.create(t, w.agent, body), http.StatusCreated)
}

func (w *apiWorld) events(t *testing.T, id, kind string) int {
	t.Helper()
	return w.env.Count(`SELECT count(*) FROM contact_events WHERE contact_id = $1 AND kind = $2`, id, kind)
}

func TestState_BlockUnblockAndPermissions(t *testing.T) {
	w := newAPIWorld(t)
	c := w.mk(t, `{"name":"Ana","email":"ana@example.com"}`)
	path := "/api/v1/contacts/" + c.ID

	// An agent cannot block (contacts.block is for supervisors and administrators).
	require.Equal(t, "forbidden", testkit.Code(t, w.agent.Do(http.MethodPost, path+"/block", `{}`), http.StatusForbidden))

	rec := w.admin.Do(http.MethodPost, path+"/block", `{"reason":"  spam  "}`)
	blocked := testkit.Decode[fullContact](t, rec, http.StatusOK)
	require.True(t, blocked.Blocked)
	require.Equal(t, "spam", *blocked.BlockReason)
	require.Equal(t, "admin", blocked.BlockedBy.DisplayName)
	require.Equal(t, `"2"`, rec.Header().Get("ETag"))

	// Idempotent: the first block stays, no second event, same version.
	rec = w.admin.Do(http.MethodPost, path+"/block", `{"reason":"another"}`)
	again := testkit.Decode[fullContact](t, rec, http.StatusOK)
	require.Equal(t, "spam", *again.BlockReason)
	require.Equal(t, `"2"`, rec.Header().Get("ETag"))
	require.Equal(t, 1, w.events(t, c.ID, "blocked"))

	// A reason over 500 characters is invalid; the body is optional.
	other := w.mk(t, `{"name":"Beto"}`)
	otherPath := "/api/v1/contacts/" + other.ID
	require.Equal(t, "validation_failed", testkit.Code(t, w.admin.Do(http.MethodPost, otherPath+"/block", `{"reason":"`+strings.Repeat("x", 501)+`"}`), http.StatusUnprocessableEntity))
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, otherPath+"/block", "").Code)

	unblocked := testkit.Decode[fullContact](t, w.admin.Do(http.MethodPost, path+"/unblock", ""), http.StatusOK)
	require.False(t, unblocked.Blocked)
	require.Nil(t, unblocked.BlockReason)
	require.Nil(t, unblocked.BlockedBy)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, path+"/unblock", "").Code)
	require.Equal(t, 1, w.events(t, c.ID, "unblocked"))
}

func TestState_DeleteRestoreAndTheDeletedContact(t *testing.T) {
	w := newAPIWorld(t)
	c := w.mk(t, `{"name":"Ana","email":"ana@example.com"}`)
	path := "/api/v1/contacts/" + c.ID

	// Only administrators delete and restore.
	require.Equal(t, http.StatusForbidden, w.agent.Do(http.MethodDelete, path, "").Code)
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, path, "").Code)
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, path, "").Code, "idempotent")
	require.Equal(t, 1, w.events(t, c.ID, "deleted"))
	require.Equal(t, 1, w.env.Count(`SELECT count(*) FROM contacts WHERE id = $1 AND name = 'Ana' AND email = 'ana@example.com'`, c.ID), "soft delete keeps the data")

	// For an agent a deleted contact does not exist, in every route (block needs the
	// supervisor role in the real world; here the administrator checks the 409 below).
	require.Equal(t, http.StatusNotFound, w.agent.Do(http.MethodGet, path, "").Code)
	// An administrator sees it but cannot edit or block it until it is restored.
	require.Equal(t, "contact_deleted", testkit.Code(t, w.admin.Do(http.MethodPost, path+"/block", `{}`), http.StatusConflict))
	require.Equal(t, "contact_deleted", testkit.Code(t, w.admin.Do(http.MethodPost, path+"/unblock", ""), http.StatusConflict))

	rec := w.admin.Do(http.MethodPost, path+"/restore", "")
	restored := testkit.Decode[fullContact](t, rec, http.StatusOK)
	require.False(t, restored.Deleted)
	require.Equal(t, 1, w.events(t, c.ID, "restored"))
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, path+"/restore", "").Code, "restoring an active contact is a no-op")
	require.Equal(t, 1, w.events(t, c.ID, "restored"))
	require.Equal(t, http.StatusForbidden, w.agent.Do(http.MethodPost, path+"/restore", "").Code)
	require.Equal(t, http.StatusOK, w.agent.Do(http.MethodGet, path, "").Code)
}

func TestState_EraseRemovesThePersonalDataForGood(t *testing.T) {
	w := newAPIWorld(t)
	c := w.mk(t, `{"name":"Ana Pérez","email":"ana@example.com","phone":"+34600123456"}`)
	path := "/api/v1/contacts/" + c.ID
	w.env.Exec(`INSERT INTO contact_notes (id, tenant_id, contact_id, author_user_id, body)
		SELECT gen_random_uuid(), tenant_id, id, created_by, 'private note' FROM contacts WHERE id = $1`, c.ID)
	w.env.Exec(`INSERT INTO channel_connections (id, tenant_id, provider, external_id, status, connected_at, disconnected_at)
		VALUES ('00000000-0000-7000-8000-000000000001', $1, 'dev_fake', 'acct', 'disconnected', now(), now())`, w.tenant)
	w.env.Exec(`INSERT INTO contact_identities (id, tenant_id, contact_id, connection_id, external_id)
		VALUES (gen_random_uuid(), $1, $2, '00000000-0000-7000-8000-000000000001', '34600123456')`, w.tenant, c.ID)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, path+"/block", `{"reason":"x"}`).Code)

	// Only administrators, and only with the confirmation.
	require.Equal(t, http.StatusForbidden, w.agent.Do(http.MethodPost, path+"/erase", `{"confirm":true}`).Code)
	require.Equal(t, "validation_failed", testkit.Code(t, w.admin.Do(http.MethodPost, path+"/erase", `{"confirm":false}`), http.StatusUnprocessableEntity))
	require.Equal(t, http.StatusBadRequest, w.admin.Do(http.MethodPost, path+"/erase", "").Code)

	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodPost, path+"/erase", `{"confirm":true}`).Code)

	got := testkit.Decode[fullContact](t, w.admin.Do(http.MethodGet, path, ""), http.StatusOK)
	require.True(t, got.Erased)
	require.True(t, got.Deleted)
	require.False(t, got.Blocked, "an erased contact has nobody to block")
	require.Nil(t, got.Name)
	require.Nil(t, got.Email)
	require.Nil(t, got.Phone)
	require.Empty(t, got.Identities)
	require.Zero(t, w.env.Count(`SELECT count(*) FROM contact_notes WHERE contact_id = $1`, c.ID))
	require.Zero(t, w.env.Count(`SELECT count(*) FROM contact_identities WHERE contact_id = $1`, c.ID))
	// The id and the history stay; the history never held the data.
	require.Equal(t, 1, w.env.Count(`SELECT count(*) FROM contacts WHERE id = $1`, c.ID))
	require.Equal(t, 1, w.events(t, c.ID, "erased"))
	require.Zero(t, w.env.Count(`SELECT count(*) FROM contacts WHERE name IS NOT NULL OR email IS NOT NULL OR phone IS NOT NULL`))

	// Irreversible: not restorable, not blockable, not editable; erasing again is a no-op.
	require.Equal(t, "contact_erased", testkit.Code(t, w.admin.Do(http.MethodPost, path+"/restore", ""), http.StatusConflict))
	require.Equal(t, "contact_erased", testkit.Code(t, w.admin.Do(http.MethodPost, path+"/block", `{}`), http.StatusUnprocessableEntity))
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodPost, path+"/erase", `{"confirm":true}`).Code)
	require.Equal(t, 1, w.events(t, c.ID, "erased"))
	// An agent never sees it.
	require.Equal(t, http.StatusNotFound, w.agent.Do(http.MethodGet, path, "").Code)

	// The freed email and phone belong to a new contact.
	require.Equal(t, http.StatusCreated, w.create(t, w.agent, `{"email":"ana@example.com","phone":"+34600123456"}`).Code)
}

func TestState_ConcurrentRequestsWriteOneHistoryEntry(t *testing.T) {
	w := newAPIWorld(t)
	c := w.mk(t, `{"name":"Racer"}`)
	path := "/api/v1/contacts/" + c.ID

	codes := inParallel(10, func(int) int { return w.admin.Do(http.MethodPost, path+"/block", `{}`).Code })
	require.Equal(t, 10, countOf(codes, http.StatusOK))
	require.Equal(t, 1, w.events(t, c.ID, "blocked"))

	codes = inParallel(10, func(int) int { return w.admin.Do(http.MethodDelete, path, "").Code })
	require.Equal(t, 10, countOf(codes, http.StatusNoContent))
	require.Equal(t, 1, w.events(t, c.ID, "deleted"))
	require.Equal(t, 3, w.env.Count(`SELECT version FROM contacts WHERE id = $1`, c.ID), "created, blocked, deleted: one version each")
}

func TestState_LogsNeverCarryPersonalData(t *testing.T) {
	w := newAPIWorld(t)
	c := w.mk(t, `{"name":"Zelda Unique","email":"zelda.unique@example.com","phone":"+34699888777"}`)
	path := "/api/v1/contacts/" + c.ID
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, path+"/block", `{"reason":"secretreasonword"}`).Code)
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, path, "").Code)
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodPost, path+"/erase", `{"confirm":true}`).Code)
	// A duplicate and a bad request, which carry the value in their error.
	w.create(t, w.agent, `{"email":"dup.unique@example.com"}`)
	w.create(t, w.agent, `{"email":"dup.unique@example.com"}`)

	logs := w.env.Logs.String()
	require.Contains(t, logs, `"action":"erase"`, "the security log did write")
	for _, secret := range []string{"Zelda", "zelda.unique", "699888777", "secretreasonword", "dup.unique"} {
		require.NotContains(t, logs, secret)
	}
}
