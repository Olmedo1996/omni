//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp/whatsapptest"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// Fake Meta values. Tokens are built at run time so that secret scanners do not take them
// for real ones.
var (
	waToken    = "EAAfake" + strings.Repeat("1", 24)
	waToken2   = "EAAfake" + strings.Repeat("2", 24)
	waSecret   = "fakeappsecret" + strings.Repeat("0", 10)
	waNumber   = whatsapptest.Number{PhoneNumberID: "200000000000001", BusinessAccountID: "100000000000001", DisplayPhoneNumber: "+54 11 5555-0001", VerifiedName: "Acme"}
	waNumberB  = whatsapptest.Number{PhoneNumberID: "200000000000002", BusinessAccountID: "100000000000002", DisplayPhoneNumber: "+54 11 5555-0002", VerifiedName: "Beta"}
	waTemplate = whatsapptest.Template{Name: "order_ready", Language: "es", Category: "UTILITY", Body: "Hola {{1}}, tu pedido {{2}} está listo."}
)

type waInbox struct {
	ID         string `json:"id"`
	Connection struct {
		ExternalID       string            `json:"external_id"`
		Config           map[string]string `json:"config"`
		WebhookURL       string            `json:"webhook_url"`
		VerifyToken      string            `json:"verify_token"`
		CredentialsState string            `json:"credentials_state"`
	} `json:"connection"`
}

type waConv struct {
	ID          string `json:"id"`
	ReplyWindow struct {
		State    string    `json:"state"`
		ClosesAt time.Time `json:"closes_at"`
	} `json:"reply_window"`
	Channel struct {
		Templates     bool `json:"templates"`
		MaxTextLength int  `json:"max_text_length"`
	} `json:"channel"`
}

// waEnv is the whole API and a worker against a fake Meta, with one WhatsApp inbox.
type waEnv struct {
	t      *testing.T
	e      *testkit.Env
	meta   *whatsapptest.Meta
	omni   *httptest.Server
	admin  *testkit.Client
	tenant uuid.UUID
	inbox  waInbox
	hook   string // webhook URL at omni
}

func newWhatsApp(t *testing.T, opts ...func(*config.Config)) *waEnv {
	t.Helper()
	meta := whatsapptest.New([]string{waToken, waToken2}, waNumber, waNumberB)
	meta.SetTemplates(waTemplate)
	metaSrv := httptest.NewServer(meta)
	t.Cleanup(metaSrv.Close)
	e := testkit.New(t, func(c *config.Config) {
		c.WhatsApp = config.WhatsApp{Enabled: true, GraphBaseURL: metaSrv.URL}
		for _, o := range opts {
			o(c)
		}
	})
	e.WithWorker()
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	admin.Activate(tenant)
	w := &waEnv{t: t, e: e, meta: meta, admin: admin, tenant: tenant}
	w.inbox = w.connect(admin, waNumber, waToken)
	w.omni = httptest.NewServer(e.Handler)
	t.Cleanup(w.omni.Close)
	w.hook = w.omni.URL + webhookPath(t, w.inbox.Connection.WebhookURL)
	return w
}

func (w *waEnv) connect(admin *testkit.Client, n whatsapptest.Number, token string) waInbox {
	w.t.Helper()
	body, err := json.Marshal(map[string]any{
		"provider": "whatsapp", "name": "WhatsApp " + n.VerifiedName,
		"config":      map[string]string{"phone_number_id": n.PhoneNumberID, "business_account_id": n.BusinessAccountID},
		"credentials": map[string]string{"access_token": token, "app_secret": waSecret},
	})
	require.NoError(w.t, err)
	return testkit.Decode[waInbox](w.t, admin.Do(http.MethodPost, "/api/v1/inboxes", string(body)), http.StatusCreated)
}

func webhookPath(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(u.Path, "/webhooks/whatsapp/"), raw)
	return u.Path
}

// post sends a webhook as Meta does and waits until no receipt of the company is pending.
func (w *waEnv) post(body []byte) {
	w.t.Helper()
	status, err := whatsapptest.Post(context.Background(), w.omni.Client(), w.hook, waSecret, body)
	require.NoError(w.t, err)
	require.Equal(w.t, http.StatusOK, status)
	w.settle()
}

