//go:build integration

package bootstrap_test

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/samplefiles"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp/whatsapptest"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/storage/storagetest"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// withBucket points attachments at an in-memory S3 server.
func withBucket(t *testing.T) (*storagetest.S3, func(*config.Config)) {
	t.Helper()
	s3 := storagetest.New("omni")
	srv := httptest.NewServer(s3)
	t.Cleanup(srv.Close)
	return s3, func(c *config.Config) {
		c.Storage = config.Storage{
			Endpoint: srv.URL, Bucket: "omni", AccessKey: "test", SecretKey: "test", ForcePathStyle: true,
			MaxBytes: config.DefaultAttachmentsMaxMB << 20, MapTilesURL: config.DefaultMapTilesURL,
		}
	}
}

// Spec 0029 §11: a picture a customer sends on WhatsApp is downloaded into the bucket
// and its message has no made-up text; a ZIP, which the inbox does not take by default,
// is recorded and never downloaded; a shared place keeps its coordinates and name.
func TestWhatsApp_IncomingFilesAndPlaces(t *testing.T) {
	s3, bucket := withBucket(t)
	w := newWhatsApp(t, bucket)
	now := time.Now().UTC().Truncate(time.Second)

	pic, _ := samplefiles.For(samplefiles.Image)
	w.meta.AddMedia(whatsapptest.Media{ID: "m-pic", MimeType: pic.MimeType, Body: pic.Body})
	w.post(whatsapptest.Webhook(waNumber, []whatsapptest.Inbound{{WAMID: "wamid.PIC", From: "5491100000001",
		Name: "Ana", Type: "image", MediaID: "m-pic", MimeType: pic.MimeType, At: now}}, nil))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND provider_message_id = 'wamid.PIC'
		AND content_type = 'image' AND body = ''`, w.tenant))
	waitFor(t, "picture downloaded", func() bool {
		return w.e.Count(`SELECT count(*) FROM attachments a JOIN messages m ON m.id = a.message_id
			WHERE a.tenant_id = $1 AND m.provider_message_id = 'wamid.PIC' AND a.status = 'ready'
			AND a.kind = 'image' AND a.content_type = 'image/png' AND a.size_bytes = $2`, w.tenant, len(pic.Body)) == 1
	})
	// Meta delivers the same webhook again: still one message and one file.
	w.post(whatsapptest.Webhook(waNumber, []whatsapptest.Inbound{{WAMID: "wamid.PIC", From: "5491100000001",
		Name: "Ana", Type: "image", MediaID: "m-pic", MimeType: pic.MimeType, At: now}}, nil))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM attachments a JOIN messages m ON m.id = a.message_id
		WHERE a.tenant_id = $1 AND m.provider_message_id = 'wamid.PIC'`, w.tenant), "a redelivered webhook adds no file")
	keys := s3.Keys()
	require.Len(t, keys, 1)
	got, _ := s3.Object(keys[0])
	require.True(t, bytes.Equal(pic.Body, got))
	var preview string
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT last_message_preview FROM conversations
		WHERE tenant_id = $1`, w.tenant).Scan(&preview))
	require.Equal(t, "image", preview)

	zip, _ := samplefiles.For(samplefiles.Archive)
	w.meta.AddMedia(whatsapptest.Media{ID: "m-zip", MimeType: zip.MimeType, Filename: zip.Filename, Body: zip.Body})
	w.post(whatsapptest.Webhook(waNumber, []whatsapptest.Inbound{{WAMID: "wamid.ZIP", From: "5491100000001",
		Type: "document", MediaID: "m-zip", MimeType: zip.MimeType, Filename: zip.Filename, At: now}}, nil))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM attachments a JOIN messages m ON m.id = a.message_id
		WHERE a.tenant_id = $1 AND m.provider_message_id = 'wamid.ZIP' AND a.status = 'failed'
		AND a.failure_reason = 'kind_not_accepted' AND a.filename = 'fotos.zip'`, w.tenant))
	require.Len(t, s3.Keys(), 1, "a file the inbox does not take is never downloaded")

	w.post(whatsapptest.Webhook(waNumber, []whatsapptest.Inbound{{WAMID: "wamid.LOC", From: "5491100000001",
		Type: "location", Latitude: -34.6037, Longitude: -58.3816, Place: "Obelisco", Address: "Av. 9 de Julio", At: now}}, nil))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND provider_message_id = 'wamid.LOC'
		AND content_type = 'location' AND body = 'Obelisco, Av. 9 de Julio' AND location_latitude = -34.6037 AND location_longitude = -58.3816
		AND location_name = 'Obelisco' AND location_address = 'Av. 9 de Julio'`, w.tenant))
}

type uploaded struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
}

type sentWithFiles struct {
	ID          string `json:"id"`
	Body        string `json:"body"`
	ContentType string `json:"content_type"`
	Attachments []struct {
		ID     string `json:"id"`
		Kind   string `json:"kind"`
		Status string `json:"status"`
	} `json:"attachments"`
}

// Spec 0029 §4 and §11: an agent uploads a picture and a PDF and sends them to WhatsApp
// with a caption: one provider message per file, the caption on the first, each file
// keeps its provider id, a state report of the second file changes nothing, a sent upload
// cannot be sent again, and the files are served with headers that keep the browser from
// running them, only to people who can see the conversation.
func TestPanel_SendsFilesToWhatsApp(t *testing.T) {
	s3, bucket := withBucket(t)
	w := newWhatsApp(t, bucket)
	now := time.Now().UTC().Truncate(time.Second)
	w.inbound("wamid.IN1", "5491100000002", "hola", now)
	conv := w.conversation("5491100000002")

	type settings struct {
		Enabled     bool   `json:"enabled"`
		MaxBytes    int64  `json:"max_bytes"`
		MapTilesURL string `json:"map_tiles_url"`
	}
	st := testkit.Decode[settings](t, w.admin.Do(http.MethodGet, "/api/v1/attachments/settings", ""), http.StatusOK)
	require.True(t, st.Enabled)
	require.Equal(t, int64(config.DefaultAttachmentsMaxMB<<20), st.MaxBytes)
	require.Equal(t, config.DefaultMapTilesURL, st.MapTilesURL)

	uploads := "/api/v1/conversations/" + conv.ID + "/uploads"
	pic, _ := samplefiles.For(samplefiles.Image)
	doc, _ := samplefiles.For(samplefiles.Document)
	up1 := testkit.Decode[uploaded](t, w.admin.Upload(uploads, "file", "foto.jpg", pic.Body), http.StatusCreated)
	require.Equal(t, "image", up1.Kind)
	require.Equal(t, "image/png", up1.ContentType, "the type comes from the bytes, not the name")
	up2 := testkit.Decode[uploaded](t, w.admin.Upload(uploads, "file", doc.Filename, doc.Body), http.StatusCreated)
	require.Equal(t, "document", up2.Kind)

	rec := w.admin.Upload(uploads, "file", "page.html", []byte("<!DOCTYPE html><html><script>alert(1)</script></html>"))
	require.Equal(t, http.StatusUnsupportedMediaType, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "attachment_type_not_allowed")
	rec = w.admin.Upload(uploads, "file", "empty.txt", nil)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	rec = w.admin.Upload(uploads, "other", "foto.png", pic.Body)
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	rec = w.admin.Upload("/api/v1/conversations/"+uuid.NewString()+"/uploads", "file", "foto.png", pic.Body)
	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	require.Len(t, s3.Keys(), 2, "rejected files are not stored")

	m := testkit.Decode[sentWithFiles](t, w.send(conv.ID, `{"kind":"message","body":"Mirá","client_message_id":"f-1",
		"attachment_ids":["`+up1.ID+`","`+up2.ID+`"]}`), http.StatusCreated)
	require.Equal(t, "image", m.ContentType)
	require.Len(t, m.Attachments, 2)
	require.Equal(t, up1.ID, m.Attachments[0].ID)
	require.Equal(t, "ready", m.Attachments[1].Status)
	w.waitDelivery(m.ID, "sent")

	require.Len(t, w.meta.Uploads(), 2)
	var media []whatsapptest.Sent
	for _, s := range w.meta.Sent() {
		if s.MediaID != "" {
			media = append(media, s)
		}
	}
	require.Len(t, media, 2, "one provider message per file")
	require.Equal(t, "Mirá", media[0].Caption)
	require.Empty(t, media[1].Caption)
	require.Equal(t, 2, w.e.Count(`SELECT count(*) FROM attachments WHERE message_id = $1 AND provider_message_id IS NOT NULL`, m.ID))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND provider_message_id = $2`, m.ID, media[0].ID))

	// The second file's own report is not a report of an unknown message.
	w.post(whatsapptest.Webhook(waNumber, nil, []whatsapptest.Status{{WAMID: media[1].ID, State: "delivered", To: "5491100000002", At: now}}))
	require.Equal(t, 0, w.e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND status <> 'processed'`, w.tenant))
	w.waitDelivery(m.ID, "sent")

	rec = w.send(conv.ID, `{"kind":"message","client_message_id":"f-2","attachment_ids":["`+up1.ID+`"]}`)
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "attachment_not_available")

	// An image over WhatsApp's 5 MB is refused at send time, naming the file so the composer
	// can mark it, and nothing is stored.
	big := append(append([]byte{}, pic.Body...), make([]byte, 6<<20)...)
	up3 := testkit.Decode[uploaded](t, w.admin.Upload(uploads, "file", "grande.png", big), http.StatusCreated)
	rec = w.send(conv.ID, `{"kind":"message","client_message_id":"f-3","attachment_ids":["`+up3.ID+`"]}`)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "attachment_not_supported_by_channel")
	require.Contains(t, rec.Body.String(), `"attachment_id":"`+up3.ID+`"`)
	require.Equal(t, 0, w.e.Count(`SELECT count(*) FROM messages WHERE client_message_id = 'f-3'`))

	list := testkit.Decode[struct {
		Items []sentWithFiles `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv.ID+"/messages", ""), http.StatusOK)
	var listed bool
	for _, it := range list.Items {
		if it.ID == m.ID {
			listed = len(it.Attachments) == 2
		}
	}
	require.True(t, listed, "the list shows the files of each message")

	rec = w.admin.Do(http.MethodGet, "/api/v1/attachments/"+up1.ID+"/content", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.True(t, bytes.Equal(pic.Body, rec.Body.Bytes()))
	require.Equal(t, "image/png", rec.Header().Get("Content-Type"))
	require.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	require.Equal(t, "sandbox", rec.Header().Get("Content-Security-Policy"))
	require.True(t, strings.HasPrefix(rec.Header().Get("Content-Disposition"), "inline"))
	rec = w.admin.Do(http.MethodGet, "/api/v1/attachments/"+up2.ID+"/content", "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.True(t, strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment"), rec.Header().Get("Content-Disposition"))
	w.admin.Extra = map[string]string{"Range": "bytes=0-3"}
	rec = w.admin.Do(http.MethodGet, "/api/v1/attachments/"+up1.ID+"/content", "")
	w.admin.Extra = nil
	require.Equal(t, http.StatusPartialContent, rec.Code)
	require.Equal(t, pic.Body[:4], rec.Body.Bytes())

	other := w.e.Company("Otra", nil)
	stranger := w.e.Login(mustUser(w.e, "stranger@example.com", other, "admin"))
	stranger.Activate(other)
	rec = stranger.Do(http.MethodGet, "/api/v1/attachments/"+up1.ID+"/content", "")
	require.Equal(t, http.StatusNotFound, rec.Code, "another company never sees the file")
	rec = stranger.Upload(uploads, "file", "foto.png", pic.Body)
	require.Equal(t, http.StatusNotFound, rec.Code)
}

