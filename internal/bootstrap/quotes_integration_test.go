//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/telegram/telegramtest"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type quotedMsg struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Body    string `json:"body"`
	ReplyTo *struct {
		Available  bool    `json:"available"`
		MessageID  *string `json:"message_id"`
		SenderType string  `json:"sender_type"`
		Direction  string  `json:"direction"`
		Excerpt    string  `json:"excerpt"`
	} `json:"reply_to"`
}

func quoteBody(kind, clientID, text, replyTo string) string {
	b, _ := json.Marshal(map[string]any{"kind": kind, "body": text, "client_message_id": clientID, "reply_to_message_id": replyTo})
	return string(b)
}

// Spec 0055 part 1 through the whole stack with a fake Telegram: the contact's quote of a
// message omni has and of one it does not, the agent's reply that Telegram shows as a reply,
// a note that quotes a note, and the quotes refused.
func TestQuotes_Telegram(t *testing.T) {
	w := newTelegram(t)
	ana := telegramtest.From{ID: 4200000101, FirstName: "Ana"}

	// Ana writes twice; the second answers the first.
	require.Equal(t, http.StatusOK, w.deliver(w.tg.Message(ana, "¿tienen talle M?", nil), ""))
	w.settle()
	require.Equal(t, http.StatusOK, w.deliver(w.tg.Message(ana, "y en azul", map[string]any{
		"reply_to_message": map[string]any{"message_id": 1}}), ""))
	// And a third answers a message of the chat omni never had.
	require.Equal(t, http.StatusOK, w.deliver(w.tg.Message(ana, "esto también", map[string]any{
		"reply_to_message": map[string]any{"message_id": 999}}), ""))
	w.settle()
	conv := w.conversation("4200000101")

	list := func() []quotedMsg {
		t.Helper()
		return testkit.Decode[struct {
			Items []quotedMsg `json:"items"`
		}](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv+"/messages", ""), http.StatusOK).Items
	}
	byBody := func(items []quotedMsg, body string) quotedMsg {
		t.Helper()
		for _, m := range items {
			if m.Body == body {
				return m
			}
		}
		t.Fatalf("no message %q", body)
		return quotedMsg{}
	}
	items := list()
	first, second, third := byBody(items, "¿tienen talle M?"), byBody(items, "y en azul"), byBody(items, "esto también")
	require.Nil(t, first.ReplyTo)
	require.NotNil(t, second.ReplyTo)
	require.True(t, second.ReplyTo.Available)
	require.Equal(t, first.ID, *second.ReplyTo.MessageID)
	require.Equal(t, "contact", second.ReplyTo.SenderType)
	require.Equal(t, "¿tienen talle M?", second.ReplyTo.Excerpt)
	require.NotNil(t, third.ReplyTo)
	require.False(t, third.ReplyTo.Available, "Telegram's id of a message omni does not have")
	require.Nil(t, third.ReplyTo.MessageID)

	// The agent answers the second message: Telegram gets it as a reply to Ana's message 2.
	reply := testkit.Decode[quotedMsg](t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages",
		quoteBody("message", "q-1", "Sí, hay azul en M", second.ID)), http.StatusCreated)
	w.waitDelivery(reply.ID, "sent")
	sent := w.tg.Sent()
	require.Len(t, sent, 1)
	require.Equal(t, int64(2), sent[0].ReplyTo)
	require.NotNil(t, reply.ReplyTo)
	require.Equal(t, "y en azul", reply.ReplyTo.Excerpt)

	// A note quotes the agent's reply and another note; a message never quotes a note.
	note := testkit.Decode[quotedMsg](t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages",
		quoteBody("note", "q-2", "Ojo con el stock", reply.ID)), http.StatusCreated)
	require.Equal(t, "outgoing", note.ReplyTo.Direction)
	testkit.Decode[quotedMsg](t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages",
		quoteBody("note", "q-3", "Ya lo pedí", note.ID)), http.StatusCreated)
	require.Equal(t, "reply_to_not_found", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages",
		quoteBody("message", "q-4", "Te aviso", note.ID)), http.StatusUnprocessableEntity))

	// A message of another conversation is not found either.
	beto := telegramtest.From{ID: 4200000102, FirstName: "Beto"}
	require.Equal(t, http.StatusOK, w.deliver(w.tg.Message(beto, "hola", nil), ""))
	w.settle()
	other := testkit.Decode[struct {
		Items []quotedMsg `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+w.conversation("4200000102")+"/messages", ""), http.StatusOK).Items
	require.Equal(t, "reply_to_not_found", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages",
		quoteBody("message", "q-5", "Te aviso", other[0].ID)), http.StatusUnprocessableEntity))
	require.Len(t, w.tg.Sent(), 1, "nothing else was sent")

	// Deleting the quoted message leaves the quote as not available.
	_, err := w.e.DB.Pool.Exec(t.Context(), `DELETE FROM messages WHERE id = $1`, first.ID)
	require.NoError(t, err)
	second = byBody(list(), "y en azul")
	require.NotNil(t, second.ReplyTo)
	require.False(t, second.ReplyTo.Available)
}
