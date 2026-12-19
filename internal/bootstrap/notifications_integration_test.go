//go:build integration

package bootstrap_test

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/internal/modules/notifications/adapters/push"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type noticeBody struct {
	ID                 string `json:"id"`
	ConversationID     string `json:"conversation_id"`
	ConversationNumber int64  `json:"conversation_number"`
	Reason             string `json:"reason"`
	Count              int    `json:"count"`
	Read               bool   `json:"read"`
	Actor              struct {
		Type string  `json:"type"`
		ID   *string `json:"id"`
	} `json:"actor"`
}

type noticePage struct {
	Items      []noticeBody `json:"items"`
	NextCursor *string      `json:"next_cursor"`
}

// withPush gives the API a keyring and VAPID keys, and accepts the fake push service.
func withPush(c *config.Config) {
	ring, err := credcrypt.NewKeyring("1:" + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))))
	if err != nil {
		panic(err)
	}
	pub, priv, err := config.GenerateVAPID()
	if err != nil {
		panic(err)
	}
	c.Keyring = ring
	c.Notifications.VAPIDPublicKey, c.Notifications.VAPIDPrivateKey = pub, priv
	c.Notifications.AllowAnyPushEndpoint = true
}

// fakePush is a push service with one subscribed browser: it decrypts what it receives.
type fakePush struct {
	srv    *httptest.Server
	key    *ecdh.PrivateKey
	secret []byte
	mu     sync.Mutex
	got    []map[string]string
	status atomic.Int32
}

func newFakePush(t *testing.T) *fakePush {
	t.Helper()
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)
	f := &fakePush{key: k, secret: []byte("0123456789abcdef")}
	f.status.Store(http.StatusCreated)
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		plain, err := push.Decrypt(body, f.key, f.secret)
		if err == nil && strings.HasPrefix(r.Header.Get("Authorization"), "vapid t=") {
			var p map[string]string
			if json.Unmarshal(plain, &p) == nil {
				f.mu.Lock()
				f.got = append(f.got, p)
				f.mu.Unlock()
			}
		}
		w.WriteHeader(int(f.status.Load()))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakePush) subscription() string {
	enc := base64.RawURLEncoding
	return `{"endpoint":"` + f.srv.URL + `/push/1","keys":{"p256dh":"` + enc.EncodeToString(f.key.PublicKey().Bytes()) +
		`","auth":"` + enc.EncodeToString(f.secret) + `"}}`
}

func (f *fakePush) received() []map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]string(nil), f.got...)
}

func unreadCount(t *testing.T, c *testkit.Client) int {
	t.Helper()
	b := testkit.Decode[struct {
		Count int `json:"count"`
	}](t, c.Do(http.MethodGet, "/api/v1/notifications/unread-count", ""), http.StatusOK)
	return b.Count
}

func notices(t *testing.T, c *testkit.Client, query string) []noticeBody {
	t.Helper()
	return testkit.Decode[noticePage](t, c.Do(http.MethodGet, "/api/v1/notifications"+query, ""), http.StatusOK).Items
}

// nextOfType reads frames until one of the type arrives.
func nextOfType(t *testing.T, c *websocket.Conn, typ string) rtFrame {
	t.Helper()
	for range 20 {
		if f := next(t, c); f.Type == typ {
			return f
		}
	}
	t.Fatalf("no %s frame", typ)
	return rtFrame{}
}

// noFrameOfType asserts no frame of the type arrives for a short while. The socket is closed
// afterwards (a read that times out closes it).
func noFrameOfType(t *testing.T, c *websocket.Conn, typ string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 900*time.Millisecond)
	defer cancel()
	for {
		_, b, err := c.Read(ctx)
		if err != nil {
			return
		}
		require.NotContains(t, string(b), `"`+typ+`"`)
	}
}

