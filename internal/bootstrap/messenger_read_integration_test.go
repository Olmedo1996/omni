//go:build integration

package bootstrap_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/meta/metatest"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// Spec 0081 §11: Messenger reports reads up to a time; the replies sent before it read as
// read, the later ones stay, another contact's report touches nothing and an old report
// changes nothing.
func TestMeta_MessengerReadUpTo(t *testing.T) {
	w := newMeta(t)
	w.fake.AddPerson(metatest.Person{ID: "555000111", FirstName: "Ana", LastName: "Ruiz"})
	w.fake.AddPerson(metatest.Person{ID: "666000222", FirstName: "Luis", LastName: "Paz"})
	fb := w.create("messenger", fbPage)
	require.Equal(t, http.StatusOK, w.post(fb, metatest.Inbound(fbPage, metatest.Message{From: "555000111", MID: "m_r1", Text: "hola"}), fbSecret))
	require.Equal(t, http.StatusOK, w.post(fb, metatest.Inbound(fbPage, metatest.Message{From: "666000222", MID: "m_r2", Text: "buenas"}), fbSecret))
	w.settle()
	conv, other := w.conversation("555000111"), w.conversation("666000222")

	send := func(c, cid, text string) string {
		m := testkit.Decode[msgBody](t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+c+"/messages", sendBody(cid, text)), http.StatusCreated)
		waitFor(t, "sent "+cid, func() bool {
			return w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND delivery_status = 'sent'`, m.ID) == 1
		})
		return m.ID
	}
	first := send(conv, "r-1", "Primera")
	theirs := send(other, "r-2", "Para Luis")
	mark := time.Now().Add(-time.Minute) // in the past: omni never marks past its own clock
	w.e.Exec(`UPDATE messages SET created_at = $2 WHERE id = $1`, first, mark.Add(-time.Second))
	w.e.Exec(`UPDATE messages SET created_at = $2 WHERE id = $1`, theirs, mark.Add(-time.Second))
	second := send(conv, "r-3", "Segunda")
	w.e.Exec(`UPDATE messages SET created_at = $2 WHERE id = $1`, second, mark.Add(time.Second))

	state := func(id string) string {
		var s string
		require.NoError(t, w.e.DB.Pool.QueryRow(t.Context(), `SELECT delivery_status FROM messages WHERE id = $1`, id).Scan(&s))
		return s
	}

	require.Equal(t, http.StatusOK, w.post(fb, metatest.ReadUpTo(fbPage, "555000111", mark), fbSecret))
	waitFor(t, "first read", func() bool { return state(first) == "read" })
	w.settle()
	assert.Equal(t, "sent", state(second), "sent after the watermark")
	assert.Equal(t, "sent", state(theirs), "another contact's message")

	// An older report changes nothing; a later one reads the second.
	require.Equal(t, http.StatusOK, w.post(fb, metatest.ReadUpTo(fbPage, "555000111", mark.Add(-time.Hour)), fbSecret))
	w.settle()
	assert.Equal(t, "sent", state(second))
	require.Equal(t, http.StatusOK, w.post(fb, metatest.ReadUpTo(fbPage, "555000111", mark.Add(2*time.Second)), fbSecret))
	waitFor(t, "second read", func() bool { return state(second) == "read" })
	assert.Equal(t, "sent", state(theirs))
}
