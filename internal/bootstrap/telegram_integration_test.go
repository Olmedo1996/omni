//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/telegram"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram/telegramtest"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// The token is built at run time so that secret scanners do not take it for a real one.
var tgBot = telegramtest.Bot{ID: 7100000001, Token: telegramtest.Token(7100000001, "AAHfake"+strings.Repeat("t", 30)),
	Username: "acme_soporte_bot", FirstName: "Acme Soporte"}

type tgInbox struct {
	ID         string `json:"id"`
	Connection struct {
		ExternalID       string            `json:"external_id"`
		Config           map[string]string `json:"config"`
		WebhookURL       string            `json:"webhook_url"`
		CredentialsState string            `json:"credentials_state"`
		Registration     *struct {
			State string `json:"state"`
			Code  string `json:"code"`
		} `json:"webhook_registration"`
	} `json:"connection"`
}

type tgEnv struct {
	t      *testing.T
	e      *testkit.Env
	tg     *telegramtest.Telegram
	omni   *httptest.Server
	admin  *testkit.Client
	tenant uuid.UUID
	inbox  tgInbox
}

func newTelegram(t *testing.T) *tgEnv {
	t.Helper()
	tg := telegramtest.New(tgBot)
	tgSrv := httptest.NewServer(tg)
	t.Cleanup(tgSrv.Close)
	e := testkit.New(t, func(c *config.Config) {
		c.Telegram = config.Telegram{Enabled: true, APIBaseURL: tgSrv.URL}
	})
	e.WithWorker()
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	admin.Activate(tenant)
	w := &tgEnv{t: t, e: e, tg: tg, admin: admin, tenant: tenant}
	body, err := json.Marshal(map[string]any{"provider": "telegram", "name": "Telegram", "config": map[string]string{},
		"credentials": map[string]string{"bot_token": tgBot.Token}})
	require.NoError(t, err)
	w.inbox = testkit.Decode[tgInbox](t, admin.Do(http.MethodPost, "/api/v1/inboxes", string(body)), http.StatusCreated)
	w.omni = httptest.NewServer(e.Handler)
	t.Cleanup(w.omni.Close)
	return w
}

// deliver posts an update as Telegram does: to the URL the bot registered (on the test
// server) with the secret it registered. It returns omni's status.
func (w *tgEnv) deliver(update []byte, secret string) int {
	w.t.Helper()
	h, ok := w.tg.Webhook(tgBot.ID)
	require.True(w.t, ok, "the bot has a webhook")
	u, err := url.Parse(h.URL)
	require.NoError(w.t, err)
	if secret == "" {
		secret = h.Secret
	}
	code, err := telegramtest.Post(context.Background(), w.omni.Client(), w.omni.URL+u.Path, secret, update)
	require.NoError(w.t, err)
	return code
}

func (w *tgEnv) settle() {
	w.t.Helper()
	waitFor(w.t, "receipts processed", func() bool {
		return w.e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND status = 'pending'`, w.tenant) == 0
	})
}

func (w *tgEnv) conversation(contactRef string) string {
	w.t.Helper()
	var id string
	require.NoError(w.t, w.e.DB.Pool.QueryRow(context.Background(), `
		SELECT c.id::text FROM conversations c
		JOIN contact_identities i ON i.tenant_id = c.tenant_id AND i.contact_id = c.contact_id
		WHERE c.tenant_id = $1 AND i.external_id = $2`, w.tenant, contactRef).Scan(&id))
	return id
}

func (w *tgEnv) send(conv, clientID, text string) msgBody {
	w.t.Helper()
	return testkit.Decode[msgBody](w.t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages",
		sendBody(clientID, text)), http.StatusCreated)
}

func (w *tgEnv) waitDelivery(msgID, state string) {
	w.t.Helper()
	waitFor(w.t, "message "+state, func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND delivery_status = $2`, msgID, state) == 1
	})
}

