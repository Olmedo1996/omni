//go:build integration

package bootstrap_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

// companySystem is the company's system the external actions call: orders to read and
// appointments to book. Every call is recorded.
type companySystem struct {
	mu    sync.Mutex
	calls []*http.Request
	body  []string
}

func (c *companySystem) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	c.mu.Lock()
	c.calls = append(c.calls, r)
	c.body = append(c.body, string(b))
	c.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case strings.HasPrefix(r.URL.Path, "/orders/9"):
		w.WriteHeader(http.StatusInternalServerError)
	case strings.HasPrefix(r.URL.Path, "/orders/"):
		_, _ = io.WriteString(w, `{"order":{"status":"en camino","eta":"martes","id":"`+strings.TrimPrefix(r.URL.Path, "/orders/")+`"},"internal":"no lo lee la IA"}`)
	case r.URL.Path == "/appointments" && r.Method == http.MethodPost:
		_, _ = io.WriteString(w, `{"booked":true}`)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (c *companySystem) count() int { c.mu.Lock(); defer c.mu.Unlock(); return len(c.calls) }

func (c *companySystem) last() (*http.Request, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls[len(c.calls)-1], c.body[len(c.body)-1]
}

type externalCreated struct {
	Action struct {
		ID string `json:"id"`
	} `json:"action"`
	Secret string `json:"signing_secret"`
}

