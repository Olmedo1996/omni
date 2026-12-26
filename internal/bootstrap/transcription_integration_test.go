//go:build integration

package bootstrap_test

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/ai/aitest"
	"github.com/Olmedo1996/omni/internal/modules/channels/samplefiles"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp/whatsapptest"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type aiReading struct {
	AttachmentID string  `json:"attachment_id"`
	Kind         string  `json:"kind"`
	Status       string  `json:"status"`
	Reason       *string `json:"reason"`
	Text         string  `json:"text"`
	Language     string  `json:"language"`
	Seconds      int     `json:"seconds"`
}

// TestAI_TranscribesAudios covers spec 0054 PR1 with the fake provider: an audio a customer
// sends on WhatsApp is transcribed by itself once the company turns it on, an agent's own
// audio is not, the button transcribes on request and a second press adds no call, a
// provider failure is kept with its reason and can be retried, each call is recorded once
// with its minutes and cost, and another company sees nothing.
func TestAI_TranscribesAudios(t *testing.T) {
	fake := aitest.New()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	_, bucket := withBucket(t)
	w := newWhatsApp(t, bucket, func(c *config.Config) { c.AI = config.AI{AllowPrivateNetwork: true, Timeout: 2 * time.Second} })
	other := w.e.Company("Beta", nil)
	out := w.e.Login(mustUser(w.e, "out@example.com", other, "admin"))
	out.Activate(other)

	p := testkit.Decode[aiProvider](t, w.admin.Do(http.MethodPost, "/api/v1/ai/providers",
		`{"kind":"openai_compatible","name":"Fake","base_url":"`+srv.URL+`/v1","api_key":"`+aitest.Key+`"}`), http.StatusCreated)
	require.Equal(t, "validation_failed", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/ai/models",
		`{"provider_id":"`+p.ID+`","model":"fake-chat","purpose":"chat","price_per_minute":0.006}`), http.StatusUnprocessableEntity),
		"only an audio model has a price per minute")
	m := testkit.Decode[aiModel](t, w.admin.Do(http.MethodPost, "/api/v1/ai/models",
		`{"provider_id":"`+p.ID+`","model":"fake-whisper","purpose":"audio","price_per_minute":0.006}`), http.StatusCreated)
	require.Equal(t, "validation_failed", testkit.Code(t, w.admin.Do(http.MethodPut, "/api/v1/ai/settings",
		`{"enabled":true,"models":{"reply":"`+m.ID+`"},"daily_calls_per_user":200,"version":0}`), http.StatusUnprocessableEntity),
		"an audio model writes no replies")

	audio, _ := samplefiles.For(samplefiles.Audio)
	now := time.Now().UTC().Truncate(time.Second)
	send := func(wamid, media string) {
		w.meta.AddMedia(whatsapptest.Media{ID: media, MimeType: audio.MimeType, Body: audio.Body})
		w.post(whatsapptest.Webhook(waNumber, []whatsapptest.Inbound{{WAMID: wamid, From: "5491100000003",
			Type: "audio", MediaID: media, MimeType: audio.MimeType, At: now}}, nil))
	}
	fileOf := func(wamid string) string {
		var id string
		waitFor(t, "audio downloaded", func() bool {
			_ = w.e.DB.Pool.QueryRow(t.Context(), `SELECT a.id::text FROM attachments a JOIN messages m ON m.id = a.message_id
				WHERE a.tenant_id = $1 AND m.provider_message_id = $2 AND a.status = 'ready'`, w.tenant, wamid).Scan(&id)
			return id != ""
		})
		return id
	}

	// Transcription off: the audio arrives and nothing is read.
	send("wamid.A1", "m-a1")
	first := fileOf("wamid.A1")
	conv := w.conversation("5491100000003")
	readings := func(c *testkit.Client) []aiReading {
		return testkit.Decode[struct{ Items []aiReading }](t, c.Do(http.MethodGet, "/api/v1/conversations/"+conv.ID+"/ai/readings", ""), http.StatusOK).Items
	}
	require.Empty(t, readings(w.admin))
	require.Equal(t, "ai_not_configured", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/attachments/"+first+"/reading", `{"kind":"transcript"}`),
		http.StatusUnprocessableEntity), "without a transcription model the button says so")

	w.admin.Do(http.MethodPut, "/api/v1/ai/settings", `{"enabled":true,"models":{"transcription":"`+m.ID+`"},"auto_transcribe":true,"daily_calls_per_user":200,"version":0}`)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM ai_settings WHERE tenant_id = $1 AND auto_transcribe AND transcription_model_id = $2`, w.tenant, m.ID))

	// The next customer audio is transcribed by itself, once.
	send("wamid.A2", "m-a2")
	second := fileOf("wamid.A2")
	waitFor(t, "audio transcribed", func() bool {
		return w.e.Count(`SELECT count(*) FROM ai_readings WHERE tenant_id = $1 AND attachment_id = $2 AND status = 'done'`, w.tenant, second) == 1
	})
	rs := readings(w.admin)
	require.Len(t, rs, 1)
	assert.Equal(t, second, rs[0].AttachmentID)
	assert.Equal(t, "transcript", rs[0].Kind)
	assert.Equal(t, "Transcripción: "+strconv.Itoa(len(audio.Body))+" bytes", rs[0].Text)
	assert.Equal(t, "es", rs[0].Language)
	assert.Equal(t, 1, rs[0].Seconds)
	assert.Nil(t, rs[0].Reason)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM ai_usage WHERE tenant_id = $1 AND feature = 'transcription' AND result = 'ok'
		AND audio_seconds = 1 AND cost_usd = 0.0001 AND user_id IS NULL AND conversation_id = $2`, w.tenant, conv.ID),
		"the call is the company's, with its minute and cost")
	assert.Equal(t, 0, w.e.Count(`SELECT count(*) FROM ai_readings WHERE tenant_id = $1 AND attachment_id = $2`, w.tenant, first),
		"an audio that came before is not read by itself")

	// An agent's own audio is not read by itself.
	up := testkit.Decode[uploaded](t, w.admin.Upload("/api/v1/conversations/"+conv.ID+"/uploads", "file", audio.Filename, audio.Body), http.StatusCreated)
	sent := testkit.Decode[sentWithFiles](t, w.send(conv.ID, `{"kind":"message","body":"","client_message_id":"a-1","attachment_ids":["`+up.ID+`"]}`), http.StatusCreated)
	w.waitDelivery(sent.ID, "sent")
	assert.Equal(t, 0, w.e.Count(`SELECT count(*) FROM ai_readings WHERE tenant_id = $1 AND attachment_id = $2`, w.tenant, up.ID))

	// The provider fails: the reading keeps the reason, and the button tries again.
	fake.Fail(&aitest.Failure{Status: http.StatusUnauthorized, Code: "invalid_api_key"})
	require.Equal(t, http.StatusAccepted, w.admin.Do(http.MethodPost, "/api/v1/attachments/"+first+"/reading", `{"kind":"transcript"}`).Code)
	waitFor(t, "reading failed", func() bool {
		return w.e.Count(`SELECT count(*) FROM ai_readings WHERE tenant_id = $1 AND attachment_id = $2 AND status = 'failed' AND reason = 'invalid_key'`, w.tenant, first) == 1
	})
	fake.Fail(nil)
	calls := fake.Calls()
	require.Equal(t, http.StatusAccepted, w.admin.Do(http.MethodPost, "/api/v1/attachments/"+first+"/reading", `{"kind":"transcript"}`).Code)
	waitFor(t, "reading retried", func() bool {
		return w.e.Count(`SELECT count(*) FROM ai_readings WHERE tenant_id = $1 AND attachment_id = $2 AND status = 'done' AND attempt = 2`, w.tenant, first) == 1
	})
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM ai_usage WHERE tenant_id = $1 AND feature = 'transcription' AND user_id = $2 AND result = 'ok'`, w.tenant, w.admin.UserID),
		"a call asked by an agent is theirs")

	// A second press on a finished reading adds no call.
	require.Equal(t, http.StatusAccepted, w.admin.Do(http.MethodPost, "/api/v1/attachments/"+first+"/reading", `{"kind":"transcript"}`).Code)
	w.settle()
	assert.Equal(t, calls+1, fake.Calls())
	assert.Len(t, readings(w.admin), 2)

	// Another company sees neither the readings nor the file.
	assert.Equal(t, http.StatusNotFound, out.Do(http.MethodGet, "/api/v1/conversations/"+conv.ID+"/ai/readings", "").Code)
	assert.Equal(t, http.StatusNotFound, out.Do(http.MethodPost, "/api/v1/attachments/"+first+"/reading", `{"kind":"transcript"}`).Code)

	// Deleting the conversation's file deletes what was read from it.
	w.e.Exec(`DELETE FROM attachments WHERE id = $1`, second)
	assert.Len(t, readings(w.admin), 1)
}

// TestAI_ReadsImagesSearchAndContext covers spec 0054 PR2: a picture the customer sends is read
// by a chat model with vision once the company turns it on, the search finds the conversation
// by what the image says, the summary reads it as the customer's content, and the assistant
// waits for a voice note's transcription and answers what was said.
func TestAI_ReadsImagesSearchAndContext(t *testing.T) {
	fake := aitest.New()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	_, bucket := withBucket(t)
	w := newWhatsApp(t, bucket, func(c *config.Config) { c.AI = config.AI{AllowPrivateNetwork: true, Timeout: 2 * time.Second} })

	p := testkit.Decode[aiProvider](t, w.admin.Do(http.MethodPost, "/api/v1/ai/providers",
		`{"kind":"openai_compatible","name":"Fake","base_url":"`+srv.URL+`/v1","api_key":"`+aitest.Key+`"}`), http.StatusCreated)
	chat := testkit.Decode[aiModel](t, w.admin.Do(http.MethodPost, "/api/v1/ai/models",
		`{"provider_id":"`+p.ID+`","model":"fake-chat","purpose":"chat","input_price_per_mtok":1,"output_price_per_mtok":2}`), http.StatusCreated)
	require.Equal(t, "validation_failed", testkit.Code(t, w.admin.Do(http.MethodPut, "/api/v1/ai/settings",
		`{"enabled":true,"models":{"vision":"`+chat.ID+`"},"daily_calls_per_user":200,"version":0}`), http.StatusUnprocessableEntity),
		"a chat model without vision reads no images")
	require.Equal(t, "validation_failed", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/ai/models",
		`{"provider_id":"`+p.ID+`","model":"fake-emb","purpose":"embedding","vision":true}`), http.StatusUnprocessableEntity),
		"only a chat model takes images")
	eye := testkit.Decode[struct {
		ID     string `json:"id"`
		Vision bool   `json:"vision"`
	}](t, w.admin.Do(http.MethodPost, "/api/v1/ai/models",
		`{"provider_id":"`+p.ID+`","model":"fake-vision","purpose":"chat","vision":true,"input_price_per_mtok":1,"output_price_per_mtok":2}`), http.StatusCreated)
	require.True(t, eye.Vision)
	audio := testkit.Decode[aiModel](t, w.admin.Do(http.MethodPost, "/api/v1/ai/models",
		`{"provider_id":"`+p.ID+`","model":"fake-whisper","purpose":"audio","price_per_minute":0.006}`), http.StatusCreated)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/ai/settings",
		`{"enabled":true,"models":{"vision":"`+eye.ID+`","summary":"`+chat.ID+`","reply":"`+chat.ID+`","transcription":"`+audio.ID+`"},
		"auto_read_images":true,"auto_transcribe":true,"daily_calls_per_user":200,"version":0}`).Code)

	pic, _ := samplefiles.For(samplefiles.Image)
	now := time.Now().UTC().Truncate(time.Second)
	w.meta.AddMedia(whatsapptest.Media{ID: "m-pic", MimeType: pic.MimeType, Body: pic.Body})
	w.post(whatsapptest.Webhook(waNumber, []whatsapptest.Inbound{{WAMID: "wamid.P1", From: "5491100000004",
		Type: "image", MediaID: "m-pic", MimeType: pic.MimeType, At: now}}, nil))
	conv := w.conversation("5491100000004")
	waitFor(t, "image read", func() bool {
		return w.e.Count(`SELECT count(*) FROM ai_readings WHERE tenant_id = $1 AND kind = 'image' AND status = 'done'`, w.tenant) == 1
	})
	rs := testkit.Decode[struct{ Items []aiReading }](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv.ID+"/ai/readings", ""), http.StatusOK).Items
	require.Len(t, rs, 1)
	assert.Equal(t, "image", rs[0].Kind)
	assert.Equal(t, "Imagen de prueba\nTamaño: "+strconv.Itoa(len(pic.Body))+" bytes", rs[0].Text)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM ai_usage WHERE tenant_id = $1 AND feature = 'vision' AND result = 'ok' AND cost_usd > 0`, w.tenant),
		"an image is charged by its tokens")

	// The search finds the conversation by a word of the image.
	found := testkit.Decode[page[searchMessage]](t, w.admin.Do(http.MethodGet, searchPath("messages", "prueba"), ""), http.StatusOK)
	require.Len(t, found.Items, 1)
	assert.Equal(t, conv.ID, found.Items[0].ConversationID)

	// The summary reads what the image says, as the customer's line.
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv.ID+"/ai/summary", `{}`).Code)
	assert.Contains(t, fake.LastUserText(), "(image) Imagen de prueba")

	// The assistant attends a new conversation; the customer sends a voice note: the assistant
	// waits for its transcription and answers it instead of handing the conversation over.
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/ai/assistant",
		`{"enabled":true,"name":"Lucía","guidelines":"","guardrails":"","handoff_message":"Te paso con una persona.","model_id":null,"max_replies":3,"version":0}`).Code)
	rule := testkit.Decode[struct {
		ID string `json:"id"`
	}](t, w.admin.Do(http.MethodPost, "/api/v1/automations",
		`{"name":"IA","event":"conversation_created","conditions":{"match":"all","conditions":[]},"actions":[{"type":"ai_assist"}]}`), http.StatusCreated)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPatch, "/api/v1/automations/"+rule.ID+"/active", `{"active":true}`).Code)
	voice, _ := samplefiles.For(samplefiles.Audio)
	w.meta.AddMedia(whatsapptest.Media{ID: "m-voice", MimeType: voice.MimeType, Body: voice.Body})
	w.post(whatsapptest.Webhook(waNumber, []whatsapptest.Inbound{{WAMID: "wamid.V1", From: "5491100000005",
		Type: "audio", MediaID: "m-voice", MimeType: voice.MimeType, At: time.Now().UTC().Truncate(time.Second)}}, nil))
	other := w.conversation("5491100000005")
	waitFor(t, "the assistant read the voice note", func() bool {
		return w.e.Count(`SELECT count(*) FROM ai_usage WHERE tenant_id = $1 AND feature = 'assistant' AND conversation_id = $2`, w.tenant, other.ID) >= 1
	})
	assert.Contains(t, fake.LastUserText(), "(voice note) Transcripción: "+strconv.Itoa(len(voice.Body))+" bytes")
	assert.Equal(t, 0, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'assistant_handoff' AND reason = 'no_text'`, other.ID),
		"a voice note the AI can read is not handed over as a message without text")
}
