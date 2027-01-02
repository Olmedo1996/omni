package meta_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/meta"
	"github.com/Olmedo1996/omni/internal/modules/channels/meta/metatest"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

const (
	pageToken = "EAAfakepagetoken0123456789"
	igToken   = "IGQfakeinstagramtoken0123456789"
	secret    = "0123456789abcdef0123456789abcdef"
)

var (
	page = metatest.Account{ID: "100200300400", Name: "Tienda Sol", Token: pageToken}
	ig   = metatest.Account{ID: "178414000000", Instagram: true, Name: "Tienda Sol", Username: "tiendasol", Token: igToken}
)

func world(t *testing.T) (*metatest.Meta, *meta.Client) {
	t.Helper()
	fake := metatest.New(page, ig)
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	c := meta.NewClient(srv.URL, srv.URL, "")
	c.AnyMediaHost = true
	return fake, c
}

func TestNormalize(t *testing.T) {
	p := meta.Provider{Channel: meta.Messenger}
	a, err := p.Normalize(map[string]string{"page_id": " 100200300400 "},
		map[string]string{"access_token": pageToken, "app_secret": secret})
	require.NoError(t, err)
	assert.Equal(t, "100200300400", a.ExternalID)

	_, err = p.Normalize(map[string]string{"page_id": "abc"}, map[string]string{"access_token": "x", "app_secret": "y"})
	var ve *integrations.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Len(t, ve.Fields, 3)

	igp := meta.Provider{Channel: meta.Instagram}
	assert.Equal(t, "account_id", igp.Fields()[0].Key)
	assert.Equal(t, meta.MaxInstagramText, igp.Capabilities().MaxTextLength)
	fits := igp.Capabilities().FileFits
	assert.True(t, fits("image/png", 10))
	assert.True(t, fits("application/pdf", 20<<20))
	assert.False(t, fits("image/png", 9<<20), "images up to 8 MB")
	assert.False(t, fits("image/webp", 10), "Instagram takes no webp")
	assert.False(t, fits("application/zip", 10), "only PDF as a file")
}

func TestDescribeSubscribes(t *testing.T) {
	fake, c := world(t)
	ctx := context.Background()

	p := meta.Provider{Channel: meta.Messenger, Client: c}
	out, err := p.Describe(ctx, integrations.Account{ExternalID: page.ID, Credentials: map[string]string{"access_token": pageToken}})
	require.NoError(t, err)
	assert.Equal(t, "Tienda Sol", out[meta.ConfigPageName])
	assert.Contains(t, fake.Subscribed(page.ID), "message_echoes")
	assert.Contains(t, fake.Subscribed(page.ID), "feed")

	ip := meta.Provider{Channel: meta.Instagram, Client: c}
	out, err = ip.Describe(ctx, integrations.Account{ExternalID: ig.ID, Credentials: map[string]string{"access_token": igToken}})
	require.NoError(t, err)
	assert.Equal(t, "tiendasol", out[meta.ConfigUsername])
	assert.Contains(t, fake.Subscribed(ig.ID), "messaging_seen")
	assert.Contains(t, fake.Subscribed(ig.ID), "comments")

	// A token of another account, and a refused token.
	_, err = ip.Describe(ctx, integrations.Account{ExternalID: "999999999", Credentials: map[string]string{"access_token": igToken}})
	assert.ErrorIs(t, err, integrations.ErrRejected)
	fake.RefuseToken(pageToken)
	_, err = p.Describe(ctx, integrations.Account{ExternalID: page.ID, Credentials: map[string]string{"access_token": pageToken}})
	assert.ErrorIs(t, err, integrations.ErrRejected)
}

