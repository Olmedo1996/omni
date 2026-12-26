//go:build integration

package bootstrap_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type reminderBody struct {
	ID            string  `json:"id"`
	UserID        string  `json:"user_id"`
	CreatedBy     *string `json:"created_by"`
	Note          string  `json:"note"`
	Status        string  `json:"status"`
	OnlyIfNoReply bool    `json:"only_if_no_reply"`
	DueAt         string  `json:"due_at"`
}

type snoozedBody struct {
	Status       string  `json:"status"`
	SnoozedUntil *string `json:"snoozed_until"`
	Version      int     `json:"version"`
}

func in(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }

// fireReminders queues the periodic reminders job now, for the world's worker.
func fireReminders(e *testkit.Env) {
	e.Exec(`INSERT INTO river_job (kind, args, max_attempts) VALUES ('notifications.reminders', '{}', 1)`)
}

// Spec 0052: reminders notify their person at their time, do not change the conversation,
// are cancelled by a reply of the customer when asked, and belong to their person and who
// set them.
func TestReminders_EndToEnd(t *testing.T) {
	w := newAutomationWorld(t)
	e, admin, ana := w.e, w.admin, w.ana
	conv := w.write("c1", "hola")
	base := "/api/v1/conversations/" + conv + "/reminders"

	// Validation, and a retry of the browser.
	require.Equal(t, "validation_failed", testkit.Code(t, admin.Do(http.MethodPost, base, `{"due_at":"`+in(time.Minute)+`"}`), http.StatusUnprocessableEntity))
	require.Equal(t, "validation_failed", testkit.Code(t, admin.Do(http.MethodPost, base, `{"due_at":"`+in(400*24*time.Hour)+`"}`), http.StatusUnprocessableEntity))
	body := `{"due_at":"` + in(time.Hour) + `","note":"Llamar por el presupuesto","client_id":"r-1"}`
	mine := testkit.Decode[reminderBody](t, admin.Do(http.MethodPost, base, body), http.StatusCreated)
	again := testkit.Decode[reminderBody](t, admin.Do(http.MethodPost, base, body), http.StatusCreated)
	require.Equal(t, mine.ID, again.ID, "same client_id: the first reminder")
	require.Equal(t, admin.UserID.String(), mine.UserID)
	require.Equal(t, "pending", mine.Status)

	// For ana: refused while she does not see the inbox.
	forAna := `{"due_at":"` + in(time.Hour) + `","user_id":"` + ana.UserID.String() + `"}`
	require.Equal(t, "reminder_person", testkit.Code(t, admin.Do(http.MethodPost, base, forAna), http.StatusUnprocessableEntity))
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox+"/members", `{"user_ids":["`+ana.UserID.String()+`"]}`).Code)
	hers := testkit.Decode[reminderBody](t, admin.Do(http.MethodPost, base, forAna), http.StatusCreated)
	require.Equal(t, ana.UserID.String(), hers.UserID)
	require.Equal(t, admin.UserID.String(), *hers.CreatedBy)

	// Ana sees hers, not the admin's; she cannot touch the admin's.
	list := testkit.Decode[struct{ Items []reminderBody }](t, ana.Do(http.MethodGet, base, ""), http.StatusOK).Items
	require.Len(t, list, 1)
	require.Equal(t, hers.ID, list[0].ID)
	require.Equal(t, http.StatusNotFound, ana.Do(http.MethodDelete, "/api/v1/reminders/"+mine.ID, "").Code)
	require.Equal(t, http.StatusNotFound, ana.Do(http.MethodPatch, "/api/v1/reminders/"+mine.ID, `{"status":"done"}`).Code)

	// "Only if the customer does not reply": the customer writes, so it is cancelled.
	quiet := testkit.Decode[reminderBody](t, admin.Do(http.MethodPost, base, `{"due_at":"`+in(time.Hour)+`","only_if_no_reply":true}`), http.StatusCreated)
	w.write("c1", "¿me pasás el precio?")

	// Their time comes.
	e.Exec(`UPDATE reminders SET due_at = now() - interval '1 second' WHERE tenant_id = $1 AND status = 'pending'`, w.tenant)
	fireReminders(e)
	waitFor(t, "reminders fired", func() bool {
		return e.Count(`SELECT count(*) FROM reminders WHERE tenant_id = $1 AND status = 'pending'`, w.tenant) == 0
	})
	require.Equal(t, 1, e.Count(`SELECT count(*) FROM reminders WHERE id = $1 AND status = 'cancelled' AND notified_at IS NULL`, quiet.ID))
	require.Equal(t, 1, e.Count(`SELECT count(*) FROM reminders WHERE id = $1 AND status = 'due' AND notified_at IS NOT NULL`, mine.ID))
	waitFor(t, "the admin's notice", func() bool {
		for _, n := range notices(t, admin, "") {
			if n.Reason == "reminder" && n.ConversationID == conv {
				return true
			}
		}
		return false
	})
	waitFor(t, "ana's notice", func() bool {
		ns := notices(t, ana, "")
		return len(ns) == 1 && ns[0].Reason == "reminder"
	})
	require.Equal(t, 1, e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND status = 'open'`, conv), "the conversation did not change")
	require.Zero(t, e.Count(`SELECT count(*) FROM notifications WHERE reason = 'reminder' AND user_id = $1 AND conversation_id <> $2`, admin.UserID, conv))

	// My reminders, done, and moved again.
	due := testkit.Decode[struct {
		Items []struct {
			Reminder     reminderBody `json:"reminder"`
			Conversation struct {
				Number int64 `json:"number"`
			} `json:"conversation"`
		}
	}](t, admin.Do(http.MethodGet, "/api/v1/reminders?status=due", ""), http.StatusOK).Items
	require.Len(t, due, 1)
	require.Equal(t, mine.ID, due[0].Reminder.ID)
	require.Positive(t, due[0].Conversation.Number)
	done := testkit.Decode[reminderBody](t, admin.Do(http.MethodPatch, "/api/v1/reminders/"+mine.ID, `{"status":"done"}`), http.StatusOK)
	require.Equal(t, "done", done.Status)
	require.Len(t, testkit.Decode[struct{ Items []any }](t, admin.Do(http.MethodGet, "/api/v1/reminders?status=done", ""), http.StatusOK).Items, 1)
	moved := testkit.Decode[reminderBody](t, admin.Do(http.MethodPatch, "/api/v1/reminders/"+mine.ID, `{"due_at":"`+in(2*time.Hour)+`","note":"  Otra vez  "}`), http.StatusOK)
	require.Equal(t, "pending", moved.Status)
	require.Equal(t, "Otra vez", moved.Note)
	require.Equal(t, http.StatusNoContent, admin.Do(http.MethodDelete, "/api/v1/reminders/"+mine.ID, "").Code)
	require.Equal(t, http.StatusNotFound, admin.Do(http.MethodDelete, "/api/v1/reminders/"+mine.ID, "").Code)

	// The reminder goes with its conversation.
	other := w.write("c2", "otra")
	testkit.Decode[reminderBody](t, admin.Do(http.MethodPost, "/api/v1/conversations/"+other+"/reminders", `{"due_at":"`+in(time.Hour)+`"}`), http.StatusCreated)
	e.Exec(`DELETE FROM conversations WHERE id = $1`, other)
	require.Zero(t, e.Count(`SELECT count(*) FROM reminders WHERE conversation_id = $1`, other))
}

// Spec 0052 §4: a person snoozes a conversation until a time or until the customer writes,
// and reopens it by hand.
func TestSnooze_ByAPerson(t *testing.T) {
	w := newAutomationWorld(t)
	admin := w.admin
	conv := w.write("c1", "hola")
	path := "/api/v1/conversations/" + conv + "/snooze"

	require.Equal(t, "validation_failed", testkit.Code(t, admin.Do(http.MethodPost, path, `{"until":"`+in(-time.Minute)+`"}`), http.StatusUnprocessableEntity))
	s := testkit.Decode[snoozedBody](t, admin.Do(http.MethodPost, path, `{}`), http.StatusOK)
	require.Equal(t, "snoozed", s.Status)
	require.Nil(t, s.SnoozedUntil)
	again := testkit.Decode[snoozedBody](t, admin.Do(http.MethodPost, path, `{"until":null}`), http.StatusOK)
	require.Equal(t, s.Version, again.Version, "the same snooze changes nothing")
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'snoozed'`, conv))

	// The customer writes: it opens again.
	w.write("c1", "¿sigues ahí?")
	waitFor(t, "opened by the customer", func() bool {
		return w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND status = 'open'`, conv) == 1
	})

	// Until a time, then reopened by hand.
	s = testkit.Decode[snoozedBody](t, admin.Do(http.MethodPost, path, `{"until":"`+in(3*time.Hour)+`"}`), http.StatusOK)
	require.NotNil(t, s.SnoozedUntil)
	admin.Extra = map[string]string{"If-Match": `"` + itoa(s.Version) + `"`}
	open := testkit.Decode[snoozedBody](t, admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/reopen", ""), http.StatusOK)
	admin.Extra = nil
	require.Equal(t, "open", open.Status)
	require.Nil(t, open.SnoozedUntil)

	// A resolved one cannot be snoozed.
	admin.Extra = map[string]string{"If-Match": `"` + itoa(open.Version) + `"`}
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/resolve", "").Code)
	admin.Extra = nil
	require.Equal(t, "conversation_resolved", testkit.Code(t, admin.Do(http.MethodPost, path, `{}`), http.StatusConflict))
}
