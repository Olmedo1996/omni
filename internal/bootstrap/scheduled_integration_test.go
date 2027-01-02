//go:build integration

package bootstrap_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type scheduledDTO struct {
	ID            string  `json:"id"`
	Body          string  `json:"body"`
	Status        string  `json:"status"`
	Reason        *string `json:"reason"`
	MessageID     *string `json:"message_id"`
	Version       int     `json:"version"`
	CancelOnReply bool    `json:"cancel_on_reply"`
}

// schedule schedules a message for later and returns it.
func (w *automationWorld) schedule(c *testkit.Client, conv, body, client string, extra string) scheduledDTO {
	w.e.T.Helper()
	at := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	return testkit.Decode[scheduledDTO](w.e.T, c.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/scheduled-messages",
		`{"body":"`+body+`","send_at":"`+at+`","client_id":"`+client+`"`+extra+`}`), http.StatusCreated)
}

// sendScheduled makes the pending scheduled messages due and runs the job that sends them.
func (w *automationWorld) sendScheduled() {
	w.e.T.Helper()
	w.e.Exec(`UPDATE scheduled_messages SET send_at = now() - interval '1 second' WHERE tenant_id = $1 AND status = 'pending'`, w.tenant)
	w.e.Exec(`INSERT INTO river_job (kind, args, max_attempts) VALUES ('conversations.send_scheduled', '{}', 1)`)
	w.wait("scheduled messages handled", func() bool {
		return w.e.Count(`SELECT count(*) FROM scheduled_messages WHERE tenant_id = $1 AND status = 'pending'`, w.tenant) == 0
	})
}

func (w *automationWorld) scheduledRow(id string) (status, reason string) {
	w.e.T.Helper()
	var r *string
	require.NoError(w.e.T, w.e.DB.Pool.QueryRow(w.e.T.Context(), `SELECT status, reason FROM scheduled_messages WHERE id = $1`, id).Scan(&status, &r))
	if r != nil {
		reason = *r
	}
	return status, reason
}

// Spec 0083: a reply written now goes later as its author, unless the contact wrote first,
// the conversation was resolved or it was cancelled.
func TestScheduled_SendsLaterAsItsAuthor(t *testing.T) {
	w := newAutomationWorld(t)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox+"/members",
		`{"user_ids":["`+w.admin.UserID.String()+`","`+w.ana.UserID.String()+`"]}`).Code)
	conv := w.write("s1", "hola, lo pienso y te aviso")
	url := "/api/v1/conversations/" + conv + "/scheduled-messages"

	// Too soon is refused; a retry with the same client id returns the first one.
	soon := time.Now().Add(10 * time.Second).UTC().Format(time.RFC3339)
	assert.Equal(t, "invalid_schedule", testkit.Code(t, w.admin.Do(http.MethodPost, url,
		`{"body":"x","send_at":"`+soon+`","client_id":"bad"}`), http.StatusUnprocessableEntity))
	first := w.schedule(w.admin, conv, "¿Pudiste pensarlo?", "f1", `,"cancel_on_reply":false`)
	again := testkit.Decode[scheduledDTO](t, w.admin.Do(http.MethodPost, url,
		`{"body":"otro","send_at":"`+time.Now().Add(2*time.Hour).UTC().Format(time.RFC3339)+`","client_id":"f1"}`), http.StatusOK)
	assert.Equal(t, first.ID, again.ID)
	assert.Equal(t, "pending", first.Status)

	// Its author may change it; another agent may neither change nor cancel it.
	later := time.Now().Add(3 * time.Hour).UTC().Format(time.RFC3339)
	changed := testkit.Decode[scheduledDTO](t, w.admin.Do(http.MethodPatch, url+"/"+first.ID,
		`{"body":"¿Pudiste pensarlo, Sofía?","send_at":"`+later+`","cancel_on_reply":false,"version":1}`), http.StatusOK)
	assert.Equal(t, 2, changed.Version)
	assert.Equal(t, "version_conflict", testkit.Code(t, w.admin.Do(http.MethodPatch, url+"/"+first.ID,
		`{"body":"x","send_at":"`+later+`","cancel_on_reply":false,"version":1}`), http.StatusConflict))
	assert.Equal(t, http.StatusForbidden, w.ana.Do(http.MethodDelete, url+"/"+first.ID, "").Code)

	// One that is skipped when the contact writes, and one cancelled.
	skip := w.schedule(w.ana, conv, "¿Seguís ahí?", "f2", "")
	assert.True(t, skip.CancelOnReply, "skipping on a reply is the default")
	gone := w.schedule(w.admin, conv, "no va", "f3", "")
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, url+"/"+gone.ID, "").Code)
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, url+"/"+gone.ID, "").Code, "cancelling again changes nothing")
	list := testkit.Decode[struct{ Items []scheduledDTO }](t, w.ana.Do(http.MethodGet, url, ""), http.StatusOK)
	assert.Len(t, list.Items, 2)

	w.write("s1", "ya lo decidí")
	w.sendScheduled()

	status, _ := w.scheduledRow(first.ID)
	assert.Equal(t, "sent", status)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND direction = 'outgoing'
		AND body = '¿Pudiste pensarlo, Sofía?' AND sender_type = 'user' AND sender_id = $2`, conv, w.admin.UserID), "it goes as its author")
	status, reason := w.scheduledRow(skip.ID)
	assert.Equal(t, "skipped", status)
	assert.Equal(t, "contact_replied", reason)
	assert.Equal(t, 0, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND body = '¿Seguís ahí?'`, conv))
	status, _ = w.scheduledRow(gone.ID)
	assert.Equal(t, "cancelled", status)

	// The list keeps the one skipped, with its reason, until someone takes it off.
	list = testkit.Decode[struct{ Items []scheduledDTO }](t, w.admin.Do(http.MethodGet, url, ""), http.StatusOK)
	require.Len(t, list.Items, 1)
	assert.Equal(t, skip.ID, list.Items[0].ID)
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, url+"/"+skip.ID, "").Code)

	// A conversation resolved meanwhile does not get it.
	late := w.schedule(w.admin, conv, "¿Algo más?", "f4", `,"cancel_on_reply":false`)
	w.e.Exec(`UPDATE conversations SET status = 'resolved', resolved_at = now() WHERE id = $1`, conv)
	w.sendScheduled()
	status, reason = w.scheduledRow(late.ID)
	assert.Equal(t, "skipped", status)
	assert.Equal(t, "conversation_resolved", reason)
	assert.Equal(t, "conversation_resolved", testkit.Code(t, w.admin.Do(http.MethodPost, url,
		`{"body":"x","send_at":"`+later+`","client_id":"f5"}`), http.StatusConflict))
}
