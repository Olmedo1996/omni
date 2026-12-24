//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/telegram/telegramtest"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp/whatsapptest"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	"github.com/Olmedo1996/omni/internal/platform/mail/mailtest"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// healthBody is GET /inboxes/{id}/health (spec 0023 §8).
type healthBody struct {
	State   string `json:"state"`
	Active  bool   `json:"active"`
	Reasons []struct {
		Code string `json:"code"`
	} `json:"reasons"`
	CheckedAt               *time.Time        `json:"checked_at"`
	Provider                map[string]string `json:"provider"`
	PreviousTokenValidUntil *time.Time        `json:"previous_token_valid_until"`
}

func (h healthBody) codes() []string {
	out := []string{}
	for _, r := range h.Reasons {
		out = append(out, r.Code)
	}
	return out
}

type rotationBody struct {
	WebhookURL         string    `json:"webhook_url"`
	PreviousValidUntil time.Time `json:"previous_valid_until"`
	Registration       *struct {
		State string `json:"state"`
	} `json:"webhook_registration"`
}

// newTelegramMail is newTelegram with a Mailpit worker instead of the plain one, so the
// health alert emails are sent (spec 0023 §7).
func newTelegramMail(t *testing.T) (*tgEnv, *mailtest.Mailpit) {
	t.Helper()
	tg := telegramtest.New(tgBot)
	tgSrv := httptest.NewServer(tg)
	t.Cleanup(tgSrv.Close)
	e := testkit.New(t, func(c *config.Config) {
		c.Telegram = config.Telegram{Enabled: true, APIBaseURL: tgSrv.URL}
	})
	mp := e.WithMailpit()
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
	return w, mp
}

func (w *tgEnv) health() healthBody {
	w.t.Helper()
	return testkit.Decode[healthBody](w.t, w.admin.Do(http.MethodGet, "/api/v1/inboxes/"+w.inbox.ID+"/health", ""), http.StatusOK)
}

// checkNow asks for a check (spec 0023 §6) after clearing the once-a-minute bound, and
// waits for an answer of the provider newer than the last one.
func (w *tgEnv) checkNow() healthBody {
	w.t.Helper()
	done := func() int {
		return w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'integrations.check_connection' AND state = 'completed'`)
	}
	before := done()
	w.e.Exec(`UPDATE connection_health SET check_requested_at = NULL WHERE tenant_id = $1`, w.tenant)
	rec := w.admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox.ID+"/health/check", "")
	require.Equal(w.t, http.StatusAccepted, rec.Code, rec.Body.String())
	// The check answers, or not, and its job completes either way.
	waitFor(w.t, "a new check", func() bool { return done() > before })
	return w.health()
}

func (w *tgEnv) rotate() rotationBody {
	w.t.Helper()
	return testkit.Decode[rotationBody](w.t, w.admin.Do(http.MethodPost,
		"/api/v1/inboxes/"+w.inbox.ID+"/connection/webhook-token/rotate", ""), http.StatusOK)
}

// deliverTo posts an update to a webhook URL of omni, as Telegram would.
func (w *tgEnv) deliverTo(webhookURL string, update []byte) int {
	w.t.Helper()
	h, ok := w.tg.Webhook(tgBot.ID)
	require.True(w.t, ok)
	u, err := url.Parse(webhookURL)
	require.NoError(w.t, err)
	code, err := telegramtest.Post(context.Background(), w.omni.Client(), w.omni.URL+u.Path, h.Secret, update)
	require.NoError(w.t, err)
	return code
}

// Spec 0023 §11: "check now" with a fake Telegram. A webhook moved elsewhere is a problem
// whose reason never shows the other URL; registering again brings it back to ok.
func TestHealth_TelegramCheckNowAndMovedWebhook(t *testing.T) {
	w := newTelegram(t)
	// Registering the webhook on creation queues a check (spec 0023 §4), and the worker may
	// finish it before this read: the state is still unknown, or already ok.
	require.Contains(t, []string{"unknown", "ok"}, w.health().State)
	waitFor(t, "the check queued by the registration", func() bool {
		return w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'integrations.check_connection' AND state = 'completed'`) > 0
	})
	require.Equal(t, "ok", w.health().State)

	h := w.checkNow()
	require.Equal(t, "ok", h.State, h.codes())
	require.Equal(t, "omni", h.Provider["webhook"])

	// Someone points the bot elsewhere with another tool.
	w.tg.MoveWebhook(tgBot.ID, "https://elsewhere.example/hook?token=secret-of-someone-else")
	rec := w.admin.Do(http.MethodGet, "/api/v1/inboxes/"+w.inbox.ID+"/health", "")
	require.NotContains(t, rec.Body.String(), "elsewhere.example")
	h = w.checkNow()
	require.Equal(t, "problem", h.State)
	require.Contains(t, h.codes(), "webhook_moved")
	require.Equal(t, "other", h.Provider["webhook"])
	body := w.admin.Do(http.MethodGet, "/api/v1/inboxes/"+w.inbox.ID+"/health", "").Body.String()
	require.NotContains(t, body, "elsewhere.example", "the other URL never reaches the API")
	require.NotContains(t, w.e.Logs.String(), "elsewhere.example", "nor a log")

	// Registering the webhook again (the button of spec 0021) fixes it.
	rec = w.admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox.ID+"/webhook-registration", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	h = w.checkNow()
	require.Equal(t, "ok", h.State, h.codes())

	// A second "check now" within the minute is refused with Retry-After.
	rec = w.admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox.ID+"/health/check", "")
	require.Equal(t, http.StatusTooManyRequests, rec.Code)
	require.Equal(t, "check_too_soon", testkit.Code(t, rec, http.StatusTooManyRequests))
	require.NotEmpty(t, rec.Header().Get("Retry-After"))
}

