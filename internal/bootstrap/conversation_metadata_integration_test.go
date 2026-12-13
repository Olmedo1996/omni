//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type metaBody struct {
	ID                   string   `json:"id"`
	Version              int      `json:"version"`
	Priority             string   `json:"priority"`
	Tags                 []string `json:"tags"`
	LastMessagePreview   string   `json:"last_message_preview"`
	LastMessageDirection string   `json:"last_message_direction"`
	FirstReplyAt         *string  `json:"first_reply_at"`
}

type metaList struct {
	Items []metaBody `json:"items"`
}

// Spec 0018: the list shows the preview of the last message, priority and tags are set with
// the rules of the rest of the API, and none of it leaks across companies or inboxes.
func TestConversationMetadata_EndToEnd(t *testing.T) {
	e := testkit.New(t)
	e.WithWorker()
	a, b := e.Company("Acme", nil), e.Company("Beta", nil)
	admin := e.Login(mustUser(e, "admin-a@example.com", a, "admin"))
	agent := e.Login(mustUser(e, "agent-a@example.com", a, "agent"))
	other := e.Login(mustUser(e, "admin-b@example.com", b, "admin"))
	admin.Activate(a)
	agent.Activate(a)
	other.Activate(b)
	path := connectSimulator(t, admin, "sim-meta")
	srv := httptest.NewServer(e.Handler)
	defer srv.Close()
	sender := &simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}
	now := time.Now().UTC().Truncate(time.Second)
	_, err := sender.Send(context.Background(), []channels.InboundEvent{
		simulator.Message("ev-1", "ana", "pm-1", "  Hola,\n necesito   ayuda  ", now),
	}, simulator.Plan{})
	require.NoError(t, err)
	waitFor(t, "receipt processed", func() bool {
		return e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND status = 'processed'`, a) == 1
	})

	list := testkit.Decode[metaList](t, admin.Do(http.MethodGet, "/api/v1/conversations", ""), http.StatusOK).Items
	require.Len(t, list, 1)
	c := list[0]
	url := "/api/v1/conversations/" + c.ID
	require.Equal(t, "Hola, necesito ayuda", c.LastMessagePreview, "whitespace is collapsed")
	require.Equal(t, "incoming", c.LastMessageDirection)
	require.Equal(t, "none", c.Priority)
	require.Empty(t, c.Tags)
	require.Nil(t, c.FirstReplyAt)

	// A note is not a preview and is not a reply; a message is both.
	require.Equal(t, http.StatusCreated, admin.Do(http.MethodPost, url+"/messages", `{"kind":"note","body":"nota interna","client_message_id":"n1"}`).Code)
	got := testkit.Decode[metaBody](t, admin.Do(http.MethodGet, url, ""), http.StatusOK)
	require.Equal(t, "Hola, necesito ayuda", got.LastMessagePreview)
	require.Nil(t, got.FirstReplyAt)
	require.Equal(t, http.StatusCreated, admin.Do(http.MethodPost, url+"/messages", `{"kind":"message","body":"Claro, te ayudo","client_message_id":"m1"}`).Code)
	got = testkit.Decode[metaBody](t, admin.Do(http.MethodGet, url, ""), http.StatusOK)
	require.Equal(t, "Claro, te ayudo", got.LastMessagePreview)
	require.Equal(t, "outgoing", got.LastMessageDirection)
	require.NotNil(t, got.FirstReplyAt)
	first := *got.FirstReplyAt
	require.Equal(t, http.StatusCreated, admin.Do(http.MethodPost, url+"/messages", `{"kind":"message","body":"otra","client_message_id":"m2"}`).Code)
	got = testkit.Decode[metaBody](t, admin.Do(http.MethodGet, url, ""), http.StatusOK)
	require.Equal(t, first, *got.FirstReplyAt, "only the first reply counts")

	// Priority: needs the version, rejects unknown values, and a stale version is a conflict.
	setPriority := func(c *testkit.Client, version int, body string) *httptest.ResponseRecorder {
		c.Extra = map[string]string{"If-Match": `"` + itoa(version) + `"`}
		defer func() { c.Extra = nil }()
		return c.Do(http.MethodPut, url+"/priority", body)
	}
	require.Equal(t, http.StatusPreconditionRequired, admin.Do(http.MethodPut, url+"/priority", `{"priority":"high"}`).Code)
	require.Equal(t, "invalid_priority", testkit.Code(t, setPriority(admin, got.Version, `{"priority":"critical"}`), http.StatusUnprocessableEntity))
	high := testkit.Decode[metaBody](t, setPriority(admin, got.Version, `{"priority":"high"}`), http.StatusOK)
	require.Equal(t, "high", high.Priority)
	require.Greater(t, high.Version, got.Version)
	require.Equal(t, "version_conflict", testkit.Code(t, setPriority(admin, got.Version, `{"priority":"low"}`), http.StatusConflict))
	same := testkit.Decode[metaBody](t, setPriority(admin, high.Version, `{"priority":"high"}`), http.StatusOK)
	require.Equal(t, high.Version, same.Version, "the same priority again changes nothing")

	// Tags: normalised, idempotent, bounded; two concurrent replacements leave one of the sets.
	tags := testkit.Decode[metaBody](t, admin.Do(http.MethodPut, url+"/tags", `{"tags":["  Facturación ","vip","VIP",""]}`), http.StatusOK)
	require.Equal(t, []string{"facturación", "vip"}, tags.Tags)
	require.Equal(t, high.Version, tags.Version, "tags do not bump the version")
	require.Equal(t, "invalid_tags", testkit.Code(t, admin.Do(http.MethodPut, url+"/tags",
		`{"tags":["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"]}`), http.StatusUnprocessableEntity))
	var wg sync.WaitGroup
	for _, body := range []string{`{"tags":["a","b"]}`, `{"tags":["c"]}`, `{"tags":["a","b"]}`, `{"tags":["c"]}`} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			require.Equal(t, http.StatusOK, admin.Do(http.MethodPut, url+"/tags", body).Code)
		}()
	}
	wg.Wait()
	final := testkit.Decode[metaBody](t, admin.Do(http.MethodGet, url, ""), http.StatusOK).Tags
	require.Contains(t, [][]string{{"a", "b"}, {"c"}}, final)
	testkit.Decode[metaBody](t, admin.Do(http.MethodPut, url+"/tags", `{"tags":["vip","billing"]}`), http.StatusOK)
	inList := testkit.Decode[metaList](t, admin.Do(http.MethodGet, "/api/v1/conversations", ""), http.StatusOK).Items[0]
	require.Equal(t, []string{"billing", "vip"}, inList.Tags)

	// Suggestions: only tags of the company, only of inboxes the person can see.
	type suggest struct {
		Items []struct {
			Tag  string `json:"tag"`
			Uses int    `json:"uses"`
		} `json:"items"`
	}
	s := testkit.Decode[suggest](t, admin.Do(http.MethodGet, "/api/v1/conversations/tags", ""), http.StatusOK)
	require.Len(t, s.Items, 2)
	require.Empty(t, testkit.Decode[suggest](t, agent.Do(http.MethodGet, "/api/v1/conversations/tags", ""), http.StatusOK).Items, "the agent is not in the inbox")
	require.Empty(t, testkit.Decode[suggest](t, other.Do(http.MethodGet, "/api/v1/conversations/tags", ""), http.StatusOK).Items)

	// Others cannot touch it: an agent outside the inbox and another company get 404.
	for _, who := range []*testkit.Client{agent, other} {
		require.Equal(t, http.StatusNotFound, setPriority(who, 1, `{"priority":"low"}`).Code)
		require.Equal(t, http.StatusNotFound, who.Do(http.MethodPut, url+"/tags", `{"tags":["x"]}`).Code)
	}
}
