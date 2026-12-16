//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type rtFrame struct {
	V              int    `json:"v"`
	Type           string `json:"type"`
	InboxID        string `json:"inbox_id"`
	ConversationID string `json:"conversation_id"`
	Seq            int64  `json:"seq"`
}

func next(t *testing.T, c *websocket.Conn) rtFrame {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	_, b, err := c.Read(ctx)
	require.NoError(t, err)
	var f rtFrame
	require.NoError(t, json.Unmarshal(b, &f))
	require.Equal(t, 1, f.V)
	require.NotContains(t, string(b), "tenant_id", "the company never goes to the client")
	return f
}

// closeBody releases the body of a handshake response; a successful one may have none.
func closeBody(resp *http.Response) {
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
}

// silent asserts nothing arrives for a short while.
func silent(t *testing.T, c *websocket.Conn) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
	defer cancel()
	_, b, err := c.Read(ctx)
	require.Error(t, err, "unexpected frame %s", b)
}

// Spec 0013 end to end: who connects, who receives what, and what is refused.
func TestRealtime_AuthorizedFanout(t *testing.T) {
	e := testkit.New(t)
	e.WithWorker()
	tenant, other := e.Company("Acme", nil), e.Company("Beta", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	agent := e.Login(mustUser(e, "agent@example.com", tenant, "agent"))
	outsider := e.Login(mustUser(e, "outsider@example.com", other, "admin"))
	admin.Activate(tenant)
	agent.Activate(tenant)
	outsider.Activate(other)
	path := connectSimulator(t, admin, "sim-rt")
	// Without automatic assignment (spec 0027): the agent who connects below would receive the
	// conversation, and its conversation.updated would come before the events this test counts.
	e.Exec(`UPDATE inboxes SET auto_assign = false WHERE tenant_id = $1`, tenant)
	srv := httptest.NewServer(e.Handler)
	defer srv.Close()
	ctx := context.Background()

	// Refused handshakes: no session, a foreign Origin.
	_, resp, err := (&testkit.Client{Env: e}).DialRealtime(ctx, srv, "")
	require.Error(t, err)
	defer closeBody(resp)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	_, resp, err = admin.DialRealtime(ctx, srv, "https://evil.example.com")
	require.Error(t, err)
	defer closeBody(resp)
	require.Equal(t, http.StatusForbidden, resp.StatusCode, "cross-site WebSocket hijacking")

	dial := func(c *testkit.Client) *websocket.Conn {
		t.Helper()
		conn, resp, err := c.DialRealtime(ctx, srv, "")
		require.NoError(t, err)
		closeBody(resp)
		t.Cleanup(func() { _ = conn.CloseNow() })
		return conn
	}
	wsAdmin, wsAgent, wsOutsider := dial(admin), dial(agent), dial(outsider)

	// An incoming message: the admin hears about the conversation and the message.
	sender := &simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}
	_, err = sender.Send(ctx, []channels.InboundEvent{simulator.Message("ev-1", "ana", "pm-1", "hola", time.Now().UTC())}, simulator.Plan{})
	require.NoError(t, err)
	created := next(t, wsAdmin)
	require.Equal(t, "conversation.created", created.Type)
	msg := next(t, wsAdmin)
	require.Equal(t, "message.created", msg.Type)
	require.Equal(t, created.ConversationID, msg.ConversationID)
	require.EqualValues(t, 1, msg.Seq)
	silent(t, wsAgent)    // an agent who is in no inbox
	silent(t, wsOutsider) // another company, even an admin

	// The agent joins the inbox and reconnects: now the events reach them too.
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, "/api/v1/inboxes/"+created.InboxID+"/members",
		`{"user_ids":["`+agent.UserID.String()+`"]}`).Code)
	_ = wsAgent.CloseNow()
	wsAgent = dial(agent)
	url := "/api/v1/conversations/" + created.ConversationID + "/messages"
	require.Equal(t, http.StatusCreated, admin.Do(http.MethodPost, url, `{"kind":"message","body":"buenas","client_message_id":"c-1"}`).Code)
	for _, ws := range []*websocket.Conn{wsAdmin, wsAgent} {
		require.Equal(t, "message.created", next(t, ws).Type)
		require.Equal(t, "message.updated", next(t, ws).Type, "the job delivered it")
	}
	silent(t, wsOutsider)
	// A retry of the same send publishes nothing new.
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, url, `{"kind":"message","body":"buenas","client_message_id":"c-1"}`).Code)
	silent(t, wsAdmin)
}

func TestRealtime_LimitsConnectionsPerUser(t *testing.T) {
	e := testkit.New(t)
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	admin.Activate(tenant)
	srv := httptest.NewServer(e.Handler)
	defer srv.Close()
	for range 8 {
		conn, resp, err := admin.DialRealtime(context.Background(), srv, "")
		require.NoError(t, err)
		closeBody(resp)
		t.Cleanup(func() { _ = conn.CloseNow() })
	}
	_, resp, err := admin.DialRealtime(context.Background(), srv, "")
	require.Error(t, err)
	defer closeBody(resp)
	require.Equal(t, http.StatusTooManyRequests, resp.StatusCode)
}
