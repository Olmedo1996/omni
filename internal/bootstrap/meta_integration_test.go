//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/meta/metatest"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// Built at run time so that secret scanners do not take them for real ones.
var (
	fbPage   = metatest.Account{ID: "100200300400", Name: "Tienda Sol", Token: "EAAfake" + strings.Repeat("p", 30)}
	igAcct   = metatest.Account{ID: "178414000000", Instagram: true, Name: "Tienda Sol", Username: "tiendasol", Token: "IGQfake" + strings.Repeat("i", 30)}
	fbSecret = strings.Repeat("ab", 16)
)

type metaInbox struct {
	ID         string `json:"id"`
	Connection struct {
		ExternalID       string            `json:"external_id"`
		Config           map[string]string `json:"config"`
		WebhookURL       string            `json:"webhook_url"`
		VerifyToken      string            `json:"verify_token"`
		CredentialsState string            `json:"credentials_state"`
	} `json:"connection"`
}

type metaEnv struct {
	t       *testing.T
	e       *testkit.Env
	fake    *metatest.Meta
	fakeURL string
	omni    *httptest.Server
	admin   *testkit.Client
	tenant  uuid.UUID
}

func newMeta(t *testing.T, opts ...testkit.Option) *metaEnv {
	t.Helper()
	fake := metatest.New(fbPage, igAcct)
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	e := testkit.New(t, append([]testkit.Option{func(c *config.Config) {
		c.Meta = config.Meta{MessengerEnabled: true, InstagramEnabled: true, GraphBaseURL: srv.URL, InstagramBaseURL: srv.URL}
	}}, opts...)...)
	e.WithWorker()
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	admin.Activate(tenant)
	w := &metaEnv{t: t, e: e, fake: fake, fakeURL: srv.URL, admin: admin, tenant: tenant}
	w.omni = httptest.NewServer(e.Handler)
	t.Cleanup(w.omni.Close)
	return w
}

func (w *metaEnv) create(provider string, acc metatest.Account) metaInbox {
	w.t.Helper()
	idField := "page_id"
	if acc.Instagram {
		idField = "account_id"
	}
	body, err := json.Marshal(map[string]any{"provider": provider, "name": provider,
		"config": map[string]string{idField: acc.ID}, "credentials": map[string]string{"access_token": acc.Token, "app_secret": fbSecret}})
	require.NoError(w.t, err)
	return testkit.Decode[metaInbox](w.t, w.admin.Do(http.MethodPost, "/api/v1/inboxes", string(body)), http.StatusCreated)
}

func (w *metaEnv) post(in metaInbox, body []byte, secret string) int {
	w.t.Helper()
	path := in.Connection.WebhookURL[strings.Index(in.Connection.WebhookURL, "/webhooks/"):]
	resp, err := metatest.Post(context.Background(), w.omni.URL+path, secret, body)
	require.NoError(w.t, err)
	_ = resp.Body.Close()
	return resp.StatusCode
}

