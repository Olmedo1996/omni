package meta_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/meta"
	"github.com/Olmedo1996/omni/internal/modules/channels/meta/metatest"
)

func TestParseFacebookComments(t *testing.T) {
	at := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	c := metatest.Comment{ID: page.ID + "_901", PostID: page.ID + "_801", From: "555000111", Name: "Ana Ruiz", Text: "¿Precio?", At: at}
	evs, err := meta.Parse(meta.Messenger, metatest.CommentBody(page, c, "add"))
	require.NoError(t, err)
	require.Len(t, evs, 1)
	ev := evs[0]
	assert.Equal(t, channels.KindMessage, ev.Kind)
	assert.Equal(t, channels.ContentComment, ev.ContentType)
	assert.Equal(t, "555000111", ev.ContactRef)
	assert.Equal(t, "Ana Ruiz", ev.ContactName)
	assert.Equal(t, c.ID, ev.MessageID)
	assert.Equal(t, "¿Precio?", ev.Text)
	assert.True(t, ev.OccurredAt.Equal(at))
	require.NotNil(t, ev.Comment)
	assert.Equal(t, c.PostID, ev.Comment.PostRef)
	assert.Equal(t, "", ev.Comment.ParentRef, "a comment on the post itself has no parent")
	assert.Equal(t, "https://www.facebook.com/"+c.PostID, ev.Comment.PostURL)

	reply := c
	reply.ID, reply.ParentID = page.ID+"_902", c.ID
	evs, err = meta.Parse(meta.Messenger, metatest.CommentBody(page, reply, "add"))
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Equal(t, c.ID, evs[0].Comment.ParentRef)

	evs, err = meta.Parse(meta.Messenger, metatest.CommentBody(page, metatest.Comment{ID: c.ID, PostID: c.PostID, From: c.From, Text: "¿Precio y envío?", At: at.Add(time.Minute)}, "edited"))
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Equal(t, channels.KindEdit, evs[0].Kind)
	assert.Equal(t, c.ID, evs[0].MessageID)
	assert.Equal(t, "¿Precio y envío?", evs[0].Text)

	evs, err = meta.Parse(meta.Messenger, metatest.CommentBody(page, c, "remove"))
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Equal(t, channels.ContentDeleted, evs[0].ContentType)
	assert.Equal(t, c.ID, evs[0].MessageID)

	// The page's own comment (omni's public reply, or one written in Meta's app) is left out.
	own := c
	own.ID, own.From, own.ParentID = page.ID+"_903", page.ID, c.ID
	evs, err = meta.Parse(meta.Messenger, metatest.CommentBody(page, own, "add"))
	require.NoError(t, err)
	assert.Empty(t, evs)

	// Other changes of the feed (a like, a new post) are ignored.
	raw := `{"object":"page","entry":[{"id":"` + page.ID + `","time":1,"changes":[{"field":"feed","value":{"item":"reaction","verb":"add","post_id":"1_2","from":{"id":"3"}}}]}]}`
	evs, err = meta.Parse(meta.Messenger, []byte(raw))
	require.NoError(t, err)
	assert.Empty(t, evs)

	// A link that is not https is not kept.
	raw = strings.Replace(string(metatest.CommentBody(page, c, "add")), "https://www.facebook.com/", "javascript:alert(1)//", 1)
	evs, err = meta.Parse(meta.Messenger, []byte(raw))
	require.NoError(t, err)
	require.Len(t, evs, 1)
	assert.Empty(t, evs[0].Comment.PostURL)
}

func TestParseInstagramComments(t *testing.T) {
	c := metatest.Comment{ID: "17900000000000001", PostID: "18000000000000001", From: "555000222", Name: "luis.paz", Text: "Lo quiero", At: time.Now()}
	evs, err := meta.Parse(meta.Instagram, metatest.CommentBody(ig, c, "add"))
	require.NoError(t, err)
	require.Len(t, evs, 1)
	ev := evs[0]
	assert.Equal(t, channels.ContentComment, ev.ContentType)
	assert.Equal(t, "luis.paz", ev.ContactName)
	assert.Equal(t, c.PostID, ev.Comment.PostRef)
	assert.Empty(t, ev.Comment.PostURL, "Instagram does not send the post link")

	// A feed change on Instagram, or a comments change on Messenger, is not a comment.
	evs, err = meta.Parse(meta.Messenger, []byte(strings.Replace(string(metatest.CommentBody(ig, c, "add")), `"instagram"`, `"page"`, 1)))
	require.NoError(t, err)
	assert.Empty(t, evs)
}

func TestCommentActions(t *testing.T) {
	fake, c := world(t)
	ctx := context.Background()
	fb := meta.Sender{Client: c, Channel: meta.Messenger, AccountID: page.ID, Token: pageToken, Metadata: "omni:abc"}
	comment := page.ID + "_901"
	fake.CommentInbound(page, metatest.Comment{ID: comment, PostID: page.ID + "_801", From: "555000111", DMID: "777000111", Text: "Hola"})

	id, err := fb.ReplyComment(ctx, comment, "Te escribimos por privado")
	require.NoError(t, err)
	assert.NotEmpty(t, id)
	mid, recipient, err := fb.PrivateReply(ctx, comment, "Hola Ana, el precio es 100")
	require.NoError(t, err)
	assert.NotEmpty(t, mid)
	assert.Equal(t, "777000111", recipient, "the private reply answers with the person's id in direct messages")
	_, _, err = fb.PrivateReply(ctx, comment, "otra vez")
	require.Error(t, err, "Meta allows one private reply per comment")
	require.NoError(t, fb.HideComment(ctx, comment, true))

	is := meta.Sender{Client: c, Channel: meta.Instagram, AccountID: ig.ID, Token: igToken}
	_, err = is.ReplyComment(ctx, "17900000000000001", "Gracias")
	require.NoError(t, err)
	require.NoError(t, is.HideComment(ctx, "17900000000000001", false))

	got := fake.CommentActions()
	require.Len(t, got, 5)
	assert.Equal(t, "reply", got[0].Kind)
	assert.Equal(t, comment, got[0].Comment)
	assert.Equal(t, "private", got[1].Kind)
	assert.Equal(t, "hide", got[2].Kind)
	assert.True(t, got[2].Hidden)
	assert.Equal(t, "reply", got[3].Kind)
	assert.False(t, got[4].Hidden)
	sent := fake.Sent()
	require.Len(t, sent, 1)
	assert.Equal(t, "omni:abc", sent[0].Metadata)

	_, err = fb.ReplyComment(ctx, "../me", "x")
	assert.ErrorIs(t, err, meta.ErrBadComment)
	_, err = fb.ReplyComment(ctx, comment, strings.Repeat("a", meta.MaxCommentText+1))
	assert.ErrorIs(t, err, meta.ErrBadText)
}