// TestAssistantExternal covers spec 0064 §4.3 with the fake provider and a fake system of
// the company: a read is called with the channel's identity and its signature, and the AI
// reads only the chosen fields; a change waits for the customer's Sí, a No leaves it undone,
// and two failed calls hand the conversation over.
func TestAssistantExternal_ReadsAndChangesOnlyWithTheCustomersYes(t *testing.T) {
	w := newAssistantWorld(t, "10")
	sys := &companySystem{}
	srv := httptest.NewServer(sys)
	t.Cleanup(srv.Close)

	// An address that is not HTTPS needs AI_ACTIONS_ALLOW_PRIVATE_NETWORK (on in this test);
	// a placeholder of no param is refused.
	require.Equal(t, "validation_failed", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/ai/actions",
		`{"name":"Malo","description":"x","method":"GET","url":"`+srv.URL+`/orders/{{nada}}","auth":{"kind":"none"},"headers":[],"params":[],"identity":"none","body":"","fields":[],"enabled":true}`),
		http.StatusUnprocessableEntity))

	read := testkit.Decode[externalCreated](t, w.admin.Do(http.MethodPost, "/api/v1/ai/actions",
		`{"name":"Estado del pedido","description":"Consulta dónde está un pedido del cliente","method":"GET",`+
			`"url":"`+srv.URL+`/orders/{{order}}?phone={{contact.phone}}","auth":{"kind":"bearer","credential":"tok-123"},`+
			`"headers":[{"name":"X-Store","value":"acme"}],"params":[{"name":"order","type":"text","required":true,"description":"El número de pedido"}],`+
			`"identity":"phone","body":"","fields":["order.status","order.eta"],"enabled":true}`), http.StatusCreated)
	require.True(t, strings.HasPrefix(read.Secret, "omsec_"))
	got := testkit.Decode[map[string]any](t, w.admin.Do(http.MethodGet, "/api/v1/ai/actions/"+read.Action.ID, ""), http.StatusOK)
	require.Equal(t, true, got["auth"].(map[string]any)["has_credential"])
	require.NotContains(t, w.admin.Do(http.MethodGet, "/api/v1/ai/actions", "").Body.String(), "tok-123", "the credential is never shown")

	// A read: called at once, with the identity of the channel, signed, and only the
	// chosen fields go to the AI.
	conv := w.write("ext-1", "¿Dónde está mi pedido 123?")
	w.wait("answered", func() bool { return len(w.assistantMessages(conv)) == 1 })
	require.Equal(t, `Según el sistema: order.status: "en camino"`, w.assistantMessages(conv)[0])
	r, _ := sys.last()
	require.Equal(t, "/orders/123", r.URL.Path)
	require.Equal(t, "ext-1", r.URL.Query().Get("phone"), "omni puts the phone of the channel")
	require.Equal(t, "Bearer tok-123", r.Header.Get("Authorization"))
	require.Equal(t, "acme", r.Header.Get("X-Store"))
	require.Equal(t, read.Action.ID, r.Header.Get("X-Omni-Action"))
	require.NotEmpty(t, r.Header.Get("Idempotency-Key"))
	sig := r.Header.Get("X-Omni-Signature")
	parts := strings.SplitN(sig, ",", 2)
	require.Len(t, parts, 2)
	ts := strings.TrimPrefix(parts[0], "t=")
	mac := hmac.New(sha256.New, []byte(read.Secret))
	mac.Write([]byte(ts + "."))
	require.Equal(t, "v1="+hex.EncodeToString(mac.Sum(nil)), parts[1], "signed with the action's secret")
	require.Equal(t, "done", w.one(`SELECT reason FROM conversation_events WHERE conversation_id = $1 AND kind = 'assistant_action'`, conv))
	require.Equal(t, "200", w.one(`SELECT last_status FROM ai_actions WHERE id = $1`, read.Action.ID))

	// A change: the question with Sí and No goes first, nothing is called until the yes.
	book := testkit.Decode[externalCreated](t, w.admin.Do(http.MethodPost, "/api/v1/ai/actions",
		`{"name":"Agendar turno","description":"Agenda un turno","method":"POST","url":"`+srv.URL+`/appointments",`+
			`"auth":{"kind":"none"},"headers":[],"params":[{"name":"slot","type":"text","required":true}],`+
			`"identity":"none","body":"{\"slot\": {{slot}}, \"source\": \"omni\"}","fields":[],"enabled":true}`), http.StatusCreated)
	before := sys.count()
	yes := w.write("ext-2", "Quiero un turno el lunes")
	w.wait("asked", func() bool { return len(w.assistantMessages(yes)) == 1 })
	require.Contains(t, w.assistantMessages(yes)[0], "¿Confirmas que agende el turno")
	require.Equal(t, before, sys.count(), "nothing is called before the yes")
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM ai_action_confirmations WHERE conversation_id = $1 AND state = 'pending'`, yes))
	w.write("ext-2", "Sí")
	w.wait("booked", func() bool { return len(w.assistantMessages(yes)) == 2 })
	require.Equal(t, before+1, sys.count())
	r, body := sys.last()
	require.Equal(t, http.MethodPost, r.Method)
	require.JSONEq(t, `{"slot":"Quiero un turno el lunes","source":"omni"}`, body)
	require.Equal(t, "application/json", r.Header.Get("Content-Type"))
	require.Equal(t, "confirmed", w.one(`SELECT reason FROM conversation_events WHERE conversation_id = $1 AND kind = 'assistant_action'`, yes))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM ai_action_confirmations WHERE conversation_id = $1 AND state = 'confirmed'`, yes))

	// A No: nothing is called and the timeline says it was not confirmed.
	before = sys.count()
	no := w.write("ext-3", "Necesito un turno")
	w.wait("asked again", func() bool { return len(w.assistantMessages(no)) == 1 })
	w.write("ext-3", "No")
	w.wait("answered the no", func() bool { return len(w.assistantMessages(no)) == 2 })
	require.Equal(t, "De acuerdo, no hice nada.", w.assistantMessages(no)[1])
	require.Equal(t, before, sys.count())
	require.Equal(t, "unconfirmed", w.one(`SELECT reason FROM conversation_events WHERE conversation_id = $1 AND kind = 'assistant_action'`, no))

	// A person takes the conversation while the question waits: a later Sí calls nothing.
	before = sys.count()
	took := w.write("ext-4", "Dame un turno")
	w.wait("asked a third time", func() bool { return len(w.assistantMessages(took)) == 1 })
	rec := w.admin.Do(http.MethodPost, "/api/v1/conversations/"+took+"/assistant/stop", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	w.write("ext-4", "Sí")
	require.Equal(t, before, sys.count())
	require.Len(t, w.assistantMessages(took), 1)

	// Two failed calls in a turn hand the conversation over.
	broken := w.write("ext-5", "Mis pedidos 901 y 902")
	w.wait("handed over", func() bool { return w.events(broken, "assistant_handoff") == 1 })
	require.Equal(t, "action_failed", w.one(`SELECT reason FROM conversation_events WHERE conversation_id = $1 AND kind = 'assistant_handoff'`, broken))
	require.Equal(t, 2, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'assistant_action' AND reason = 'failed'`, broken))

	// The test of the action calls for real with the example values.
	test := testkit.Decode[map[string]any](t, w.admin.Do(http.MethodPost, "/api/v1/ai/actions/"+read.Action.ID+"/test",
		`{"input":{"order":"55"},"phone":"5491100000000"}`), http.StatusOK)
	require.Equal(t, true, test["ok"])
	require.Equal(t, "200", test["status"])
	require.Contains(t, test["result"], `order.eta: "martes"`)
	require.Contains(t, test["body"], "no lo lee la IA", "the test shows the whole answer to choose fields")
	missing := testkit.Decode[map[string]any](t, w.admin.Do(http.MethodPost, "/api/v1/ai/actions/"+read.Action.ID+"/test", `{"input":{}}`), http.StatusOK)
	require.Equal(t, "order", missing["problem"].(map[string]any)["field"])

	// A new secret replaces the old one; deleting the action removes its questions.
	rot := testkit.Decode[externalCreated](t, w.admin.Do(http.MethodPost, "/api/v1/ai/actions/"+read.Action.ID+"/rotate-secret", ""), http.StatusOK)
	require.NotEqual(t, read.Secret, rot.Secret)
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, "/api/v1/ai/actions/"+book.Action.ID, "").Code)
	require.Zero(t, w.e.Count(`SELECT count(*) FROM ai_action_confirmations WHERE action_id = $1`, book.Action.ID))
	require.Equal(t, 3, w.e.Count(`SELECT count(*) FROM audit_events WHERE tenant_id = $1 AND action IN ('ai.action_created', 'ai.action_secret_rotated')`, w.tenant))
	_ = context.Background()
}