func TestSendTextFileAndProfile(t *testing.T) {
	fake, c := world(t)
	ctx := context.Background()
	fake.AddPerson(metatest.Person{ID: "555000111", FirstName: "Ana", LastName: "Ruiz", Username: "anaruiz"})

	s := meta.Sender{Client: c, Channel: meta.Messenger, AccountID: page.ID, Token: pageToken}
	id, err := s.SendText(ctx, "555000111", "hola")
	require.NoError(t, err)
	assert.NotEmpty(t, id)
	id2, err := s.SendFile(ctx, "555000111", channels.OutboundFile{Body: bytes.NewReader([]byte("PNGDATA")), Filename: "a.png", MimeType: "image/png", Size: 7})
	require.NoError(t, err)
	assert.NotEqual(t, id, id2)
	sent := fake.Sent()
	require.Len(t, sent, 2)
	assert.Equal(t, "RESPONSE", sent[0].MessagingType)
	assert.Equal(t, "image", sent[1].Attachment)
	assert.Equal(t, 7, sent[1].Size)

	prof, err := s.Profile(ctx, "555000111")
	require.NoError(t, err)
	assert.Equal(t, "Ana Ruiz", prof.Name)

	is := meta.Sender{Client: c, Channel: meta.Instagram, AccountID: ig.ID, Token: igToken}
	_, err = is.SendText(ctx, "555000111", strings.Repeat("a", meta.MaxInstagramText+1))
	assert.ErrorIs(t, err, meta.ErrBadText)
	prof, err = is.Profile(ctx, "555000111")
	require.NoError(t, err)
	assert.Equal(t, "anaruiz", prof.Username)

	// Instagram takes a file by link (spec 0074): Meta downloads it while the request runs.
	file := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write([]byte("%PDF-1.7 factura"))
	}))
	defer file.Close()
	id3, err := is.SendFile(ctx, "555000111", channels.OutboundFile{URL: file.URL + "/f", Filename: "factura.pdf", MimeType: "application/pdf", Size: 16})
	require.NoError(t, err)
	assert.NotEmpty(t, id3)
	last := fake.Sent()[len(fake.Sent())-1]
	assert.Equal(t, "file", last.Attachment)
	assert.Equal(t, 16, last.Size)
	assert.Equal(t, "application/pdf", last.ContentType)
	_, err = is.SendFile(ctx, "555000111", channels.OutboundFile{URL: file.URL, Filename: "a.zip", MimeType: "application/zip", Size: 10})
	assert.ErrorIs(t, err, meta.ErrBadMedia)
	_, err = is.SendFile(ctx, "555000111", channels.OutboundFile{Filename: "a.png", MimeType: "image/png", Size: 10})
	assert.ErrorIs(t, err, meta.ErrBadMedia, "no link")
	_, err = is.SendFile(ctx, "555000111", channels.OutboundFile{URL: "http://127.0.0.1:1/gone", Filename: "a.png", MimeType: "image/png", Size: 10})
	e0, ok := meta.AsError(err)
	require.True(t, ok)
	assert.Equal(t, "100_2018047", e0.CodeString(), "a link Meta cannot download")

	fake.FailNextSend(551)
	_, err = s.SendText(ctx, "555000111", "hola")
	e, ok := meta.AsError(err)
	require.True(t, ok)
	assert.Equal(t, meta.ClassPermanent, e.Class)
	assert.Equal(t, "551", e.CodeString())

	fake.FailNextSend(613)
	_, err = s.SendText(ctx, "555000111", "hola")
	e, _ = meta.AsError(err)
	assert.Equal(t, meta.ClassRetry, e.Class)
}

func TestRefreshInstagramToken(t *testing.T) {
	_, c := world(t)
	now := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	r, err := c.RefreshInstagramToken(context.Background(), igToken, now)
	require.NoError(t, err)
	assert.NotEqual(t, igToken, r.Token)
	assert.Equal(t, now.Add(60*24*time.Hour), r.ExpiresAt)
	_, err = c.RefreshInstagramToken(context.Background(), igToken, now) // the old one is gone
	assert.ErrorIs(t, err, integrations.ErrRejected)
}

func TestDownloadOnlyFromMetaHosts(t *testing.T) {
	c := meta.NewClient("", "", "")
	_, err := c.Download(context.Background(), "https://evil.example.com/a.png", 100)
	assert.ErrorIs(t, err, channels.ErrMediaGone)
	_, err = c.Download(context.Background(), "http://scontent.xx.fbcdn.net/a.png", 100)
	assert.ErrorIs(t, err, channels.ErrMediaGone) // http is refused

	fake, fc := world(t)
	fake.AddFile("a.png", []byte("\x89PNG\r\n\x1a\nrest"))
	srv := httptest.NewServer(fake)
	defer srv.Close()
	dl, err := fc.Download(context.Background(), srv.URL+"/files/a.png", 100)
	require.NoError(t, err)
	_ = dl.Body.Close()
	assert.Equal(t, "image/png", dl.MimeType)
	_, err = fc.Download(context.Background(), srv.URL+"/files/missing", 100)
	assert.ErrorIs(t, err, channels.ErrMediaGone)
}