func (w *waEnv) settle() {
	w.t.Helper()
	waitFor(w.t, "receipts processed", func() bool {
		return w.e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND status = 'pending'`, w.tenant) == 0
	})
}

func (w *waEnv) inbound(wamid, from, text string, at time.Time) {
	w.t.Helper()
	w.post(whatsapptest.Webhook(waNumber, []whatsapptest.Inbound{{WAMID: wamid, From: from, Name: "Contacto " + from, Text: text, At: at}}, nil))
}

// conversation returns the open conversation of the contact with that WhatsApp id.
func (w *waEnv) conversation(waID string) waConv {
	w.t.Helper()
	var id string
	require.NoError(w.t, w.e.DB.Pool.QueryRow(context.Background(), `
		SELECT c.id::text FROM conversations c
		JOIN contact_identities i ON i.tenant_id = c.tenant_id AND i.contact_id = c.contact_id
		WHERE c.tenant_id = $1 AND i.external_id = $2`, w.tenant, waID).Scan(&id))
	return testkit.Decode[waConv](w.t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+id, ""), http.StatusOK)
}

func (w *waEnv) send(conv, body string) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages", body)
}

func (w *waEnv) waitDelivery(msgID, state string) {
	w.t.Helper()
	waitFor(w.t, "message "+state, func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND delivery_status = $2`, msgID, state) == 1
	})
}

func (w *waEnv) credentials() (string, int) {
	w.t.Helper()
	var (
		state   string
		version int
	)
	require.NoError(w.t, w.e.DB.Pool.QueryRow(context.Background(), `
		SELECT c.credentials_state, c.credentials_version FROM channel_connections c
		JOIN inboxes i ON i.connection_id = c.id WHERE i.id = $1`, w.inbox.ID).Scan(&state, &version))
	return state, version
}

func sendBody(clientID, text string) string {
	return `{"kind":"message","body":"` + text + `","client_message_id":"` + clientID + `"}`
}

