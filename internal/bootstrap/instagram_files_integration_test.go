//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/meta/metatest"
	"github.com/Olmedo1996/omni/internal/modules/channels/samplefiles"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// Spec 0074 §11: a file to an Instagram customer goes by a shared link that Meta downloads
// while omni sends; the link serves only that file, and a forged or altered one serves
// nothing. A type Instagram does not take is refused before sending.
func TestMeta_InstagramFilesByLink(t *testing.T) {
	_, bucket := withBucket(t)
	w := newMeta(t, bucket)
	var mu sync.Mutex
	var links []string
	w.fake.Fetch = func(ctx context.Context, link string) (int, string, error) {
		mu.Lock()
		links = append(links, link)
		mu.Unlock()
		// Meta reaches omni at its public address; here that is the test server.
		return metatest.Fetch(ctx, w.omni.URL+strings.TrimPrefix(link, testkit.Origin))
	}
	ig := w.create("instagram", igAcct)
	require.Equal(t, http.StatusOK, w.post(ig, metatest.Inbound(igAcct, metatest.Message{From: "666000333", MID: "m_ig_f1", Text: "¿Me pasas el catálogo?"}), fbSecret))
	w.settle()
	conv := w.conversation("666000333")

	doc, _ := samplefiles.For(samplefiles.Document)
	uploads := "/api/v1/conversations/" + conv + "/uploads"
	up := testkit.Decode[uploaded](t, w.admin.Upload(uploads, "file", "catalogo.pdf", doc.Body), http.StatusCreated)
	msg := testkit.Decode[sentWithFiles](t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages",
		`{"kind":"message","body":"Aquí está","client_message_id":"ig-f-1","attachment_ids":["`+up.ID+`"]}`), http.StatusCreated)
	waitFor(t, "sent", func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND delivery_status = 'sent'`, msg.ID) == 1
	})
	sent := w.fake.Sent()
	require.Len(t, sent, 2, "the file, then the text")
	require.Equal(t, "file", sent[0].Attachment)
	require.Equal(t, len(doc.Body), sent[0].Size)
	require.Equal(t, "application/pdf", sent[0].ContentType)
	require.Equal(t, "Aquí está", sent[1].Text)
	mu.Lock()
	defer mu.Unlock()
	require.Len(t, links, 1)
	require.True(t, strings.HasPrefix(links[0], testkit.Origin+"/api/public/v1/files/"), links[0])
	require.NotContains(t, links[0], up.ID, "the link does not show the file's id")

	// The link is public: no session, only that file. An altered token serves nothing.
	path := strings.TrimPrefix(links[0], testkit.Origin)
	anon := w.e.Anon()
	rec := anon.Do(http.MethodGet, path, "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, doc.Body, rec.Body.Bytes())
	require.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"))
	tok, _ := url.PathUnescape(strings.TrimPrefix(path, "/api/public/v1/files/"))
	altered := tok[:len(tok)-2] + "AA"
	if altered == tok {
		altered = tok[:len(tok)-2] + "BB"
	}
	require.Equal(t, http.StatusNotFound, anon.Do(http.MethodGet, "/api/public/v1/files/"+altered, "").Code)
	require.Equal(t, http.StatusNotFound, anon.Do(http.MethodGet, "/api/public/v1/files/nope", "").Code)

	// A type Instagram does not take (a GIF) is refused when sending, before anything reaches Meta.
	gif := []byte("GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xff\xff\xff!\xf9\x04\x01\x00\x00\x00\x00,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;")
	anim := testkit.Decode[uploaded](t, w.admin.Upload(uploads, "file", "saludo.gif", gif), http.StatusCreated)
	rec = w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages",
		`{"kind":"message","body":"","client_message_id":"ig-f-2","attachment_ids":["`+anim.ID+`"]}`)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "attachment_not_supported")
	require.Len(t, w.fake.Sent(), 2)
}