func TestParse(t *testing.T) {
	at := time.UnixMilli(1766700000000).UTC()
	body := metatest.Inbound(page,
		metatest.Message{From: "555000111", MID: "m_1", Text: "hola", At: at},
		metatest.Message{From: "555000111", MID: "m_2", FileURL: "https://scontent.fbcdn.net/x.jpg", FileType: "image", At: at})
	evs, err := meta.Parse(meta.Messenger, body)
	require.NoError(t, err)
	require.Len(t, evs, 2)
	assert.Equal(t, channels.KindMessage, evs[0].Kind)
	assert.Equal(t, "hola", evs[0].Text)
	assert.Equal(t, page.ID, evs[0].AccountRef)
	assert.Equal(t, at, evs[0].OccurredAt)
	assert.Equal(t, channels.ContentImage, evs[1].ContentType)
	require.Len(t, evs[1].Media, 1)

	// The Instagram body is not a Messenger one.
	_, err = meta.Parse(meta.Messenger, metatest.Inbound(ig, metatest.Message{From: "1", MID: "m", Text: "x"}))
	assert.ErrorIs(t, err, channels.ErrMalformed)

	raw := `{"object":"page","entry":[{"id":"100200300400","messaging":[
	 {"sender":{"id":"100200300400"},"recipient":{"id":"555000111"},"timestamp":1766700000000,"message":{"mid":"m_echo","text":"desde el celular","is_echo":true,"metadata":"omni:0190a1b2-0000-7000-8000-000000000001"}},
	 {"sender":{"id":"555000111"},"recipient":{"id":"100200300400"},"timestamp":1766700000001,"delivery":{"mids":["m_a","m_b"]}},
	 {"sender":{"id":"555000111"},"recipient":{"id":"100200300400"},"timestamp":1766700000002,"read":{"watermark":1766700000000}},
	 {"sender":{"id":"555000111"},"recipient":{"id":"100200300400"},"timestamp":1766700000003,"reaction":{"mid":"m_a","action":"react","emoji":"\u2764"}},
	 {"sender":{"id":"555000111"},"recipient":{"id":"100200300400"},"timestamp":1766700000004,"reaction":{"mid":"m_a","action":"unreact"}},
	 {"sender":{"id":"555000111"},"recipient":{"id":"100200300400"},"timestamp":1766700000005,"postback":{"mid":"m_pb","title":"Ver precios"}},
	 {"sender":{"id":"555000111"},"recipient":{"id":"100200300400"},"timestamp":1766700000006,"message":{"mid":"m_del","is_deleted":true}},
	 {"sender":{"id":"555000111"},"recipient":{"id":"100200300400"},"timestamp":1766700000007,"message":{"mid":"m_sh","attachments":[{"type":"share","payload":{"url":"https://www.facebook.com/p/1"}}]}},
	 {"sender":{"id":"555000111"},"recipient":{"id":"100200300400"},"timestamp":1766700000008,"message":{"mid":"m_un","is_unsupported":true}},
	 {"sender":{"id":"555000111"},"recipient":{"id":"100200300400"},"timestamp":1766700000009,"message":{"mid":"m_rs","text":"me encanta","reply_to":{"story":{"url":"https://lookaside.fbsbx.com/st","id":"9"}}}}
	]}]}`
	evs, err = meta.Parse(meta.Messenger, []byte(raw))
	require.NoError(t, err)
	kinds := []string{}
	for _, e := range evs {
		kinds = append(kinds, string(e.Kind)+":"+e.EventID)
	}
	assert.Equal(t, []string{
		"echo:m_echo:echo", "status:m_a:delivered", "status:m_b:delivered", "status:555000111:read:1766700000000",
		"reaction:m_a:reaction:1766700000003", "reaction:m_a:reaction:1766700000004",
		"message:m_pb", "message:m_del:deleted", "message:m_sh", "message:m_un:unsupported", "message:m_rs",
	}, kinds)
	assert.Equal(t, "555000111", evs[0].ContactRef) // the echo's contact is the recipient
	// Messenger's read up to a time (spec 0081): no message id, the watermark as the time.
	assert.True(t, evs[3].UpTo)
	assert.Equal(t, channels.StatusRead, evs[3].Status)
	assert.Empty(t, evs[3].MessageID)
	assert.Equal(t, time.UnixMilli(1766700000000).UTC(), evs[3].OccurredAt)
	assert.Equal(t, "desde el celular", evs[0].Text)
	assert.Equal(t, "omni:0190a1b2-0000-7000-8000-000000000001", evs[0].EchoOf)
	assert.Equal(t, "", evs[5].Text) // unreact removes it
	assert.Equal(t, channels.ContentDeleted, evs[7].ContentType)
	assert.Equal(t, "m_del", evs[7].MessageID)
	assert.Equal(t, "https://www.facebook.com/p/1", evs[8].Text)
	assert.Equal(t, channels.ContentShare, evs[8].ContentType)
	assert.Equal(t, channels.ContentStoryReply, evs[10].ContentType)
	assert.Equal(t, "me encanta", evs[10].Text)

	igRead := `{"object":"instagram","entry":[{"id":"178414000000","messaging":[
	 {"sender":{"id":"555000111"},"recipient":{"id":"178414000000"},"timestamp":1766700000000,"read":{"mid":"m_x"}},
	 {"sender":{"id":"555000111"},"recipient":{"id":"178414000000"},"timestamp":1766700000001,"message":{"mid":"m_s","attachments":[{"type":"story_mention","payload":{"url":"https://lookaside.fbsbx.com/s"}}]}}]}]}`
	evs, err = meta.Parse(meta.Instagram, []byte(igRead))
	require.NoError(t, err)
	require.Len(t, evs, 2)
	assert.Equal(t, channels.StatusRead, evs[0].Status)
	assert.Equal(t, channels.ContentStoryMention, evs[1].ContentType)
	require.Len(t, evs[1].Media, 1)
}