// Spec 0021 §11 through the whole stack with a fake Telegram: connect with getMe and
// setWebhook, the secret header, the same update ten times, a group message dropped, a
// reply in plain text and the failures of a blocked chat.
func TestTelegram_EndToEnd(t *testing.T) {
	w := newTelegram(t)
	ana := telegramtest.From{ID: 4200000001, FirstName: "Ana", LastName: "Paz"}

	// Connected: the bot id is the account, getMe filled the username, and omni registered
	// the webhook itself, with a secret and only for messages.
	c := w.inbox.Connection
	require.Equal(t, "7100000001", c.ExternalID)
	require.Equal(t, "acme_soporte_bot", c.Config["bot_username"])
	require.NotNil(t, c.Registration)
	require.Equal(t, "registered", c.Registration.State)
	h, ok := w.tg.Webhook(tgBot.ID)
	require.True(t, ok)
	require.Equal(t, c.WebhookURL, h.URL)
	require.True(t, strings.Contains(h.URL, "/webhooks/telegram/"), h.URL)
	require.Regexp(t, `^[A-Za-z0-9_-]{43}$`, h.Secret)
	require.Equal(t, telegram.AllowedUpdates, h.AllowedUpdates)

	// Without the secret, or with another one, nothing is stored.
	first := w.tg.Message(ana, "hola, necesito ayuda", nil)
	require.Equal(t, http.StatusUnauthorized, w.deliver(first, "wrong-secret"))
	require.Zero(t, w.e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1`, w.tenant))

	// Telegram retries: the same update ten times at once is one message.
	var wg sync.WaitGroup
	codes := make([]int, 10)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i] = w.deliver(first, "")
		}(i)
	}
	wg.Wait()
	for _, code := range codes {
		require.Equal(t, http.StatusOK, code)
	}
	w.settle()
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND direction = 'incoming'`, w.tenant))
	var name *string
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT name FROM contacts WHERE tenant_id = $1`, w.tenant).Scan(&name))
	require.NotNil(t, name)
	require.Equal(t, "Ana Paz", *name)

	// A photo with a caption arrives as an image card.
	require.Equal(t, http.StatusOK, w.deliver(w.tg.Message(ana, "", map[string]any{
		"photo": []any{map[string]any{"file_id": "p1"}}, "caption": "la factura"}), ""))
	w.settle()
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND content_type = 'image' AND body = 'la factura'`, w.tenant))

	// A message in a group the bot is in is not a conversation.
	group := []byte(`{"update_id":900,"message":{"message_id":5,"date":1765000000,"text":"hola grupo",` +
		`"from":{"id":4200000002,"is_bot":false,"first_name":"Beto"},"chat":{"id":-1001,"type":"supergroup","title":"G"}}}`)
	require.Equal(t, http.StatusOK, w.deliver(group, ""))
	w.settle()
	require.Equal(t, 2, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND direction = 'incoming'`, w.tenant))

	// The reply goes as plain text without a link preview, and keeps Telegram's id.
	conv := w.conversation("4200000001")
	reply := w.send(conv, "c-1", "Hola Ana, *ya* lo vemos: https://acme.example/estado")
	w.waitDelivery(reply.ID, "sent")
	sent := w.tg.Sent()
	require.Len(t, sent, 1)
	require.Equal(t, telegramtest.Sent{BotID: tgBot.ID, ChatID: ana.ID, MessageID: sent[0].MessageID,
		Text: "Hola Ana, *ya* lo vemos: https://acme.example/estado", Method: "sendMessage"}, sent[0])
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND provider_message_id = $2`,
		reply.ID, "4200000001:"+itoa64(sent[0].MessageID)))

	// Ana blocks the bot: the message fails with "blocked", nothing is retried.
	w.tg.Block(ana.ID, true)
	blocked := w.send(conv, "c-2", "¿seguís ahí?")
	w.waitDelivery(blocked.ID, "failed")
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND failure_code = 'blocked'`, blocked.ID))
	w.tg.Block(ana.ID, false)

	// Telegram down for a moment: retried, then sent.
	w.tg.FailSends(1)
	later := w.send(conv, "c-3", "ahora sí")
	w.waitDelivery(later.ID, "sent")

	// Nothing of the token, the secret or the content reached a log.
	logs := w.e.Logs.String()
	for _, secret := range []string{tgBot.Token, h.Secret, "necesito ayuda", "seguís ahí", "la factura"} {
		require.NotContains(t, logs, secret)
	}
}

// Spec 0021 §4 and §5.1: a token revoked in BotFather marks the credentials invalid; the
// new token makes them valid and registers the webhook again with a new secret; a URL
// Telegram refuses is shown and can be retried.
func TestTelegram_TokenRotationAndRegistrationRetry(t *testing.T) {
	w := newTelegram(t)
	ana := telegramtest.From{ID: 4200000001, FirstName: "Ana"}
	require.Equal(t, http.StatusOK, w.deliver(w.tg.Message(ana, "hola", nil), ""))
	w.settle()
	conv := w.conversation("4200000001")
	oldHook, _ := w.tg.Webhook(tgBot.ID)

	w.tg.Revoke(tgBot.Token, true)
	msg := w.send(conv, "c-1", "hola")
	w.waitDelivery(msg.ID, "failed")
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND failure_code = 'credentials_invalid'`, msg.ID))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM channel_connections WHERE tenant_id = $1 AND credentials_state = 'invalid'`, w.tenant))

	// BotFather gives the token back (same bot): replacing it registers the webhook again.
	w.tg.Revoke(tgBot.Token, false)
	v := testkit.Decode[tgInbox](t, w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox.ID+"/credentials",
		`{"credentials":{"bot_token":"`+tgBot.Token+`"}}`), http.StatusOK)
	require.Equal(t, "ok", v.Connection.CredentialsState)
	require.Equal(t, "registered", v.Connection.Registration.State)
	newHook, _ := w.tg.Webhook(tgBot.ID)
	require.NotEqual(t, oldHook.Secret, newHook.Secret, "a new secret with the new credentials")
	require.Equal(t, http.StatusUnauthorized, w.deliver(w.tg.Message(ana, "x", nil), oldHook.Secret))
	require.Equal(t, http.StatusOK, w.deliver(w.tg.Message(ana, "y", nil), ""))

	// Another bot's token is not a replacement.
	require.Equal(t, "external_id_mismatch", testkit.Code(t, w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox.ID+"/credentials",
		`{"credentials":{"bot_token":"`+telegramtest.Token(7100000002, "AAHfake"+strings.Repeat("u", 30))+`"}}`), http.StatusUnprocessableEntity))

	// Telegram refuses the URL: the answer says so, and a retry registers it.
	w.tg.RefuseWebhooks(true)
	v = testkit.Decode[tgInbox](t, w.admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox.ID+"/webhook-registration", ""), http.StatusOK)
	require.Equal(t, "failed", v.Connection.Registration.State)
	require.Equal(t, "url_rejected", v.Connection.Registration.Code)
	got := testkit.Decode[tgInbox](t, w.admin.Do(http.MethodGet, "/api/v1/inboxes/"+w.inbox.ID, ""), http.StatusOK)
	require.Equal(t, "url_rejected", got.Connection.Registration.Code, "the state is stored")
	w.tg.RefuseWebhooks(false)
	v = testkit.Decode[tgInbox](t, w.admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox.ID+"/webhook-registration", ""), http.StatusOK)
	require.Equal(t, "registered", v.Connection.Registration.State)

	// Disconnected: nothing to register.
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox.ID+"/disconnect", "").Code)
	require.Equal(t, "not_connected", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox.ID+"/webhook-registration", ""), http.StatusConflict))
}

func itoa64(n int64) string { return strconv.FormatInt(n, 10) }