func (w *metaEnv) settle() {
	w.t.Helper()
	waitFor(w.t, "receipts processed", func() bool {
		return w.e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND status = 'pending'`, w.tenant) == 0
	})
}

func (w *metaEnv) conversation(ref string) string {
	w.t.Helper()
	var id string
	require.NoError(w.t, w.e.DB.Pool.QueryRow(context.Background(), `
		SELECT c.id::text FROM conversations c
		JOIN contact_identities i ON i.tenant_id = c.tenant_id AND i.contact_id = c.contact_id
		WHERE c.tenant_id = $1 AND i.external_id = $2`, w.tenant, ref).Scan(&id))
	return id
}

// Spec 0051 §11 through the whole stack with a fake Meta: connect a page and an
// Instagram account (verify and subscribe), the handshake, a signed message received
// once, the profile job, a reply, a file, the delivery report, the window and a token
// Meta no longer takes.
func TestMeta_MessengerAndInstagram(t *testing.T) {
	w := newMeta(t)
	ctx := context.Background()
	w.fake.AddPerson(metatest.Person{ID: "555000111", FirstName: "Ana", LastName: "Ruiz"})
	w.fake.AddPerson(metatest.Person{ID: "666000222", FirstName: "Luis", Username: "luisito"})

	fb := w.create("messenger", fbPage)
	require.Equal(t, fbPage.ID, fb.Connection.ExternalID)
	require.Equal(t, "Tienda Sol", fb.Connection.Config["page_name"])
	require.Contains(t, w.fake.Subscribed(fbPage.ID), "message_echoes")
	require.Contains(t, fb.Connection.WebhookURL, "/webhooks/messenger/")
	ig := w.create("instagram", igAcct)
	require.Equal(t, "tiendasol", ig.Connection.Config["username"])

	// Meta's subscription check echoes the challenge only with the right verify token.
	path := fb.Connection.WebhookURL[strings.Index(fb.Connection.WebhookURL, "/webhooks/"):]
	resp, err := w.omni.Client().Get(w.omni.URL + path + "?hub.mode=subscribe&hub.challenge=4242&hub.verify_token=" + fb.Connection.VerifyToken)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// A message, sent three times, and one with a wrong signature.
	at := time.Now().Add(-time.Minute)
	body := metatest.Inbound(fbPage, metatest.Message{From: "555000111", MID: "m_in_1", Text: "Hola, ¿tienen envíos?", At: at})
	require.Equal(t, http.StatusUnauthorized, w.post(fb, body, "wrong"+fbSecret))
	for range 3 {
		require.Equal(t, http.StatusOK, w.post(fb, body, fbSecret))
	}
	w.settle()
	conv := w.conversation("555000111")
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND direction = 'incoming'`, conv))
	waitFor(t, "profile read", func() bool {
		return w.e.Count(`SELECT count(*) FROM contacts c JOIN contact_identities i ON i.contact_id = c.id
			WHERE i.external_id = '555000111' AND c.name = 'Ana Ruiz'`) == 1
	})

	// The reply goes as RESPONSE; Meta's id comes back; the delivery report moves it.
	msg := testkit.Decode[msgBody](t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages", sendBody("c-1", "Sí, a todo el país.")), http.StatusCreated)
	waitFor(t, "sent", func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND delivery_status = 'sent'`, msg.ID) == 1
	})
	sent := w.fake.Sent()
	require.Len(t, sent, 1)
	require.Equal(t, "RESPONSE", sent[0].MessagingType)
	require.Equal(t, "555000111", sent[0].To)
	require.Equal(t, http.StatusOK, w.post(fb, metatest.Delivered(fbPage, "555000111", sent[0].ID), fbSecret))
	waitFor(t, "delivered", func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND delivery_status = 'delivered'`, msg.ID) == 1
	})

	// A customer's file, read from the link in the webhook.
	w.fake.AddFile("photo.png", []byte("\x89PNG\r\n\x1a\n0000"))
	require.Equal(t, http.StatusOK, w.post(fb, metatest.Inbound(fbPage, metatest.Message{From: "555000111", MID: "m_in_2",
		FileURL: w.fakeURL + "/files/photo.png", FileType: "image"}), fbSecret))
	w.settle()
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND content_type = 'image'`, conv))

	// Instagram: a contact without a real name gets the handle.
	require.Equal(t, http.StatusOK, w.post(ig, metatest.Inbound(igAcct, metatest.Message{From: "666000222", MID: "m_ig_1", Text: "hola"}), fbSecret))
	w.settle()
	waitFor(t, "instagram profile", func() bool {
		return w.e.Count(`SELECT count(*) FROM contacts c JOIN contact_identities i ON i.contact_id = c.id
			WHERE i.external_id = '666000222' AND c.name = 'Luis'`) == 1
	})
	igConv := w.conversation("666000222")
	long := strings.Repeat("a", 1001)
	require.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+igConv+"/messages", sendBody("c-2", long)).Code)

	// The window: 25 hours after the customer's last message, no free text.
	_, err = w.e.DB.Pool.Exec(ctx, `UPDATE contact_identities SET last_inbound_at = now() - interval '25 hours' WHERE external_id = '555000111'`)
	require.NoError(t, err)
	require.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages", sendBody("c-3", "¿Sigue ahí?")).Code)

	// A token Meta no longer takes: the send fails with 190 and the connection says so.
	_, err = w.e.DB.Pool.Exec(ctx, `UPDATE contact_identities SET last_inbound_at = now() WHERE external_id = '555000111'`)
	require.NoError(t, err)
	w.fake.RefuseToken(fbPage.Token)
	failed := testkit.Decode[msgBody](t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages", sendBody("c-4", "Hola")), http.StatusCreated)
	waitFor(t, "failed", func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND delivery_status = 'failed' AND failure_code = '190'`, failed.ID) == 1
	})
	got := testkit.Decode[metaInbox](t, w.admin.Do(http.MethodGet, "/api/v1/inboxes/"+fb.ID, ""), http.StatusOK)
	require.Equal(t, "invalid", got.Connection.CredentialsState)
}