func TestReceiveChecksSignature(t *testing.T) {
	body := metatest.Inbound(page, metatest.Message{From: "555000111", MID: "m_1", Text: "hola"})
	a := meta.Adapter{Channel: meta.Messenger}
	h := http.Header{}
	h.Set(meta.HeaderSignature, metatest.Sign(secret, body))
	evs, err := a.Receive(map[string]string{"app_secret": secret}, h, body, time.Now())
	require.NoError(t, err)
	assert.Len(t, evs, 1)
	h.Set(meta.HeaderSignature, metatest.Sign("other", body))
	_, err = a.Receive(map[string]string{"app_secret": secret}, h, body, time.Now())
	assert.True(t, errors.Is(err, channels.ErrUnauthorized))
	_, err = a.Receive(map[string]string{}, h, body, time.Now())
	assert.True(t, errors.Is(err, channels.ErrUnauthorized))

	ch, ok := a.Handshake("tok", map[string][]string{"hub.mode": {"subscribe"}, "hub.verify_token": {"tok"}, "hub.challenge": {"123"}})
	assert.True(t, ok)
	assert.Equal(t, "123", ch)
	_, ok = a.Handshake("tok", map[string][]string{"hub.mode": {"subscribe"}, "hub.verify_token": {"bad"}, "hub.challenge": {"123"}})
	assert.False(t, ok)
}

type renewer struct{ stored map[string]string }

func (r *renewer) RenewCredentials(_ context.Context, _ uuid.UUID, keep func(map[string]string) bool, next map[string]string) (map[string]string, error) {
	if !keep(r.stored) {
		return r.stored, nil
	}
	r.stored = next
	return next, nil
}

func TestInstagramHealthRenewsTheToken(t *testing.T) {
	_, c := world(t)
	now := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	rn := &renewer{stored: map[string]string{"access_token": igToken, "app_secret": secret}}
	p := meta.Provider{Channel: meta.Instagram, Client: c, Renew: rn, Now: func() time.Time { return now }}
	acc := func() integrations.Account {
		return integrations.Account{ExternalID: ig.ID, ConnectionID: uuid.New(), Credentials: rn.stored}
	}

	// First check: no date yet, so today becomes the date and the token stays.
	_, err := p.CheckHealth(context.Background(), acc(), "")
	require.NoError(t, err)
	assert.Equal(t, igToken, rn.stored["access_token"])
	assert.NotEmpty(t, rn.stored[meta.CredRefreshedAt])

	// Within a week nothing changes; after it, Meta renews the token.
	now = now.Add(3 * 24 * time.Hour)
	_, err = p.CheckHealth(context.Background(), acc(), "")
	require.NoError(t, err)
	assert.Equal(t, igToken, rn.stored["access_token"])
	now = now.Add(5 * 24 * time.Hour)
	_, err = p.CheckHealth(context.Background(), acc(), "")
	require.NoError(t, err)
	assert.NotEqual(t, igToken, rn.stored["access_token"])
	assert.Equal(t, secret, rn.stored["app_secret"])
}
