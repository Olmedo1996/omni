//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/meta/metatest"
	"github.com/Olmedo1996/omni/tests/testkit"
)

func commentBody(clientID, text string) string {
	return `{"client_message_id":"` + clientID + `","body":"` + text + `"}`
}

// Spec 0061 §11 through the whole stack with a fake Meta: a comment is dropped while the
// inbox has comments off, comes into the person's conversation once they are on, gets a
// public reply, its one private reply (the second is refused), is hidden, and the person's
// answer by direct message reaches the same contact.
func TestMeta_Comments(t *testing.T) {
	w := newMeta(t)
	ctx := context.Background()
	fb := w.create("messenger", fbPage)
	require.Contains(t, w.fake.Subscribed(fbPage.ID), "feed")
	post := fbPage.ID + "_801"
	first := metatest.Comment{ID: fbPage.ID + "_901", PostID: post, From: "555000111", Name: "Ana Ruiz", Text: "¿Cuánto sale?", DMID: "777000111"}

	// Comments off (the default): nothing is stored, not even the contact.
	off := first
	off.ID = fbPage.ID + "_900"
	require.Equal(t, http.StatusOK, w.post(fb, w.fake.CommentInbound(fbPage, off), fbSecret))
	w.settle()
	require.Equal(t, 0, w.e.Count(`SELECT count(*) FROM contact_identities WHERE tenant_id = $1`, w.tenant))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND outcome = 'comments_off'`, w.tenant))

	type inboxBody struct {
		Version         int  `json:"version"`
		CommentsEnabled bool `json:"comments_enabled"`
	}
	cur := testkit.Decode[inboxBody](t, w.admin.Do(http.MethodGet, "/api/v1/inboxes/"+fb.ID, ""), http.StatusOK)
	require.False(t, cur.CommentsEnabled)
	on := testkit.Decode[inboxBody](t, w.admin.Do(http.MethodPatch, "/api/v1/inboxes/"+fb.ID,
		`{"version":`+strconv.Itoa(cur.Version)+`,"comments_enabled":true}`), http.StatusOK)
	require.True(t, on.CommentsEnabled)

	// The same webhook twice: one message, marked as a comment, without opening the window.
	body := w.fake.CommentInbound(fbPage, first)
	for range 2 {
		require.Equal(t, http.StatusOK, w.post(fb, body, fbSecret))
	}
	w.settle()
	conv := w.conversation("555000111")
	var comment string
	require.NoError(t, w.e.DB.Pool.QueryRow(ctx, `SELECT id::text FROM messages WHERE conversation_id = $1 AND content_type = 'comment'`, conv).Scan(&comment))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM message_comments WHERE message_id = $1 AND post_ref = $2`, comment, post))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM contact_identities WHERE external_id = '555000111' AND last_inbound_at IS NULL`))
	type commentMsg struct {
		ID      string `json:"id"`
		Comment *struct {
			PostRef        string  `json:"post_ref"`
			PostURL        string  `json:"post_url"`
			Hidden         bool    `json:"hidden"`
			PrivateReplyID *string `json:"private_reply_id"`
		} `json:"comment"`
		CommentReply *string `json:"comment_reply"`
	}
	type list struct {
		Items []commentMsg `json:"items"`
	}
	got := testkit.Decode[list](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv+"/messages", ""), http.StatusOK)
	require.Len(t, got.Items, 1)
	require.NotNil(t, got.Items[0].Comment)
	require.Equal(t, "https://www.facebook.com/"+post, got.Items[0].Comment.PostURL)
	// The composer cannot answer: the window of direct messages never opened.
	require.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages", sendBody("c-0", "Hola")).Code)

	// A public reply goes to the comment, once per client id.
	base := "/api/v1/conversations/" + conv + "/messages/" + comment
	pub := testkit.Decode[commentMsg](t, w.admin.Do(http.MethodPost, base+"/public-reply", commentBody("p-1", "Te escribimos por privado")), http.StatusCreated)
	require.Equal(t, "public", *pub.CommentReply)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, base+"/public-reply", commentBody("p-1", "Te escribimos por privado")).Code)
	waitFor(t, "public reply sent", func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND delivery_status = 'sent'`, pub.ID) == 1
	})
	acts := w.fake.CommentActions()
	require.Len(t, acts, 1)
	require.Equal(t, "reply", acts[0].Kind)
	require.Equal(t, first.ID, acts[0].Comment)

	// Two private replies at once: one goes, the other is refused.
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = w.admin.Do(http.MethodPost, base+"/private-reply", commentBody("q-"+strconv.Itoa(i), "Hola Ana, sale 100")).Code
		}()
	}
	wg.Wait()
	require.ElementsMatch(t, []int{http.StatusCreated, http.StatusConflict}, codes)
	waitFor(t, "private reply sent", func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE comment_reply = 'private' AND delivery_status = 'sent'`) == 1
	})
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM message_comments WHERE message_id = $1 AND private_reply_message_id IS NOT NULL`, comment))
	sent := w.fake.Sent()
	require.Len(t, sent, 1)
	require.Equal(t, "777000111", sent[0].To)
	// The private reply's recipient is now the contact's identity in direct messages.
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM contact_identities a JOIN contact_identities b ON a.contact_id = b.contact_id
		WHERE a.external_id = '555000111' AND b.external_id = '777000111'`))

	// Hide, and hiding again calls Meta no more.
	for range 2 {
		h := testkit.Decode[commentMsg](t, w.admin.Do(http.MethodPut, base+"/hidden", `{"hidden":true}`), http.StatusOK)
		require.True(t, h.Comment.Hidden)
	}
	hides := 0
	for _, a := range w.fake.CommentActions() {
		if a.Kind == "hide" {
			hides++
		}
	}
	require.Equal(t, 1, hides)

	// The person answers by direct message: same contact, same conversation, window open.
	require.Equal(t, http.StatusOK, w.post(fb, metatest.Inbound(fbPage, metatest.Message{From: "777000111", MID: "m_dm_1", Text: "Genial, lo quiero"}), fbSecret))
	w.settle()
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND provider_message_id = 'm_dm_1'`, conv))
	reply := testkit.Decode[msgBody](t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages", sendBody("c-1", "Perfecto")), http.StatusCreated)
	waitFor(t, "direct reply sent", func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND delivery_status = 'sent'`, reply.ID) == 1
	})
	require.Equal(t, "777000111", w.fake.Sent()[1].To)

	// The answers check what they answer.
	var dm string
	require.NoError(t, w.e.DB.Pool.QueryRow(ctx, `SELECT id::text FROM messages WHERE provider_message_id = 'm_dm_1'`).Scan(&dm))
	require.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages/"+dm+"/public-reply", commentBody("p-2", "x")).Code)

	// A second comment, 8 days old: no private reply any more.
	second := metatest.Comment{ID: fbPage.ID + "_902", PostID: post, From: "555000111", Name: "Ana Ruiz", Text: "¿Y en azul?"}
	require.Equal(t, http.StatusOK, w.post(fb, w.fake.CommentInbound(fbPage, second), fbSecret))
	w.settle()
	var old string
	require.NoError(t, w.e.DB.Pool.QueryRow(ctx, `SELECT id::text FROM messages WHERE provider_message_id = $1`, second.ID).Scan(&old))
	_, err := w.e.DB.Pool.Exec(ctx, `UPDATE messages SET created_at = now() - interval '8 days' WHERE id = $1`, old)
	require.NoError(t, err)
	require.Equal(t, http.StatusConflict, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages/"+old+"/private-reply", commentBody("q-9", "Hola")).Code)

	// Facebook says the comment changed, then that it was removed.
	edited := second
	edited.Text = "¿Y en rojo?"
	require.Equal(t, http.StatusOK, w.post(fb, metatest.CommentBody(fbPage, edited, "edited"), fbSecret))
	require.Equal(t, http.StatusOK, w.post(fb, metatest.CommentBody(fbPage, second, "remove"), fbSecret))
	w.settle()
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND deleted_at IS NOT NULL`, old))
}