// Spec 0051 §5.4 and §5.3: the echo of omni's own reply changes nothing, a message the team
// wrote in Meta's app shows up as the channel's without reopening the window, and a message
// the contact deleted loses its text.
func TestMeta_EchoesAndDeletedMessages(t *testing.T) {
	w := newMeta(t)
	ctx := context.Background()
	fb := w.create("messenger", fbPage)

	at := time.Now().Add(-time.Hour)
	require.Equal(t, http.StatusOK, w.post(fb, metatest.Inbound(fbPage, metatest.Message{From: "555000111", MID: "m_in_1", Text: "Hola", At: at}), fbSecret))
	w.settle()
	conv := w.conversation("555000111")
	inbound := func() time.Time {
		var t0 time.Time
		require.NoError(t, w.e.DB.Pool.QueryRow(ctx, `SELECT last_inbound_at FROM contact_identities WHERE external_id = '555000111'`).Scan(&t0))
		return t0
	}
	window := inbound()

	// omni's reply carries its id; Meta's echo of it is omni's own.
	msg := testkit.Decode[msgBody](t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages", sendBody("c-1", "Sí, ¿qué buscas?")), http.StatusCreated)
	waitFor(t, "sent", func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND delivery_status = 'sent'`, msg.ID) == 1
	})
	sent := w.fake.Sent()
	require.Len(t, sent, 1)
	require.Equal(t, "omni:"+msg.ID, sent[0].Metadata)
	require.Equal(t, http.StatusOK, w.post(fb, metatest.Echo(fbPage, "555000111", sent[0].ID, sent[0].Text, sent[0].Metadata, time.Now()), fbSecret))
	// The same echo without metadata is still known by its stored id.
	require.Equal(t, http.StatusOK, w.post(fb, metatest.Echo(fbPage, "555000111", sent[0].ID, sent[0].Text, "", time.Now().Add(time.Second)), fbSecret))
	w.settle()
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND direction = 'outgoing'`, conv))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND outcome = 'own_echo'`, w.tenant))

	// The team answers from Meta's app: stored once as the channel's, already sent.
	echo := metatest.Echo(fbPage, "555000111", "m_app_1", "Te escribo desde el celular", "", time.Now().Add(-3*time.Minute))
	for range 2 {
		require.Equal(t, http.StatusOK, w.post(fb, echo, fbSecret))
	}
	w.settle()
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND sender_type = 'channel'
		AND direction = 'outgoing' AND delivery_status = 'sent' AND sender_id IS NULL AND body = 'Te escribo desde el celular'`, conv))
	require.True(t, inbound().Equal(window), "an echo does not open the reply window")

	// A message from Meta's app to someone who never wrote starts a conversation.
	require.Equal(t, http.StatusOK, w.post(fb, metatest.Echo(fbPage, "777000333", "m_app_2", "Hola, te escribe Tienda Sol", "", time.Now().Add(-3*time.Minute)), fbSecret))
	w.settle()
	other := w.conversation("777000333")
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND sender_type = 'channel'`, other))

	// The contact deletes their message: it stays, without its text.
	require.Equal(t, http.StatusOK, w.post(fb, metatest.Deleted(fbPage, "555000111", "m_in_1"), fbSecret))
	w.settle()
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND provider_message_id = 'm_in_1'
		AND content_type = 'deleted' AND body = '' AND deleted_by_contact AND deleted_at IS NOT NULL`, conv))
	// What it said stays for administrators only (spec 0055 §5).
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM message_versions v JOIN messages m ON m.id = v.message_id
		WHERE m.conversation_id = $1 AND m.provider_message_id = 'm_in_1' AND v.retracted AND v.body <> ''`, conv))
}

// Spec 0051 §5.2 and §5.5: with the human agent tag a person answers up to 7 days after the
// customer's last message (rules and the assistant still can't), and the company's heart
// reaches an Instagram customer.
func TestMeta_HumanAgentTagAndInstagramReactions(t *testing.T) {
	w := newMeta(t)
	ctx := context.Background()
	fb := w.create("messenger", fbPage)
	require.Equal(t, http.StatusOK, w.post(fb, metatest.Inbound(fbPage, metatest.Message{From: "555000111", MID: "m_in_1", Text: "Hola"}), fbSecret))
	w.settle()
	conv := w.conversation("555000111")
	_, err := w.e.DB.Pool.Exec(ctx, `UPDATE contact_identities SET last_inbound_at = now() - interval '2 days' WHERE external_id = '555000111'`)
	require.NoError(t, err)
	require.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages", sendBody("c-1", "¿Sigue ahí?")).Code)

	type inboxBody struct {
		Version       int  `json:"version"`
		HumanAgentTag bool `json:"human_agent_tag"`
	}
	cur := testkit.Decode[inboxBody](t, w.admin.Do(http.MethodGet, "/api/v1/inboxes/"+fb.ID, ""), http.StatusOK)
	require.False(t, cur.HumanAgentTag)
	on := testkit.Decode[inboxBody](t, w.admin.Do(http.MethodPatch, "/api/v1/inboxes/"+fb.ID,
		`{"version":`+strconv.Itoa(cur.Version)+`,"human_agent_tag":true}`), http.StatusOK)
	require.True(t, on.HumanAgentTag)

	type window struct {
		ReplyWindow struct {
			State              string     `json:"state"`
			ClosesAt           *time.Time `json:"closes_at"`
			HumanAgentClosesAt *time.Time `json:"human_agent_closes_at"`
		} `json:"reply_window"`
	}
	got := testkit.Decode[window](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv, ""), http.StatusOK)
	require.Equal(t, "open", got.ReplyWindow.State)
	require.Nil(t, got.ReplyWindow.ClosesAt)
	require.NotNil(t, got.ReplyWindow.HumanAgentClosesAt)
	require.WithinDuration(t, time.Now().Add(5*24*time.Hour), *got.ReplyWindow.HumanAgentClosesAt, time.Minute)

	msg := testkit.Decode[msgBody](t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages", sendBody("c-2", "Perdón la demora, ya está listo.")), http.StatusCreated)
	waitFor(t, "sent", func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND delivery_status = 'sent'`, msg.ID) == 1
	})
	sent := w.fake.Sent()
	require.Len(t, sent, 1)
	require.Equal(t, "MESSAGE_TAG", sent[0].MessagingType)
	require.Equal(t, "HUMAN_AGENT", sent[0].Tag)

	// Past 7 days not even a person can.
	_, err = w.e.DB.Pool.Exec(ctx, `UPDATE contact_identities SET last_inbound_at = now() - interval '8 days' WHERE external_id = '555000111'`)
	require.NoError(t, err)
	require.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages", sendBody("c-3", "Hola")).Code)

	// Instagram: a heart on the customer's message reaches Meta; another emoji is refused there.
	ig := w.create("instagram", igAcct)
	require.Equal(t, http.StatusOK, w.post(ig, metatest.Inbound(igAcct, metatest.Message{From: "666000222", MID: "m_ig_1", Text: "Me encantó"}), fbSecret))
	w.settle()
	igConv := w.conversation("666000222")
	var mid string
	require.NoError(t, w.e.DB.Pool.QueryRow(ctx, `SELECT id::text FROM messages WHERE provider_message_id = 'm_ig_1'`).Scan(&mid))
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/conversations/"+igConv+"/messages/"+mid+"/reaction", `{"emoji":"\u2764\ufe0f"}`).Code)
	waitFor(t, "reaction sent", func() bool {
		r := w.fake.Reactions()
		return len(r) == 1 && r[0].MID == "m_ig_1" && r[0].Love && r[0].To == "666000222"
	})
}
