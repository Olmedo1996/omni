//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/telegram/telegramtest"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type editedMsg struct {
	ID               string  `json:"id"`
	Kind             string  `json:"kind"`
	Body             string  `json:"body"`
	ContentType      string  `json:"content_type"`
	EditVersion      int32   `json:"edit_version"`
	EditedAt         *string `json:"edited_at"`
	DeletedAt        *string `json:"deleted_at"`
	DeletedBy        *string `json:"deleted_by"`
	DeletedByContact bool    `json:"deleted_by_contact"`
}

type versionsBody struct {
	Items []struct {
		Body      string `json:"body"`
		Retracted bool   `json:"retracted"`
	} `json:"items"`
}

func editBody(text string, version int32) string {
	b, _ := json.Marshal(map[string]any{"body": text, "edit_version": version})
	return string(b)
}

// Spec 0055 part 2 through the whole stack with a fake Telegram: the agent edits and deletes
// a sent message at Telegram, a stale or foreign edit is refused, Telegram's refusal changes
// nothing, the contact's own edit keeps the earlier text, and a note is edited and deleted.
func TestEditDelete_Telegram(t *testing.T) {
	w := newTelegram(t)
	ana := telegramtest.From{ID: 4200000201, FirstName: "Ana"}
	require.Equal(t, http.StatusOK, w.deliver(w.tg.Message(ana, "hola", nil), ""))
	w.settle()
	conv := w.conversation("4200000201")
	path := func(id string) string { return "/api/v1/conversations/" + conv + "/messages/" + id }

	sent := w.send(conv, "e-1", "Te lo mando mañna")
	w.waitDelivery(sent.ID, "sent")

	// The agent corrects the typo: Telegram gets the new text, omni keeps the old one.
	edited := testkit.Decode[editedMsg](t, w.admin.Do(http.MethodPatch, path(sent.ID), editBody("Te lo mando mañana", 1)), http.StatusOK)
	require.Equal(t, "Te lo mando mañana", edited.Body)
	require.Equal(t, int32(2), edited.EditVersion)
	require.NotNil(t, edited.EditedAt)
	edits := w.tg.Edits()
	require.Len(t, edits, 1)
	require.Equal(t, "Te lo mando mañana", edits[0].Text)
	versions := testkit.Decode[versionsBody](t, w.admin.Do(http.MethodGet, path(sent.ID)+"/versions", ""), http.StatusOK)
	require.Len(t, versions.Items, 1)
	require.Equal(t, "Te lo mando mañna", versions.Items[0].Body)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM audit_events WHERE action = 'message.edited' AND target_id = $1`, sent.ID))

	// An edit from the version read before is a conflict; the same text again changes nothing.
	require.Equal(t, "version_conflict", testkit.Code(t, w.admin.Do(http.MethodPatch, path(sent.ID), editBody("otra", 1)), http.StatusConflict))
	same := testkit.Decode[editedMsg](t, w.admin.Do(http.MethodPatch, path(sent.ID), editBody("Te lo mando mañana", 2)), http.StatusOK)
	require.Equal(t, int32(2), same.EditVersion)
	require.Len(t, w.tg.Edits(), 1)

	// Another person may not edit it, nor may anyone edit the contact's message.
	bea := w.e.Login(mustUser(w.e, "bea@example.com", w.tenant, "admin"))
	bea.Activate(w.tenant)
	require.Equal(t, "not_author", testkit.Code(t, bea.Do(http.MethodPatch, path(sent.ID), editBody("x", 2)), http.StatusForbidden))
	items := testkit.Decode[struct {
		Items []editedMsg `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv+"/messages", ""), http.StatusOK).Items
	var fromAna editedMsg
	for _, m := range items {
		if m.Body == "hola" {
			fromAna = m
		}
	}
	require.Equal(t, "edit_unsupported", testkit.Code(t, w.admin.Do(http.MethodPatch, path(fromAna.ID), editBody("x", 1)), http.StatusUnprocessableEntity))
	require.Equal(t, "delete_unsupported", testkit.Code(t, w.admin.Do(http.MethodDelete, path(fromAna.ID), ""), http.StatusUnprocessableEntity))

	// Telegram refuses: omni changes nothing and says so.
	w.tg.RefuseChanges(true)
	rec := w.admin.Do(http.MethodPatch, path(sent.ID), editBody("Te lo mando el lunes", 2))
	require.Equal(t, "change_rejected", testkit.Code(t, rec, http.StatusUnprocessableEntity))
	require.Contains(t, rec.Body.String(), "cannot_change")
	w.tg.RefuseChanges(false)

	// Past 48 hours Telegram is not even asked.
	w.e.Exec(`UPDATE messages SET created_at = now() - interval '49 hours' WHERE id = $1`, sent.ID)
	require.Equal(t, "edit_expired", testkit.Code(t, w.admin.Do(http.MethodPatch, path(sent.ID), editBody("tarde", 2)), http.StatusUnprocessableEntity))
	require.Equal(t, "delete_expired", testkit.Code(t, w.admin.Do(http.MethodDelete, path(sent.ID), ""), http.StatusUnprocessableEntity))
	w.e.Exec(`UPDATE messages SET created_at = now() WHERE id = $1`, sent.ID)

	// Another administrator deletes it: gone at Telegram, empty in omni, its earlier texts too.
	require.Equal(t, http.StatusNoContent, bea.Do(http.MethodDelete, path(sent.ID), "").Code)
	require.True(t, w.tg.Deleted(4200000201, edits[0].MessageID))
	require.Equal(t, http.StatusNoContent, bea.Do(http.MethodDelete, path(sent.ID), "").Code, "deleting again changes nothing")
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND body = '' AND content_type = 'deleted' AND deleted_by IS NOT NULL`, sent.ID))
	require.Equal(t, 0, w.e.Count(`SELECT count(*) FROM message_versions WHERE message_id = $1`, sent.ID))
	require.Equal(t, "edit_unsupported", testkit.Code(t, w.admin.Do(http.MethodPatch, path(sent.ID), editBody("x", 2)), http.StatusUnprocessableEntity))

	// Ana edits her message: the new text, the earlier one kept, the same update twice once.
	update := w.tg.EditedUpdate(ana, 1, "hola, ¿hay stock?", time.Now().Add(-time.Minute), time.Now())
	require.Equal(t, http.StatusOK, w.deliver(update, ""))
	require.Equal(t, http.StatusOK, w.deliver(update, ""))
	w.settle()
	waitFor(t, "the contact's edit", func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND body = 'hola, ¿hay stock?' AND edited_at IS NOT NULL`, fromAna.ID) == 1
	})
	versions = testkit.Decode[versionsBody](t, w.admin.Do(http.MethodGet, path(fromAna.ID)+"/versions", ""), http.StatusOK)
	require.Len(t, versions.Items, 1)
	require.Equal(t, "hola", versions.Items[0].Body)

	// A note: its author edits it with no window and deletes it; Telegram hears nothing.
	note := testkit.Decode[editedMsg](t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages",
		`{"kind":"note","body":"Llamar a Ana","client_message_id":"e-n"}`), http.StatusCreated)
	w.e.Exec(`UPDATE messages SET created_at = now() - interval '30 days' WHERE id = $1`, note.ID)
	testkit.Decode[editedMsg](t, w.admin.Do(http.MethodPatch, path(note.ID), editBody("Llamar a Ana el lunes", 1)), http.StatusOK)
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, path(note.ID), "").Code)
	require.Len(t, w.tg.Edits(), 1)
	require.Equal(t, 2, w.e.Count(`SELECT count(*) FROM audit_events WHERE action = 'message.deleted'`))
}
