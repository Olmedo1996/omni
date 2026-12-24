//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/telegram/telegramtest"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp/whatsapptest"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type reactionBody struct {
	Emoji       string  `json:"emoji"`
	Actor       string  `json:"actor"`
	UserID      *string `json:"user_id"`
	Delivery    string  `json:"delivery"`
	FailureCode string  `json:"failure_code"`
}

type reactedMsg struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind"`
	Reactions []reactionBody `json:"reactions"`
}

func reactionsOf(t *testing.T, c *testkit.Client, conv, msg string) []reactionBody {
	t.Helper()
	list := testkit.Decode[struct {
		Items []reactedMsg `json:"items"`
	}](t, c.Do(http.MethodGet, "/api/v1/conversations/"+conv+"/messages", ""), http.StatusOK)
	for _, m := range list.Items {
		if m.ID == msg {
			return m.Reactions
		}
	}
	t.Fatalf("message %s not in the thread", msg)
	return nil
}

func react(c *testkit.Client, conv, msg, emoji string) *httptest.ResponseRecorder {
	return c.Do(http.MethodPut, "/api/v1/conversations/"+conv+"/messages/"+msg+"/reaction", `{"emoji":"`+emoji+`"}`)
}

func (w *waEnv) messageID(providerID string) string {
	w.t.Helper()
	var id string
	require.NoError(w.t, w.e.DB.Pool.QueryRow(context.Background(),
		`SELECT id::text FROM messages WHERE tenant_id = $1 AND provider_message_id = $2`, w.tenant, providerID).Scan(&id))
	return id
}

func (w *waEnv) lastSent() whatsapptest.Sent {
	w.t.Helper()
	sent := w.meta.Sent()
	require.NotEmpty(w.t, sent)
	return sent[len(sent)-1]
}