// Spec 0030 end to end: who gets a notice and why, reading the conversation clears it, a
// note mentions only people who see the inbox, the realtime event reaches only its person,
// pushes carry no message text and a gone browser is forgotten, and nothing crosses
// companies.
func TestNotifications_EndToEnd(t *testing.T) {
	e := testkit.New(t, withPush)
	e.WithWorker()
	tenant, other := e.Company("Acme", nil), e.Company("Beta", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	ana := e.Login(mustUser(e, "ana@example.com", tenant, "agent"))
	bob := e.Login(mustUser(e, "bob@example.com", tenant, "agent"))
	cris := e.Login(mustUser(e, "cris@example.com", tenant, "agent")) // in no inbox
	outsider := e.Login(mustUser(e, "out@example.com", other, "admin"))
	for _, c := range []*testkit.Client{admin, ana, bob, cris} {
		c.Activate(tenant)
	}
	outsider.Activate(other)
	path := connectSimulator(t, admin, "sim-ntf")
	e.Exec(`UPDATE inboxes SET auto_assign = false WHERE tenant_id = $1`, tenant)
	var inbox string
	require.NoError(t, e.DB.Pool.QueryRow(context.Background(), `SELECT id::text FROM inboxes WHERE tenant_id = $1`, tenant).Scan(&inbox))
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, "/api/v1/inboxes/"+inbox+"/members",
		`{"user_ids":["`+ana.UserID.String()+`","`+bob.UserID.String()+`"]}`).Code)

	// Defaults: new conversations notify nobody; ana turns them on in the panel.
	prefs := testkit.Decode[map[string]any](t, ana.Do(http.MethodGet, "/api/v1/notifications/preferences", ""), http.StatusOK)
	require.Equal(t, map[string]any{"in_app": false, "email": false, "push": false}, prefs["types"].(map[string]any)["new_conversation"])
	require.Equal(t, "invalid_preferences", testkit.Code(t, ana.Do(http.MethodPut, "/api/v1/notifications/preferences",
		`{"types":{},"sound":{"mode":"loud","always":false}}`), http.StatusUnprocessableEntity))
	media := func(inApp, email, push bool) string {
		b, _ := json.Marshal(map[string]bool{"in_app": inApp, "email": email, "push": push})
		return string(b)
	}
	require.Equal(t, http.StatusOK, ana.Do(http.MethodPut, "/api/v1/notifications/preferences",
		`{"types":{"assigned":`+media(true, true, true)+`,"new_message":`+media(true, false, true)+
			`,"new_conversation":`+media(true, false, false)+`,"mention":`+media(true, true, true)+
			`},"sound":{"mode":"all","always":true}}`).Code)

	srv := httptest.NewServer(e.Handler)
	defer srv.Close()
	ctx := context.Background()
	dial := func(c *testkit.Client) *websocket.Conn {
		t.Helper()
		conn, resp, err := c.DialRealtime(ctx, srv, "")
		require.NoError(t, err)
		closeBody(resp)
		t.Cleanup(func() { _ = conn.CloseNow() })
		return conn
	}
	wsAna, wsBob := dial(ana), dial(bob)
	sender := &simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}
	write := func(n string) {
		t.Helper()
		_, err := sender.Send(ctx, []channels.InboundEvent{simulator.Message("ev-"+n, "luis", "pm-"+n, "texto secreto "+n, time.Now().UTC())}, simulator.Plan{})
		require.NoError(t, err)
	}

	// A new conversation without owner: ana hears about it, bob (defaults) does not.
	write("1")
	waitFor(t, "ana's notice", func() bool { return unreadCount(t, ana) == 1 })
	nextOfType(t, wsAna, "notification.changed")
	noFrameOfType(t, wsBob, "notification.changed")
	wsBob = dial(bob) // a read that times out closes the socket
	require.Zero(t, unreadCount(t, bob))
	list := notices(t, ana, "")
	require.Len(t, list, 1)
	require.Equal(t, "new_conversation", list[0].Reason)
	conv := list[0].ConversationID
	require.Positive(t, list[0].ConversationNumber)

	// bob subscribes a browser, then the admin hands bob the conversation.
	fp := newFakePush(t)
	cfgBody := testkit.Decode[map[string]any](t, bob.Do(http.MethodGet, "/api/v1/notifications/push-config", ""), http.StatusOK)
	require.NotEmpty(t, cfgBody["public_key"])
	require.Equal(t, "invalid_push_endpoint", testkit.Code(t, bob.Do(http.MethodPost, "/api/v1/notifications/push-subscriptions",
		`{"endpoint":"ftp://x","keys":{"p256dh":"a","auth":"b"}}`), http.StatusUnprocessableEntity))
	require.Equal(t, http.StatusNoContent, bob.Do(http.MethodPost, "/api/v1/notifications/push-subscriptions", fp.subscription()).Code)
	require.Equal(t, http.StatusNoContent, bob.Do(http.MethodPost, "/api/v1/notifications/push-subscriptions", fp.subscription()).Code, "again: one row")
	require.Equal(t, 1, e.Count(`SELECT count(*) FROM push_subscriptions WHERE tenant_id = $1`, tenant))
	var secret []byte
	require.NoError(t, e.DB.Pool.QueryRow(ctx, `SELECT secret FROM push_subscriptions WHERE tenant_id = $1`, tenant).Scan(&secret))
	require.NotContains(t, string(secret), fp.srv.URL, "stored encrypted")

	owned := testkit.Decode[ownedBody](t, admin.Do(http.MethodGet, "/api/v1/conversations/"+conv, ""), http.StatusOK)
	admin.Extra = map[string]string{"If-Match": `"` + itoa(owned.Version) + `"`}
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPut, "/api/v1/conversations/"+conv+"/assignee", `{"user_id":"`+bob.UserID.String()+`"}`).Code)
	admin.Extra = nil
	waitFor(t, "bob's notice", func() bool { return unreadCount(t, bob) == 1 })
	nextOfType(t, wsBob, "notification.changed")
	b := notices(t, bob, "")
	require.Equal(t, "assigned", b[0].Reason)
	require.Equal(t, "user", b[0].Actor.Type)
	require.Equal(t, admin.UserID.String(), *b[0].Actor.ID)
	require.Zero(t, unreadCount(t, admin), "never about what you did yourself")
	waitFor(t, "a push", func() bool { return len(fp.received()) == 1 })
	p := fp.received()[0]
	require.Contains(t, p["title"], "#")
	require.Equal(t, "conversation:"+conv, p["tag"])
	require.Equal(t, "/c/"+conv, p["url"])
	for _, v := range p {
		require.NotContains(t, v, "texto secreto", "no message text in a push")
	}

	// More messages keep the reason "assigned" while unread and count them.
	write("2")
	waitFor(t, "counted", func() bool { n := notices(t, bob, ""); return len(n) == 1 && n[0].Count == 2 })
	require.Equal(t, "assigned", notices(t, bob, "")[0].Reason)

	// Reading the conversation reads the notice.
	var seq int64
	require.NoError(t, e.DB.Pool.QueryRow(ctx, `SELECT last_seq FROM conversations WHERE id = $1`, conv).Scan(&seq))
	require.Equal(t, http.StatusNoContent, bob.Do(http.MethodPut, "/api/v1/conversations/"+conv+"/read", `{"seq":`+itoa(int(seq))+`}`).Code)
	waitFor(t, "read", func() bool { return unreadCount(t, bob) == 0 })
	require.Len(t, notices(t, bob, "?status=unread"), 0)
	require.Len(t, notices(t, bob, ""), 1)

	// A note mentions only people who see the inbox; the mention wins over the reason.
	notes := "/api/v1/conversations/" + conv + "/messages"
	require.Equal(t, "invalid_mention", testkit.Code(t, admin.Do(http.MethodPost, notes,
		`{"kind":"note","body":"mira","client_message_id":"n-0","mention_ids":["`+cris.UserID.String()+`"]}`), http.StatusUnprocessableEntity))
	require.Equal(t, "invalid_mention", testkit.Code(t, admin.Do(http.MethodPost, notes,
		`{"kind":"message","body":"mira","client_message_id":"n-1","mention_ids":["`+ana.UserID.String()+`"]}`), http.StatusUnprocessableEntity))
	require.Equal(t, http.StatusCreated, admin.Do(http.MethodPost, notes,
		`{"kind":"note","body":"mira","client_message_id":"n-2","mention_ids":["`+ana.UserID.String()+`","`+ana.UserID.String()+`"]}`).Code)
	waitFor(t, "mention", func() bool { n := notices(t, ana, ""); return len(n) == 1 && n[0].Reason == "mention" })

	// One person's notices are theirs: another cannot read or mark them, nor another company.
	id := notices(t, ana, "")[0].ID
	require.Equal(t, http.StatusNotFound, bob.Do(http.MethodPost, "/api/v1/notifications/"+id+"/read", "").Code)
	require.Equal(t, http.StatusNotFound, outsider.Do(http.MethodPost, "/api/v1/notifications/"+id+"/read", "").Code)
	require.Empty(t, notices(t, outsider, ""))
	require.Equal(t, http.StatusNoContent, ana.Do(http.MethodPost, "/api/v1/notifications/"+id+"/read", "").Code)
	require.Zero(t, unreadCount(t, ana))
	require.Equal(t, http.StatusNoContent, ana.Do(http.MethodPost, "/api/v1/notifications/"+id+"/unread", "").Code)
	require.Equal(t, 1, unreadCount(t, ana))
	require.Equal(t, http.StatusNoContent, ana.Do(http.MethodPost, "/api/v1/notifications/read-all", "").Code)
	require.Zero(t, unreadCount(t, ana))

	// The push service says the browser is gone: the subscription is forgotten.
	fp.status.Store(http.StatusGone)
	write("3")
	waitFor(t, "subscription forgotten", func() bool {
		return e.Count(`SELECT count(*) FROM push_subscriptions WHERE tenant_id = $1`, tenant) == 0
	})

	// Leaving the company removes the person's notices.
	e.Exec(`DELETE FROM memberships WHERE tenant_id = $1 AND user_id = $2`, tenant, ana.UserID)
	require.Zero(t, e.Count(`SELECT count(*) FROM notifications WHERE tenant_id = $1 AND user_id = $2`, tenant, ana.UserID))
	require.NotContains(t, e.Logs.String(), "texto secreto", "no message text in logs")
}