// Spec 0020 §11 through the whole stack with a fake Meta: connect with verification,
// handshake, the same webhook ten times, reply, delivery states out of order, the reply
// window, templates, an unsupported message replaced by its real content, an album that
// opens one conversation and an event addressed to another number.
func TestWhatsApp_EndToEnd(t *testing.T) {
	w := newWhatsApp(t)
	ctx := context.Background()

	// The connection was verified at Meta and shows the number; the admin sees the verify
	// token, which is the token of the webhook URL.
	c := w.inbox.Connection
	require.Equal(t, waNumber.PhoneNumberID, c.ExternalID)
	require.Equal(t, waNumber.DisplayPhoneNumber, c.Config["display_phone_number"])
	require.Equal(t, "ok", c.CredentialsState)
	require.NotEmpty(t, c.VerifyToken)
	require.True(t, strings.HasSuffix(w.hook, "/"+c.VerifyToken))
	// A token Meta does not take is refused at creation.
	require.Equal(t, http.StatusBadRequest/100, w.admin.Do(http.MethodPost, "/api/v1/inboxes",
		`{"provider":"whatsapp","name":"x","config":{"phone_number_id":"200000000000001","business_account_id":"100000000000001"},"credentials":{"access_token":"EAAbad`+strings.Repeat("9", 24)+`","app_secret":"`+waSecret+`"}}`).Code/100)

	// Meta's subscription check echoes the challenge only with the right verify token.
	handshake := func(token string) (int, string) {
		resp, err := w.omni.Client().Get(w.hook + "?hub.mode=subscribe&hub.verify_token=" + url.QueryEscape(token) + "&hub.challenge=abc123")
		require.NoError(t, err)
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	status, body := handshake(c.VerifyToken)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "abc123", body)
	status, _ = handshake("wrong")
	require.NotEqual(t, http.StatusOK, status)

	// The same webhook ten times in parallel: one message.
	now := time.Now().UTC().Truncate(time.Second)
	first := whatsapptest.Webhook(waNumber, []whatsapptest.Inbound{{WAMID: "wamid.IN1", From: "5491100000001", Name: "Ana", Text: "hola", At: now}}, nil)
	var wg sync.WaitGroup
	codes := make([]int, 10)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i], _ = whatsapptest.Post(ctx, w.omni.Client(), w.hook, waSecret, first)
		}(i)
	}
	wg.Wait()
	for _, code := range codes {
		require.Equal(t, http.StatusOK, code)
	}
	w.settle()
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND provider_message_id = 'wamid.IN1'`, w.tenant))
	// A body with a wrong signature is refused and stores nothing.
	code, err := whatsapptest.Post(ctx, w.omni.Client(), w.hook, "anothersecret0000000000", first)
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, code)

	// The window is open after the contact wrote; a reply goes to Meta by phone id.
	ana := w.conversation("5491100000001")
	require.Equal(t, "open", ana.ReplyWindow.State)
	require.WithinDuration(t, now.Add(24*time.Hour), ana.ReplyWindow.ClosesAt, time.Second)
	require.True(t, ana.Channel.Templates)
	require.Equal(t, 4096, ana.Channel.MaxTextLength)
	reply := testkit.Decode[msgBody](t, w.send(ana.ID, sendBody("c-1", "buenas")), http.StatusCreated)
	w.waitDelivery(reply.ID, "sent")
	sent := w.meta.Sent()
	require.Len(t, sent, 1)
	require.Equal(t, whatsapptest.Sent{ID: sent[0].ID, PhoneNumberID: waNumber.PhoneNumberID, Token: waToken,
		To: "5491100000001", Type: "text", Text: "buenas"}, sent[0])
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND provider_message_id = $2`, reply.ID, sent[0].ID))

	// read before delivered: it stays read.
	w.post(whatsapptest.Webhook(waNumber, nil, []whatsapptest.Status{{WAMID: sent[0].ID, State: "read", To: "5491100000001", At: now}}))
	w.post(whatsapptest.Webhook(waNumber, nil, []whatsapptest.Status{{WAMID: sent[0].ID, State: "delivered", To: "5491100000001", At: now}}))
	w.waitDelivery(reply.ID, "read")

	// The catalogue of approved templates.
	page := testkit.Decode[struct {
		Items []struct {
			Name      string   `json:"name"`
			Language  string   `json:"language"`
			Body      string   `json:"body"`
			Variables []string `json:"variables"`
		} `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/inboxes/"+w.inbox.ID+"/templates", ""), http.StatusOK)
	require.Len(t, page.Items, 1)
	require.Equal(t, "order_ready", page.Items[0].Name)
	require.Equal(t, []string{"1", "2"}, page.Items[0].Variables)

	// A contact who wrote 25 hours ago: free text is refused, a template goes.
	w.inbound("wamid.IN2", "5491100000002", "¿sigue en pie?", now.Add(-25*time.Hour))
	beto := w.conversation("5491100000002")
	require.Equal(t, "closed", beto.ReplyWindow.State)
	require.Equal(t, "reply_window_closed", testkit.Code(t, w.send(beto.ID, sendBody("c-2", "hola")), http.StatusUnprocessableEntity))
	require.Equal(t, "template_not_found", testkit.Code(t, w.send(beto.ID,
		`{"kind":"template","client_message_id":"c-3","template":{"name":"nope","language":"es"}}`), http.StatusUnprocessableEntity))
	require.Equal(t, "template_variables", testkit.Code(t, w.send(beto.ID,
		`{"kind":"template","client_message_id":"c-4","template":{"name":"order_ready","language":"es","variables":{"1":"Beto"}}}`), http.StatusUnprocessableEntity))
	tpl := testkit.Decode[msgBody](t, w.send(beto.ID,
		`{"kind":"template","client_message_id":"c-5","template":{"name":"order_ready","language":"es","variables":{"1":"Beto","2":"A-17"}}}`), http.StatusCreated)
	require.Equal(t, "Hola Beto, tu pedido A-17 está listo.", tpl.Body)
	w.waitDelivery(tpl.ID, "sent")
	sent = w.meta.Sent()
	require.Len(t, sent, 2)
	require.Equal(t, "template", sent[1].Type)
	require.Equal(t, "order_ready", sent[1].Template)
	require.Equal(t, "es", sent[1].Language)
	require.Equal(t, map[string]string{"1": "Beto", "2": "A-17"}, sent[1].Variables)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND content_type = 'template'
		AND template_name = 'order_ready' AND template_language = 'es'`, tpl.ID))

	// Meta first gives a message as unsupported, then resends the same wamid with its
	// content: one message, now with the content.
	w.post(whatsapptest.Webhook(waNumber, []whatsapptest.Inbound{{WAMID: "wamid.U1", From: "5491100000001", Type: "unsupported", At: now}}, nil))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND provider_message_id = 'wamid.U1' AND content_type = 'unsupported'`, w.tenant))
	w.inbound("wamid.U1", "5491100000001", "ahora sí", now)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND provider_message_id = 'wamid.U1'`, w.tenant))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND provider_message_id = 'wamid.U1'
		AND content_type = 'text' AND body = 'ahora sí'`, w.tenant))

	// An album of 5 images as the first contact of someone new, each image in its own
	// webhook, all at once: one conversation.
	for i := range 5 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			b := whatsapptest.Webhook(waNumber, []whatsapptest.Inbound{{WAMID: "wamid.IMG" + strconv.Itoa(i), From: "5491100000003",
				Name: "Caro", Type: "image", Caption: "foto " + strconv.Itoa(i), At: now}}, nil)
			codes[i], _ = whatsapptest.Post(ctx, w.omni.Client(), w.hook, waSecret, b)
		}(i)
	}
	wg.Wait()
	w.settle()
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations c JOIN contact_identities i
		ON i.tenant_id = c.tenant_id AND i.contact_id = c.contact_id WHERE c.tenant_id = $1 AND i.external_id = '5491100000003'`, w.tenant))
	require.Equal(t, 5, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND content_type = 'image'`, w.tenant))
	// Without a bucket the files are recorded, never downloaded (spec 0029 §5.1). The fetch
	// jobs run after the receipts, so wait for them.
	waitFor(t, "fetch jobs failed the files", func() bool {
		return w.e.Count(`SELECT count(*) FROM attachments WHERE tenant_id = $1
			AND status = 'failed' AND failure_reason = 'unavailable'`, w.tenant) == 5
	})

	// An event for another number on this connection's URL is dropped: nothing in this
	// company and nothing in the company that owns that number.
	tenantB := w.e.Company("Beta", nil)
	adminB := w.e.Login(mustUser(w.e, "admin-b@example.com", tenantB, "admin"))
	adminB.Activate(tenantB)
	w.connect(adminB, waNumberB, waToken2)
	before := w.e.Count(`SELECT count(*) FROM messages`)
	w.post(whatsapptest.Webhook(waNumberB, []whatsapptest.Inbound{{WAMID: "wamid.FOREIGN", From: "5491100000009", Text: "x", At: now}}, nil))
	require.Equal(t, before, w.e.Count(`SELECT count(*) FROM messages`))
	require.Zero(t, w.e.Count(`SELECT count(*) FROM contact_identities WHERE external_id = '5491100000009'`))

	// Nothing of the token, the secret or the content reached a log.
	logs := w.e.Logs.String()
	for _, secret := range []string{waToken, waSecret, "buenas", "ahora sí", "A-17"} {
		require.NotContains(t, logs, secret)
	}
}

// Spec 0020 §11: five sends at once while Meta refuses the token (190) mark the
// credentials invalid once; every message fails; a template cannot be prepared; new
// credentials make the connection usable again.
func TestWhatsApp_TokenRejectedMarksInvalidOnce(t *testing.T) {
	w := newWhatsApp(t)
	now := time.Now().UTC().Truncate(time.Second)
	w.inbound("wamid.IN1", "5491100000001", "hola", now)
	ana := w.conversation("5491100000001")

	w.meta.AcceptToken(waToken, false)
	ids := make([]string, 5)
	var wg sync.WaitGroup
	recs := make([]*httptest.ResponseRecorder, 5)
	for i := range recs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			recs[i] = w.admin.Do(http.MethodPost, "/api/v1/conversations/"+ana.ID+"/messages", sendBody("c-"+strconv.Itoa(i), "m"+strconv.Itoa(i)))
		}(i)
	}
	wg.Wait()
	for i, rec := range recs {
		ids[i] = testkit.Decode[msgBody](t, rec, http.StatusCreated).ID
	}
	for _, id := range ids {
		w.waitDelivery(id, "failed")
	}
	require.Equal(t, 5, w.e.Count(`SELECT count(*) FROM messages WHERE id = ANY($1::uuid[]) AND failure_code IN ('190', 'credentials_invalid')`, ids))
	require.GreaterOrEqual(t, w.e.Count(`SELECT count(*) FROM messages WHERE id = ANY($1::uuid[]) AND failure_code = '190'`, ids), 1)
	state, version := w.credentials()
	require.Equal(t, "invalid", state)
	require.Equal(t, 1, version)
	require.Equal(t, 1, strings.Count(w.e.Logs.String(), `"event":"connection.credentials_invalid"`), "marked once")

	in := testkit.Decode[waInbox](t, w.admin.Do(http.MethodGet, "/api/v1/inboxes/"+w.inbox.ID, ""), http.StatusOK)
	require.Equal(t, "invalid", in.Connection.CredentialsState)
	require.Equal(t, "credentials_invalid", testkit.Code(t, w.send(ana.ID,
		`{"kind":"template","client_message_id":"c-t","template":{"name":"order_ready","language":"es","variables":{"1":"Ana","2":"A-1"}}}`), http.StatusConflict))

	// New credentials: verified at Meta, valid again, and the next reply goes with them.
	rec := w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox.ID+"/credentials",
		`{"credentials":{"access_token":"`+waToken2+`","app_secret":"`+waSecret+`"}}`)
	in = testkit.Decode[waInbox](t, rec, http.StatusOK)
	require.Equal(t, "ok", in.Connection.CredentialsState)
	state, version = w.credentials()
	require.Equal(t, "ok", state)
	require.Equal(t, 2, version)
	again := testkit.Decode[msgBody](t, w.send(ana.ID, sendBody("c-after", "de nuevo")), http.StatusCreated)
	w.waitDelivery(again.ID, "sent")
	sent := w.meta.Sent()
	require.Equal(t, waToken2, sent[len(sent)-1].Token)
}

// Spec 0020 §11: the token is replaced while Meta is refusing the old one; the late refusal
// of the old token does not invalidate the new one.
func TestWhatsApp_TokenChangedDuringRejectionStaysValid(t *testing.T) {
	w := newWhatsApp(t)
	now := time.Now().UTC().Truncate(time.Second)
	w.inbound("wamid.IN1", "5491100000001", "hola", now)
	ana := w.conversation("5491100000001")

	w.meta.AcceptToken(waToken, false)
	var (
		once     sync.Once
		replaced = make(chan int, 1)
	)
	w.meta.BeforeSendAnswer(func(token, _ string) {
		if token != waToken {
			return
		}
		once.Do(func() {
			// The admin saves a new token while the refusal of the old one is on its way.
			rec := w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox.ID+"/credentials",
				`{"credentials":{"access_token":"`+waToken2+`","app_secret":"`+waSecret+`"}}`)
			replaced <- rec.Code
		})
	})
	msg := testkit.Decode[msgBody](t, w.send(ana.ID, sendBody("c-1", "hola")), http.StatusCreated)
	w.waitDelivery(msg.ID, "failed")
	require.Equal(t, http.StatusOK, <-replaced)
	state, version := w.credentials()
	require.Equal(t, "ok", state, "the refusal was for the old version")
	require.Equal(t, 2, version)
	require.Zero(t, strings.Count(w.e.Logs.String(), `"event":"connection.credentials_invalid"`))
}

// Spec 0020 §11: Meta's delivery state can arrive before the send has stored the wamid; it
// is tried again and applied once the wamid is there.
func TestWhatsApp_StatusBeforeWAMIDIsAppliedLater(t *testing.T) {
	w := newWhatsApp(t)
	now := time.Now().UTC().Truncate(time.Second)
	w.inbound("wamid.IN1", "5491100000001", "hola", now)
	ana := w.conversation("5491100000001")

	var once sync.Once
	w.meta.BeforeSendAnswer(func(_, wamid string) {
		once.Do(func() {
			body := whatsapptest.Webhook(waNumber, nil, []whatsapptest.Status{{WAMID: wamid, State: "delivered", To: "5491100000001", At: time.Now()}})
			_, _ = whatsapptest.Post(context.Background(), w.omni.Client(), w.hook, waSecret, body)
			// Let the worker see it first: it finds no message with that wamid yet.
			deadline := time.Now().Add(10 * time.Second)
			for time.Now().Before(deadline) && w.e.Count(`SELECT count(*) FROM river_job
				WHERE kind = 'channels.process_receipt' AND state = 'scheduled'`) == 0 {
				time.Sleep(50 * time.Millisecond)
			}
		})
	})
	msg := testkit.Decode[msgBody](t, w.send(ana.ID, sendBody("c-1", "hola")), http.StatusCreated)
	require.Eventually(t, func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND delivery_status = 'delivered'`, msg.ID) == 1
	}, 90*time.Second, 200*time.Millisecond, "delivered after the retry")
}