// Spec 0045 through the whole stack with a fake Meta: the company's reaction is sent,
// changed and removed; the contact's arrives, out of order and removed, without reopening
// or moving the conversation; a failed reaction is shown; notes take the team's own.
func TestReactions_WhatsApp(t *testing.T) {
	w := newWhatsApp(t)
	now := time.Now().UTC().Truncate(time.Second)
	w.inbound("wamid.IN1", "5491100000001", "hola", now)
	ana := w.conversation("5491100000001")
	in := w.messageID("wamid.IN1")

	// The company reacts: stored at once, sent by the worker.
	got := testkit.Decode[struct {
		Reactions []reactionBody `json:"reactions"`
	}](t, react(w.admin, ana.ID, in, "👍"), http.StatusOK).Reactions
	require.Len(t, got, 1)
	require.Equal(t, "business", got[0].Actor)
	require.Equal(t, "pending", got[0].Delivery)
	require.NotNil(t, got[0].UserID)
	waitFor(t, "reaction sent", func() bool {
		return w.e.Count(`SELECT count(*) FROM message_reactions WHERE message_id = $1 AND delivery = 'sent'`, in) == 1
	})
	s := w.lastSent()
	require.Equal(t, "reaction", s.Type)
	require.Equal(t, "wamid.IN1", s.ReactTo)
	require.Equal(t, "👍", s.Emoji)

	// Changed, then removed: Meta gets the last state.
	require.Equal(t, http.StatusOK, react(w.admin, ana.ID, in, "❤️").Code)
	waitFor(t, "changed reaction sent", func() bool { return w.lastSent().Emoji == "❤️" })
	require.Equal(t, http.StatusOK, react(w.admin, ana.ID, in, "").Code)
	waitFor(t, "removal sent", func() bool {
		return w.e.Count(`SELECT count(*) FROM message_reactions WHERE message_id = $1 AND emoji = '' AND delivery = 'sent'`, in) == 1
	})
	require.Equal(t, "", w.lastSent().Emoji)
	require.Empty(t, reactionsOf(t, w.admin, ana.ID, in), "a removed reaction is not shown")

	// Meta refuses a reaction after taking it (131009): the agent sees it failed.
	require.Equal(t, http.StatusOK, react(w.admin, ana.ID, in, "🙏").Code)
	waitFor(t, "reaction sent", func() bool { return w.lastSent().Emoji == "🙏" })
	waitFor(t, "stored as sent", func() bool {
		return w.e.Count(`SELECT count(*) FROM message_reactions WHERE message_id = $1 AND delivery = 'sent'`, in) == 1
	})
	w.post(whatsapptest.Webhook(waNumber, nil, []whatsapptest.Status{{WAMID: w.lastSent().ID, State: "failed", To: "5491100000001", At: time.Now(), FailureCode: 131009}}))
	rs := reactionsOf(t, w.admin, ana.ID, in)
	require.Len(t, rs, 1)
	require.Equal(t, "failed", rs[0].Delivery)
	require.Equal(t, "131009", rs[0].FailureCode)

	// Rules of the company's reaction: one emoji, only on the contact's messages.
	require.Equal(t, "invalid_reaction", testkit.Code(t, react(w.admin, ana.ID, in, "ok"), http.StatusUnprocessableEntity))
	out := testkit.Decode[msgBody](t, w.send(ana.ID, sendBody("r-1", "gracias")), http.StatusCreated)
	w.waitDelivery(out.ID, "sent")
	require.Equal(t, "reaction_unavailable", testkit.Code(t, react(w.admin, ana.ID, out.ID, "👍"), http.StatusUnprocessableEntity))

	// The contact reacts to the agent's message; the conversation keeps its state and order.
	var wamid string
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT provider_message_id FROM messages WHERE id = $1`, out.ID).Scan(&wamid))
	var before time.Time
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT last_activity_at FROM conversations WHERE id = $1`, ana.ID).Scan(&before))
	reaction := func(id, emoji string, at time.Time) []byte {
		return whatsapptest.Webhook(waNumber, []whatsapptest.Inbound{{WAMID: id, From: "5491100000001", Type: "reaction", ReactTo: wamid, Text: emoji, At: at}}, nil)
	}
	w.post(reaction("wamid.R1", "😂", now.Add(time.Minute)))
	rs = reactionsOf(t, w.admin, ana.ID, out.ID)
	require.Len(t, rs, 1)
	require.Equal(t, "contact", rs[0].Actor)
	require.Equal(t, "😂", rs[0].Emoji)
	var after time.Time
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT last_activity_at FROM conversations WHERE id = $1`, ana.ID).Scan(&after))
	require.Equal(t, before, after, "a reaction is not a message: the list order does not change")
	require.Equal(t, 2, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1`, ana.ID), "and no message is stored")

	// An older event arriving late changes nothing; the removal (no emoji) clears it.
	w.post(reaction("wamid.R0", "😢", now))
	require.Equal(t, "😂", reactionsOf(t, w.admin, ana.ID, out.ID)[0].Emoji)
	w.post(reaction("wamid.R2", "", now.Add(2*time.Minute)))
	require.Empty(t, reactionsOf(t, w.admin, ana.ID, out.ID))
	// A reaction to a message omni does not have is dropped.
	w.post(whatsapptest.Webhook(waNumber, []whatsapptest.Inbound{{WAMID: "wamid.R3", From: "5491100000001", Type: "reaction", ReactTo: "wamid.UNKNOWN", Text: "👍", At: now}}, nil))

	// A note takes the team's own reactions, never sent.
	note := testkit.Decode[msgBody](t, w.send(ana.ID, `{"kind":"note","body":"revisar","client_message_id":"n-1"}`), http.StatusCreated)
	sends := len(w.meta.Sent())
	rs = testkit.Decode[struct {
		Reactions []reactionBody `json:"reactions"`
	}](t, react(w.admin, ana.ID, note.ID, "👀"), http.StatusOK).Reactions
	require.Len(t, rs, 1)
	require.Equal(t, "user", rs[0].Actor)
	require.Empty(t, rs[0].Delivery)
	time.Sleep(300 * time.Millisecond)
	require.Len(t, w.meta.Sent(), sends, "a reaction of the team is not sent")

	// With the reply window closed the company cannot react.
	w.inbound("wamid.OLD", "5491100000009", "hola de ayer", now.Add(-25*time.Hour))
	old := w.conversation("5491100000009")
	resp := react(w.admin, old.ID, w.messageID("wamid.OLD"), "👍")
	require.Equal(t, "reaction_unavailable", testkit.Code(t, resp, http.StatusUnprocessableEntity))
	require.Contains(t, resp.Body.String(), "window_closed")
}