// upload sends a file as the widget page does: multipart, from the widget origin.
func (v *visitor) upload(name string, data []byte) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", name)
	require.NoError(v.t, err)
	_, err = fw.Write(data)
	require.NoError(v.t, err)
	require.NoError(v.t, mw.Close())
	req := httptest.NewRequest(http.MethodPost, "/widget/v1/uploads", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Origin", testkit.WidgetOrigin)
	req.Header.Set("X-Omni-Widget", v.key)
	req.Header.Set("Authorization", "Bearer "+v.token)
	rec := httptest.NewRecorder()
	v.h.ServeHTTP(rec, req)
	return rec
}

type wcFileMessage struct {
	ID          string     `json:"id"`
	From        string     `json:"from"`
	Body        string     `json:"body"`
	Attachments []uploaded `json:"attachments"`
}

// Spec 0029 §4 and §11 for the widget: a visitor attaches a picture and sends it without
// text, the agent sees and opens it; the agent sends a PDF the visitor opens, and a file
// of an internal note stays hidden from the visitor; another visitor sees nothing; the
// inbox's kinds limit what a visitor sends, and the admin can turn files off.
func TestWebchat_VisitorFiles(t *testing.T) {
	_, bucket := withBucket(t)
	e := testkit.New(t, bucket)
	w := newWebchat(t, e, "Acme", "admin@acme.test")
	require.True(t, w.settings().AllowFiles, "visitors may attach files by default")

	s := testkit.Decode[struct {
		Token  *string `json:"token"`
		Config struct {
			AllowAttachments bool     `json:"allow_attachments"`
			MaxBytes         int64    `json:"max_bytes"`
			AcceptedKinds    []string `json:"accepted_kinds"`
		} `json:"config"`
	}](t, wcCall(e.Handler, http.MethodPost, "/widget/v1/session", wcSite, w.install.Key, "", `{"page_url":"`+wcSite+`/"}`), http.StatusOK)
	require.True(t, s.Config.AllowAttachments)
	require.Equal(t, int64(config.DefaultAttachmentsMaxMB<<20), s.Config.MaxBytes)
	require.ElementsMatch(t, []string{"image", "audio", "video", "document"}, s.Config.AcceptedKinds)
	v := &visitor{t: t, h: e.Handler, key: w.install.Key, token: *s.Token}

	pic, _ := samplefiles.For(samplefiles.Image)
	zip, _ := samplefiles.For(samplefiles.Archive)
	up := testkit.Decode[uploaded](t, v.upload("foto.png", pic.Body), http.StatusCreated)
	require.Equal(t, "image", up.Kind)
	rec := v.upload("cosas.zip", zip.Body)
	require.Equal(t, http.StatusUnsupportedMediaType, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "attachment_kind_not_accepted")
	rec = v.do(http.MethodGet, "/widget/v1/attachments/"+up.ID+"/content", "")
	require.Equal(t, http.StatusOK, rec.Code, "a visitor opens its own upload before sending it")

	sent := testkit.Decode[struct {
		Message        wcFileMessage `json:"message"`
		ConversationID string        `json:"conversation_id"`
	}](t, v.do(http.MethodPost, "/widget/v1/messages", `{"client_message_id":"`+uuid.NewString()+`","body":"","attachment_ids":["`+up.ID+`"]}`), http.StatusCreated)
	require.Len(t, sent.Message.Attachments, 1)
	require.Empty(t, sent.Message.Body)
	conv := sent.ConversationID

	rec = v.do(http.MethodPost, "/widget/v1/messages", `{"client_message_id":"`+uuid.NewString()+`","body":"otra","attachment_ids":["`+up.ID+`"]}`)
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "attachment_not_available")
	rec = v.do(http.MethodPost, "/widget/v1/messages", `{"client_message_id":"`+uuid.NewString()+`","body":""}`)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, "a message without text needs a file")

	type panelMsg struct {
		ID          string `json:"id"`
		Body        string `json:"body"`
		ContentType string `json:"content_type"`
		Attachments []struct {
			ID string `json:"id"`
		} `json:"attachments"`
	}
	list := testkit.Decode[struct {
		Items []panelMsg `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv+"/messages", ""), http.StatusOK)
	var got *panelMsg
	for i := range list.Items {
		if list.Items[i].ID == sent.Message.ID {
			got = &list.Items[i]
		}
	}
	require.NotNil(t, got)
	require.Equal(t, "image", got.ContentType)
	require.Len(t, got.Attachments, 1)
	rec = w.admin.Do(http.MethodGet, "/api/v1/attachments/"+up.ID+"/content", "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.True(t, bytes.Equal(pic.Body, rec.Body.Bytes()))

	doc, _ := samplefiles.For(samplefiles.Document)
	uploads := "/api/v1/conversations/" + conv + "/uploads"
	reply := testkit.Decode[uploaded](t, w.admin.Upload(uploads, "file", doc.Filename, doc.Body), http.StatusCreated)
	secret := testkit.Decode[uploaded](t, w.admin.Upload(uploads, "file", "interno.pdf", doc.Body), http.StatusCreated)
	testkit.Decode[sentWithFiles](t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages",
		`{"kind":"message","body":"El presupuesto","client_message_id":"a-1","attachment_ids":["`+reply.ID+`"]}`), http.StatusCreated)
	testkit.Decode[sentWithFiles](t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages",
		`{"kind":"note","body":"Solo para el equipo","client_message_id":"a-2","attachment_ids":["`+secret.ID+`"]}`), http.StatusCreated)

	th := testkit.Decode[struct {
		Messages []wcFileMessage `json:"messages"`
	}](t, v.do(http.MethodGet, "/widget/v1/conversation", ""), http.StatusOK)
	var files []string
	for _, m := range th.Messages {
		for _, a := range m.Attachments {
			files = append(files, a.ID)
		}
		require.NotEqual(t, "Solo para el equipo", m.Body, "the visitor never sees notes")
	}
	require.Equal(t, []string{up.ID, reply.ID}, files)
	rec = v.do(http.MethodGet, "/widget/v1/attachments/"+reply.ID+"/content", "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.True(t, strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment"))
	rec = v.do(http.MethodGet, "/widget/v1/attachments/"+secret.ID+"/content", "")
	require.Equal(t, http.StatusNotFound, rec.Code, "a note's file is hidden from the visitor")

	other := w.visitor()
	for _, id := range []string{up.ID, reply.ID} {
		rec = other.do(http.MethodGet, "/widget/v1/attachments/"+id+"/content", "")
		require.Equal(t, http.StatusNotFound, rec.Code, "another visitor sees nothing")
	}
	rec = wcCall(e.Handler, http.MethodGet, "/widget/v1/attachments/"+up.ID+"/content", testkit.WidgetOrigin, w.install.Key, "", "")
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	w.save(func(s *wcSettings) { s.AllowFiles = false })
	rec = v.upload("foto.png", pic.Body)
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "attachments_disabled")
	rec = v.do(http.MethodPost, "/widget/v1/messages", `{"client_message_id":"`+uuid.NewString()+`","body":"hola","attachment_ids":["`+uuid.NewString()+`"]}`)
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
}

// Spec 0029 §12: an upload goes with one message only. Sends that race for the same file
// get one 201 and the rest 409 attachment_not_available, and the file ends tied to the one
// message that was stored.
func TestPanel_ConcurrentSendsOfOneFile(t *testing.T) {
	_, bucket := withBucket(t)
	w := newWhatsApp(t, bucket)
	w.inbound("wamid.RACE", "5491100000003", "hola", time.Now().UTC().Truncate(time.Second))
	conv := w.conversation("5491100000003")
	doc, _ := samplefiles.For(samplefiles.Document)
	up := testkit.Decode[uploaded](t, w.admin.Upload("/api/v1/conversations/"+conv.ID+"/uploads", "file", doc.Filename, doc.Body),
		http.StatusCreated)

	const senders = 8
	var wg sync.WaitGroup
	codes := make(chan int, senders)
	for i := range senders {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- w.send(conv.ID, `{"kind":"note","body":"n","client_message_id":"race-`+strconv.Itoa(i)+`",
				"attachment_ids":["`+up.ID+`"]}`).Code
		}()
	}
	wg.Wait()
	close(codes)
	won := 0
	for c := range codes {
		require.Contains(t, []int{http.StatusCreated, http.StatusConflict}, c)
		if c == http.StatusCreated {
			won++
		}
	}
	require.Equal(t, 1, won)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND kind = 'note'`, conv.ID),
		"the losers stored no message")
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM attachments a JOIN messages m ON m.id = a.message_id
		WHERE a.id = $1 AND m.kind = 'note'`, up.ID))
}