// Five "check now" at once: one is queued, the others are told to wait.
func TestHealth_CheckNowAtOnce(t *testing.T) {
	w := newTelegram(t)
	// The jobs of these requests: the registration on creation queued its own check.
	var lastJob int64
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(),
		`SELECT coalesce(max(id), 0) FROM river_job WHERE kind = 'integrations.check_connection'`).Scan(&lastJob))
	var wg sync.WaitGroup
	codes := make([]int, 5)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i] = w.admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox.ID+"/health/check", "").Code
		}(i)
	}
	wg.Wait()
	accepted := 0
	for _, c := range codes {
		require.Contains(t, []int{http.StatusAccepted, http.StatusTooManyRequests}, c)
		if c == http.StatusAccepted {
			accepted++
		}
	}
	require.Equal(t, 1, accepted, codes)
	// Read the health without failing inside the wait: a fatal assertion there ends only the
	// polling goroutine, so one bad answer used to hide every later good one.
	var last string
	checked := func() bool {
		rec := w.admin.Do(http.MethodGet, "/api/v1/inboxes/"+w.inbox.ID+"/health", "")
		if rec.Code != http.StatusOK {
			last = fmt.Sprintf("%d %s", rec.Code, rec.Body.String())
			return false
		}
		var h healthBody
		return json.Unmarshal(rec.Body.Bytes(), &h) == nil && h.CheckedAt != nil
	}
	if !assert.Eventually(t, checked, 30*time.Second, 50*time.Millisecond, "the check") {
		// The workers log nothing in these tests: show where the job stands, so a failure in
		// the CI says whether it never ran, failed or ran without storing the check.
		var jobs string
		require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(),
			`SELECT coalesce(string_agg(format('%s attempt=%s scheduled=%s errors=%s', state, attempt, scheduled_at, errors), '; '), 'none')
			 FROM river_job WHERE kind = 'integrations.check_connection'`).Scan(&jobs))
		t.Fatalf("no check stored; health answered %q; check jobs: %s", last, jobs)
	}
	if last != "" {
		t.Logf("the health answered %s at least once before the check", last)
	}
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'integrations.check_connection' AND id > $1`, lastJob),
		"one job for the five requests")
}

// Spec 0023 §4: a new webhook URL. The previous one keeps working until the first webhook
// on the new one; after that it is refused.
func TestHealth_RotationGrace(t *testing.T) {
	w := newTelegram(t)
	ana := telegramtest.From{ID: 4200000001, FirstName: "Ana"}
	old := w.inbox.Connection.WebhookURL

	r := w.rotate()
	require.NotEqual(t, old, r.WebhookURL)
	require.WithinDuration(t, time.Now().Add(24*time.Hour), r.PreviousValidUntil, time.Minute)
	require.NotNil(t, r.Registration)
	require.Equal(t, "registered", r.Registration.State)
	h, ok := w.tg.Webhook(tgBot.ID)
	require.True(t, ok)
	require.Equal(t, r.WebhookURL, h.URL, "Telegram now posts to the new URL")
	require.NotNil(t, w.health().PreviousTokenValidUntil)

	// An update Telegram had already sent to the old URL still counts, marked as such.
	require.Equal(t, http.StatusOK, w.deliverTo(old, w.tg.Message(ana, "en vuelo", nil)))
	w.settle()
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND via_previous_token`, w.tenant))

	// The first webhook on the new URL ends the grace period.
	require.Equal(t, http.StatusOK, w.deliverTo(r.WebhookURL, w.tg.Message(ana, "por la nueva", nil)))
	w.settle()
	require.Nil(t, w.health().PreviousTokenValidUntil)
	require.Equal(t, http.StatusNotFound, w.deliverTo(old, w.tg.Message(ana, "tarde", nil)))
	require.Equal(t, 2, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND direction = 'incoming'`, w.tenant))
}

// Several rotations at once: each one either wins or is told to reload, and Telegram ends
// up with the URL omni shows.
func TestHealth_ConcurrentRotations(t *testing.T) {
	w := newTelegram(t)
	// The jobs of these requests: the registration on creation queued its own check.
	var lastJob int64
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(),
		`SELECT coalesce(max(id), 0) FROM river_job WHERE kind = 'integrations.check_connection'`).Scan(&lastJob))
	var wg sync.WaitGroup
	codes := make([]int, 5)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i] = w.admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox.ID+"/connection/webhook-token/rotate", "").Code
		}(i)
	}
	wg.Wait()
	won := 0
	for _, c := range codes {
		require.Contains(t, []int{http.StatusOK, http.StatusConflict, http.StatusTooManyRequests}, c)
		if c == http.StatusOK {
			won++
		}
	}
	require.GreaterOrEqual(t, won, 1, codes)
	in := testkit.Decode[tgInbox](t, w.admin.Do(http.MethodGet, "/api/v1/inboxes/"+w.inbox.ID, ""), http.StatusOK)
	h, ok := w.tg.Webhook(tgBot.ID)
	require.True(t, ok)
	require.Equal(t, in.Connection.WebhookURL, h.URL)
	require.NotEqual(t, w.inbox.Connection.WebhookURL, h.URL)
}

// Spec 0023 §7: one email to the admins when the connection gets a problem, none while it
// stays, and one when it recovers.
func TestHealth_AlertEmailsOncePerChange(t *testing.T) {
	w, mp := newTelegramMail(t)
	require.Equal(t, "ok", w.checkNow().State)
	require.Empty(t, mp.Messages(t), "ok after unknown is no news")

	w.tg.Revoke(tgBot.Token, true)
	h := w.checkNow()
	require.Equal(t, "problem", h.State)
	msgs := mp.WaitFor(t, 1)
	require.Len(t, msgs, 1)
	require.Contains(t, msgs[0].To, "admin@example.com")
	require.Contains(t, msgs[0].Text, "Telegram")
	require.NotContains(t, msgs[0].Text, tgBot.Token)

	// Still a problem: no second email.
	require.Equal(t, "problem", w.checkNow().State)
	time.Sleep(time.Second)
	require.Len(t, mp.Messages(t), 1)

	w.tg.Revoke(tgBot.Token, false)
	rec := w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox.ID+"/credentials",
		`{"credentials":{"bot_token":"`+tgBot.Token+`"}}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "ok", w.checkNow().State)
	require.Len(t, mp.WaitFor(t, 2), 2)
}