// Many events about one conversation at once: one notice per person, every event counted
// once, even when the fan-out of an event runs twice.
func TestNotifications_ConcurrentEventsOneNotice(t *testing.T) {
	e := testkit.New(t)
	e.WithWorker()
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	bob := e.Login(mustUser(e, "bob@example.com", tenant, "agent"))
	admin.Activate(tenant)
	bob.Activate(tenant)
	ids := conversationsFrom(t, e, admin, tenant, "sim-ntfc", "luis")
	e.Exec(`UPDATE inboxes SET auto_assign = false WHERE tenant_id = $1`, tenant)
	var inbox string
	require.NoError(t, e.DB.Pool.QueryRow(context.Background(), `SELECT id::text FROM inboxes WHERE tenant_id = $1`, tenant).Scan(&inbox))
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, "/api/v1/inboxes/"+inbox+"/members", `{"user_ids":["`+bob.UserID.String()+`"]}`).Code)
	owned := testkit.Decode[ownedBody](t, admin.Do(http.MethodGet, "/api/v1/conversations/"+ids[0], ""), http.StatusOK)
	admin.Extra = map[string]string{"If-Match": `"` + itoa(owned.Version) + `"`}
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPut, "/api/v1/conversations/"+ids[0]+"/assignee", `{"user_id":"`+bob.UserID.String()+`"}`).Code)
	admin.Extra = nil

	const n = 20
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := admin.Do(http.MethodPost, "/api/v1/conversations/"+ids[0]+"/messages",
				`{"kind":"message","body":"hola","client_message_id":"c-`+itoa(i)+`"}`)
			require.Equal(t, http.StatusCreated, rec.Code)
		}()
	}
	wg.Wait()
	// The admin wrote them: nothing for the admin. bob owns it but the messages are outgoing
	// from a colleague, so they count as new messages for bob.
	ok := assert.Eventually(t, func() bool {
		var c int
		err := e.DB.Pool.QueryRow(context.Background(), `SELECT coalesce(sum(count), 0) FROM notifications WHERE tenant_id = $1 AND user_id = $2`, tenant, bob.UserID).Scan(&c)
		return err == nil && c == n+1 // the assignment and the 20 messages
	}, 20*time.Second, 50*time.Millisecond, "all counted")
	if !ok {
		rows, _ := e.DB.Pool.Query(context.Background(), `SELECT reason, count, last_seq, read_at IS NOT NULL FROM notifications WHERE tenant_id = $1`, tenant)
		for rows.Next() {
			var r string
			var c int
			var s int64
			var read bool
			_ = rows.Scan(&r, &c, &s, &read)
			t.Logf("notice %s count=%d seq=%d read=%v", r, c, s, read)
		}
		rows.Close()
		rows, _ = e.DB.Pool.Query(context.Background(), `SELECT state, args::text, coalesce(array_to_string(errors::text[], ' | '), '') FROM river_job WHERE kind LIKE 'notifications.%' ORDER BY id`)
		for rows.Next() {
			var st, a, er string
			_ = rows.Scan(&st, &a, &er)
			t.Logf("job %s %s %s", st, a, er)
		}
		rows.Close()
		t.FailNow()
	}
	require.Equal(t, 1, e.Count(`SELECT count(*) FROM notifications WHERE tenant_id = $1 AND user_id = $2`, tenant, bob.UserID))
	require.Zero(t, e.Count(`SELECT count(*) FROM notifications WHERE tenant_id = $1 AND user_id = $2`, tenant, uuid.MustParse(admin.UserID.String())))

	// The same fan-out again (a retried job) counts nothing twice.
	e.Exec(`INSERT INTO river_job (args, kind, max_attempts, queue, state, metadata)
		SELECT args, kind, max_attempts, queue, 'available', '{}' FROM river_job WHERE kind = 'notifications.fanout' AND args->>'kind' = 'message' LIMIT 1`)
	time.Sleep(time.Second)
	var c int
	require.NoError(t, e.DB.Pool.QueryRow(context.Background(), `SELECT sum(count) FROM notifications WHERE tenant_id = $1 AND user_id = $2`, tenant, bob.UserID).Scan(&c))
	require.Equal(t, n+1, c)
}
