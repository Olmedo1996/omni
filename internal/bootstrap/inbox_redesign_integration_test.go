//go:build integration

package bootstrap_test

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type redesignRow struct {
	ID                 string     `json:"id"`
	Unread             bool       `json:"unread"`
	UnreadCount        int        `json:"unread_count"`
	AwaitingReplySince *time.Time `json:"awaiting_reply_since"`
	LastMessagePreview string     `json:"last_message_preview"`
	LastSeq            int64      `json:"last_seq"`
}

// TestInboxRedesign_UnreadWaitingAndFormat covers spec 0039 §5 through the whole stack with a
// fake Meta: the unread count of the person, how long the contact waits, and a reply written
// with format that reaches WhatsApp with WhatsApp's marks and real line breaks.
func TestInboxRedesign_UnreadWaitingAndFormat(t *testing.T) {
	w := newWhatsApp(t)
	now := time.Now().UTC().Truncate(time.Second)
	for i := 1; i <= 3; i++ {
		w.inbound("wamid.R"+strconv.Itoa(i), "5491100000009", "hola "+strconv.Itoa(i), now.Add(time.Duration(i)*time.Second))
	}
	conv := w.conversation("5491100000009")
	row := func() redesignRow {
		t.Helper()
		return testkit.Decode[redesignRow](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv.ID, ""), http.StatusOK)
	}
	r := row()
	require.True(t, r.Unread)
	require.Equal(t, 3, r.UnreadCount)
	require.NotNil(t, r.AwaitingReplySince, "the contact waits")
	waited := *r.AwaitingReplySince

	// A note is no reply: the wait goes on and nothing becomes read.
	require.Equal(t, http.StatusCreated, w.send(conv.ID, `{"kind":"note","body":"**ojo**","format":"markdown","client_message_id":"n-1"}`).Code)
	r = row()
	require.Equal(t, 3, r.UnreadCount)
	require.Equal(t, waited, *r.AwaitingReplySince)

	// A reply with format: stored as Markdown, sent with WhatsApp's marks, the preview without them.
	reply := testkit.Decode[struct {
		ID     string `json:"id"`
		Format string `json:"format"`
		Body   string `json:"body"`
	}](t, w.send(conv.ID, `{"kind":"message","body":"**Hola**\nsegunda línea\n\n- uno\n- dos\n\n[ver](https://ejemplo.com/a)","format":"markdown","client_message_id":"r-1"}`), http.StatusCreated)
	require.Equal(t, "markdown", reply.Format)
	require.Equal(t, "**Hola**\nsegunda línea\n\n- uno\n- dos\n\n[ver](https://ejemplo.com/a)", reply.Body)
	w.waitDelivery(reply.ID, "sent")
	sent := w.meta.Sent()
	require.Len(t, sent, 1)
	require.Equal(t, "*Hola*\nsegunda línea\n\n- uno\n- dos\n\nver (https://ejemplo.com/a)", sent[0].Text)
	r = row()
	require.Nil(t, r.AwaitingReplySince, "a reply of a person ends the wait")
	require.NotContains(t, r.LastMessagePreview, "**")

	// Reading moves the count to zero; a new message of the contact counts one again.
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodPut, "/api/v1/conversations/"+conv.ID+"/read", `{"seq":`+strconv.FormatInt(r.LastSeq, 10)+`}`).Code)
	r = row()
	require.False(t, r.Unread)
	require.Equal(t, 0, r.UnreadCount)
	w.inbound("wamid.R4", "5491100000009", "otra", now.Add(10*time.Second))
	r = row()
	require.Equal(t, 1, r.UnreadCount)
	require.NotNil(t, r.AwaitingReplySince)

	// Plain text stays plain: the marks an old client types go as they are.
	require.Equal(t, http.StatusCreated, w.send(conv.ID, sendBody("r-2", "*literal*")).Code)
	waitFor(t, "plain text sent", func() bool { return len(w.meta.Sent()) == 2 })
	require.Equal(t, "*literal*", w.meta.Sent()[1].Text)

	// A template is always text.
	require.Equal(t, "invalid_message", testkit.Code(t, w.send(conv.ID, `{"kind":"template","format":"markdown","client_message_id":"t-1","template":{"name":"x","language":"es"}}`), http.StatusUnprocessableEntity))
}