// Spec 0023 §4: a new key first in SECRETS_ENCRYPTION_KEYS. The daily jobs reseal the
// channel credentials and the SSO client secrets with it, and the old key can then go.
func TestHealth_ReencryptWithNewKey(t *testing.T) {
	w := newSSO(t)
	tg := telegramtest.New(tgBot)
	tgSrv := httptest.NewServer(tg)
	t.Cleanup(tgSrv.Close)
	w.e.Cfg.Telegram = config.Telegram{Enabled: true, APIBaseURL: tgSrv.URL}
	w.e.Build()
	body, err := json.Marshal(map[string]any{"provider": "telegram", "name": "Telegram", "config": map[string]string{},
		"credentials": map[string]string{"bot_token": tgBot.Token}})
	require.NoError(t, err)
	inbox := testkit.Decode[tgInbox](t, w.admin.Do(http.MethodPost, "/api/v1/inboxes", string(body)), http.StatusCreated)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM channel_connections WHERE tenant_id = $1 AND key_id = 1`, w.tenant))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM tenant_auth_providers WHERE tenant_id = $1 AND client_secret_key_id = 1`, w.tenant))

	newKey := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	ring, err := credcrypt.NewKeyring("9:" + newKey + "," + config.DevEncryptionKeys())
	require.NoError(t, err)
	w.e.Cfg.Keyring = ring
	w.e.Cfg.HealthChecksEnabled = true // the re-encryption of credentials runs with the periodic jobs
	w.e.Build()
	w.e.WithWorker()
	waitFor(t, "resealed with key 9", func() bool {
		return w.e.Count(`SELECT count(*) FROM channel_connections WHERE tenant_id = $1 AND key_id = 9`, w.tenant) == 1 &&
			w.e.Count(`SELECT count(*) FROM tenant_auth_providers WHERE tenant_id = $1 AND client_secret_key_id = 9`, w.tenant) == 1
	})

	// Only the new key is needed now.
	only, err := credcrypt.NewKeyring("9:" + newKey)
	require.NoError(t, err)
	var connID, provID uuid.UUID
	var creds, token, secret []byte
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(),
		`SELECT id, credentials_enc, webhook_token_enc FROM channel_connections WHERE tenant_id = $1`, w.tenant).Scan(&connID, &creds, &token))
	_, err = only.Open(creds, credcrypt.AAD(w.tenant, connID, "credentials"), 9)
	require.NoError(t, err)
	_, err = only.Open(token, credcrypt.AAD(w.tenant, connID, "webhook_token"), 9)
	require.NoError(t, err)
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(),
		`SELECT id, client_secret_enc FROM tenant_auth_providers WHERE tenant_id = $1`, w.tenant).Scan(&provID, &secret))
	plain, err := only.Open(secret, credcrypt.AAD(w.tenant, provID, "oidc_client_secret"), 9)
	require.NoError(t, err)
	require.NotEmpty(t, plain)

	// The webhook URL did not change: the token is the same, only sealed again.
	in := testkit.Decode[tgInbox](t, w.admin.Do(http.MethodGet, "/api/v1/inboxes/"+inbox.ID, ""), http.StatusOK)
	require.Equal(t, inbox.Connection.WebhookURL, in.Connection.WebhookURL)
	require.NotContains(t, w.e.Logs.String(), tgBot.Token)
}