// Spec 0045 §6: agents reacting at once leave one company reaction, the last one stored.
func TestReactions_AtOnce(t *testing.T) {
	w := newWhatsApp(t)
	w.inbound("wamid.IN1", "5491100000001", "hola", time.Now().UTC())
	ana := w.conversation("5491100000001")
	in := w.messageID("wamid.IN1")
	var wg sync.WaitGroup
	for _, e := range []string{"👍", "❤️", "🔥", "🎉", "🙏"} {
		wg.Add(1)
		go func(e string) {
			defer wg.Done()
			require.Equal(t, http.StatusOK, react(w.admin, ana.ID, in, e).Code)
		}(e)
	}
	wg.Wait()
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM message_reactions WHERE message_id = $1`, in))
	var stored string
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT emoji FROM message_reactions WHERE message_id = $1`, in).Scan(&stored))
	waitFor(t, "the stored one reaches Meta", func() bool {
		return w.e.Count(`SELECT count(*) FROM message_reactions WHERE message_id = $1 AND delivery = 'sent' AND sent_emoji = emoji`, in) == 1
	})
	require.Equal(t, stored, w.lastSent().Emoji)
}

// Spec 0045 with Telegram: the bot's reaction with setMessageReaction (❤️ without the
// variation selector) and the contact's from a message_reaction update.
func TestReactions_Telegram(t *testing.T) {
	w := newTelegram(t)
	ana := telegramtest.From{ID: 4200000001, FirstName: "Ana"}
	require.Equal(t, http.StatusOK, w.deliver(w.tg.Message(ana, "hola", nil), ""))
	w.settle()
	conv := w.conversation("4200000001")
	var in string
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(),
		`SELECT id::text FROM messages WHERE tenant_id = $1 AND provider_message_id = '4200000001:1'`, w.tenant).Scan(&in))
	rec := react(w.admin, conv, in, "❤️")
	require.Equal(t, http.StatusOK, rec.Code, w.e.Logs.String())
	waitFor(t, "bot reaction", func() bool { return w.tg.Reaction(ana.ID, 1) == "❤" })
	require.Equal(t, http.StatusOK, react(w.admin, conv, in, "").Code)
	waitFor(t, "bot reaction removed", func() bool {
		return w.e.Count(`SELECT count(*) FROM message_reactions WHERE message_id = $1 AND emoji = '' AND delivery = 'sent'`, in) == 1
	})
	require.Empty(t, w.tg.Reaction(ana.ID, 1))

	// An emoji the chat does not take: the agent sees the failure.
	w.tg.RefuseReactions(true)
	require.Equal(t, http.StatusOK, react(w.admin, conv, in, "🎉").Code)
	waitFor(t, "reaction failed", func() bool {
		return w.e.Count(`SELECT count(*) FROM message_reactions WHERE message_id = $1 AND delivery = 'failed' AND failure_code = 'reaction_invalid'`, in) == 1
	})

	require.Equal(t, http.StatusOK, w.deliver(w.tg.ReactionUpdate(ana, 1, "👍", time.Now()), ""))
	w.settle()
	rs := reactionsOf(t, w.admin, conv, in)
	var contact []string
	for _, r := range rs {
		if r.Actor == "contact" {
			contact = append(contact, r.Emoji)
		}
	}
	require.Equal(t, []string{"👍"}, contact)
}