// health and checkNow for the WhatsApp environment.
func (w *waEnv) health() healthBody {
	w.t.Helper()
	return testkit.Decode[healthBody](w.t, w.admin.Do(http.MethodGet, "/api/v1/inboxes/"+w.inbox.ID+"/health", ""), http.StatusOK)
}

func (w *waEnv) checkNow() healthBody {
	w.t.Helper()
	done := func() int {
		return w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'integrations.check_connection' AND state = 'completed'`)
	}
	before := done()
	w.e.Exec(`UPDATE connection_health SET check_requested_at = NULL WHERE tenant_id = $1`, w.tenant)
	rec := w.admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox.ID+"/health/check", "")
	require.Equal(w.t, http.StatusAccepted, rec.Code, rec.Body.String())
	waitFor(w.t, "a new check", func() bool { return done() > before })
	return w.health()
}

// Spec 0023 §5 with a fake Meta: a low quality rating is a warning, a token close to its
// expiry is a warning, and a token Meta refuses (code 190) is a problem.
func TestHealth_WhatsAppSignals(t *testing.T) {
	w := newWhatsApp(t)
	h := w.checkNow()
	require.Equal(t, "ok", h.State, h.codes())
	require.Equal(t, "GREEN", h.Provider["quality_rating"])

	w.meta.SetHealth(waNumber.PhoneNumberID, whatsapptest.NumberHealth{Quality: "RED"})
	h = w.checkNow()
	require.Equal(t, "warning", h.State)
	require.Equal(t, []string{"quality_low"}, h.codes())

	w.meta.SetHealth(waNumber.PhoneNumberID, whatsapptest.NumberHealth{})
	w.meta.SetTokenExpiry(waToken, time.Now().Add(48*time.Hour))
	h = w.checkNow()
	require.Equal(t, "warning", h.State)
	require.Equal(t, []string{"token_expiring"}, h.codes())

	w.meta.AcceptToken(waToken, false)
	h = w.checkNow()
	require.Equal(t, "problem", h.State)
	require.Contains(t, h.codes(), "credentials_invalid")
	require.NotContains(t, w.e.Logs.String(), waToken)
}
