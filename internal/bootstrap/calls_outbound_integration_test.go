//go:build integration

package bootstrap_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp/whatsapptest"
	"github.com/Olmedo1996/omni/tests/testkit"
)

const customerWA = "5491155550010"

type callPermission struct {
	Enabled     bool       `json:"enabled"`
	Status      string     `json:"status"`
	ExpiresAt   *time.Time `json:"expires_at"`
	RequestedBy *string    `json:"requested_by"`
	CanRequest  bool       `json:"can_request"`
	CanCall     bool       `json:"can_call"`
}

type outboundCall struct {
	liveCall
	Direction string  `json:"direction"`
	StartedBy *string `json:"started_by"`
	SDPAnswer *string `json:"sdp_answer"`
}

func (w *callWorld) permission(c *testkit.Client, conv string) callPermission {
	w.t.Helper()
	return testkit.Decode[callPermission](w.t, c.Do(http.MethodGet, "/api/v1/conversations/"+conv+"/call-permission", ""), http.StatusOK)
}

func (w *callWorld) start(c *testkit.Client, conv string) outboundCall {
	w.t.Helper()
	return testkit.Decode[outboundCall](w.t, c.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/calls",
		`{"sdp_offer":"`+jsonSDP+`"}`), http.StatusCreated)
}

const jsonSDP = `v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=-\r\nt=0 0\r\nm=audio 9 UDP/TLS/RTP/SAVPF 111\r\n`

func (w *callWorld) outbound(c *testkit.Client, id string) outboundCall {
	w.t.Helper()
	return testkit.Decode[outboundCall](w.t, c.Do(http.MethodGet, "/api/v1/calls/"+id, ""), http.StatusOK)
}

// lastConnect is the provider id of the last call omni started at WhatsApp.
func (w *callWorld) lastConnect() whatsapptest.CallAction {
	w.t.Helper()
	var last whatsapptest.CallAction
	for _, a := range w.meta.CallActions() {
		if a.Action == "connect" {
			last = a
		}
	}
	require.NotEmpty(w.t, last.CallID, "omni started no call")
	return last
}

func (w *callWorld) customerState(callID, state string) {
	w.t.Helper()
	w.post(whatsapptest.CallStatusWebhook(waNumber, callID, customerWA, state, time.Now()))
}

// Spec 0069 §9: the agent asks the customer for permission (once a day), the customer allows
// it, the agent calls, the customer's phone answers and takes the call, and the hang-up ends it.
func TestCalls_OutboundPermissionAndCall(t *testing.T) {
	w := newCallWorld(t)
	conv := w.conversation(customerWA).ID

	p := w.permission(w.ana, conv)
	require.True(t, p.Enabled)
	require.Equal(t, "none", p.Status)
	require.True(t, p.CanRequest)
	require.False(t, p.CanCall)
	// Without permission WhatsApp refuses the call: nothing is recorded.
	rec := w.ana.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/calls", `{"sdp_offer":"`+jsonSDP+`"}`)
	require.Equal(t, http.StatusConflict, rec.Code)
	require.Contains(t, rec.Body.String(), "call_permission_needed")
	require.Equal(t, 0, w.e.Count(`SELECT count(*) FROM calls WHERE tenant_id = $1`, w.tenant))

	rec = w.ana.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/call-permission", "")
	require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
	asked := w.lastSent()
	require.Equal(t, "interactive", asked.Type)
	require.Equal(t, "call_permission_request", asked.Interactive)
	require.Equal(t, customerWA, asked.To)
	p = w.permission(w.bob, conv)
	require.Equal(t, "requested", p.Status)
	require.Equal(t, w.ana.UserID.String(), *p.RequestedBy)
	require.False(t, p.CanRequest)
	// Once a day: a second request, by anyone, is refused and sends nothing.
	rec = w.bob.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/call-permission", "")
	require.Equal(t, http.StatusConflict, rec.Code)
	require.Contains(t, rec.Body.String(), "permission_recently_requested")
	require.Equal(t, asked.ID, w.lastSent().ID)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = 'call_permission' AND fields[1] = 'requested' AND target_id IS NULL`, w.tenant))

	w.post(w.meta.PermissionReplyWebhook(waNumber, whatsapptest.PermissionReply{
		WAMID: "wamid.perm-yes", From: customerWA, Name: "Beto", Accept: true, Context: asked.ID, At: time.Now(),
	}))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = 'call_permission' AND fields[1] = 'accepted' AND fields[2] <> ''`, w.tenant))
	require.Equal(t, 0, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND provider_message_id = 'wamid.perm-yes'`, w.tenant),
		"the answer is a line of the conversation, not a message")
	p = w.permission(w.ana, conv)
	require.Equal(t, "temporary", p.Status)
	require.NotNil(t, p.ExpiresAt)
	require.True(t, p.CanCall)

	c := w.start(w.ana, conv)
	require.Equal(t, "outbound", c.Direction)
	require.Equal(t, "ringing", c.Status)
	require.Equal(t, w.ana.UserID.String(), *c.StartedBy)
	require.False(t, c.RingsForMe)
	connect := w.lastConnect()
	require.Equal(t, customerWA, connect.To)
	require.Contains(t, connect.SDP, "m=audio")
	// The caller sees the call in their window; it rings for nobody in omni.
	ls := w.live(w.ana)
	require.Len(t, ls, 1)
	require.False(t, ls[0].RingsForMe)
	require.Empty(t, w.live(w.bob))
	// One call at a time.
	rec = w.ana.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/calls", `{"sdp_offer":"`+jsonSDP+`"}`)
	require.Equal(t, http.StatusConflict, rec.Code)
	require.Contains(t, rec.Body.String(), "agent_busy")

	// The customer's phone answers the offer, then takes the call.
	w.post(whatsapptest.CallWebhook(waNumber, whatsapptest.Call{ID: connect.CallID, From: customerWA, Outbound: true, Event: "connect",
		SDP: "v=0\r\no=- 3 3 IN IP4 127.0.0.1\r\n", At: time.Now()}))
	got := w.outbound(w.ana, c.ID)
	require.NotNil(t, got.SDPAnswer)
	require.Contains(t, *got.SDPAnswer, "o=- 3 3")
	require.Nil(t, w.outbound(w.bob, c.ID).SDPAnswer, "only the caller gets the answer")
	w.customerState(connect.CallID, "RINGING")
	require.Equal(t, "ringing", w.outbound(w.ana, c.ID).Status)
	w.customerState(connect.CallID, "ACCEPTED")
	got = w.outbound(w.ana, c.ID)
	require.Equal(t, "in_progress", got.Status)
	require.Equal(t, w.ana.UserID.String(), *got.AcceptedBy)

	w.post(whatsapptest.CallWebhook(waNumber, whatsapptest.Call{ID: connect.CallID, From: customerWA, Outbound: true, Event: "terminate",
		Status: "COMPLETED", End: time.Now(), Start: time.Now().Add(-30 * time.Second), Duration: 30, At: time.Now()}))
	got = w.outbound(w.ana, c.ID)
	require.Equal(t, "completed", got.Status)
	require.Equal(t, 30, *got.Duration)
	require.Nil(t, got.SDPAnswer)
	require.Empty(t, w.live(w.ana))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = 'call_started' AND fields[1] = 'outbound' AND actor_id = $2`, w.tenant, w.ana.UserID))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = 'call_ended' AND fields[1] = 'completed' AND actor_id = $2`, w.tenant, w.ana.UserID))
}

// Spec 0069 §9: the customer rejects the call; the caller cancels one that rings; one nobody
// answers ends when WhatsApp gives up, or when it rang too long.
func TestCalls_OutboundRejectCancelNoAnswer(t *testing.T) {
	w := newCallWorld(t)
	conv := w.conversation(customerWA).ID
	w.meta.SetCallPermission(customerWA, whatsapptest.Permission{Status: "permanent"})

	c := w.start(w.ana, conv)
	w.customerState(w.lastConnect().CallID, "REJECTED")
	got := w.outbound(w.ana, c.ID)
	require.Equal(t, "rejected", got.Status)
	require.Equal(t, "customer_rejected", *got.Reason)

	c = w.start(w.ana, conv)
	cancelled := w.lastConnect().CallID
	// Another agent cannot cancel it.
	require.Equal(t, http.StatusConflict, w.bob.Do(http.MethodPost, "/api/v1/calls/"+c.ID+"/end", "").Code)
	require.Equal(t, http.StatusNoContent, w.ana.Do(http.MethodPost, "/api/v1/calls/"+c.ID+"/end", "").Code)
	got = w.outbound(w.ana, c.ID)
	require.Equal(t, "no_answer", got.Status)
	require.Equal(t, "cancelled", *got.Reason)
	waitFor(t, "terminate sent to WhatsApp", func() bool { return w.actions(cancelled, "terminate") == 1 })
	// WhatsApp's late terminate of the cancelled call changes nothing.
	w.post(whatsapptest.CallWebhook(waNumber, whatsapptest.Call{ID: cancelled, From: customerWA, Outbound: true, Event: "terminate", At: time.Now()}))
	require.Equal(t, "cancelled", *w.outbound(w.ana, c.ID).Reason)

	c = w.start(w.ana, conv)
	w.post(whatsapptest.CallWebhook(waNumber, whatsapptest.Call{ID: w.lastConnect().CallID, From: customerWA, Outbound: true, Event: "terminate", At: time.Now()}))
	got = w.outbound(w.ana, c.ID)
	require.Equal(t, "no_answer", got.Status)
	require.Nil(t, got.Reason)

	c = w.start(w.ana, conv)
	stale := w.lastConnect().CallID
	w.e.Exec(`UPDATE calls SET ringing_at = now() - interval '5 minutes' WHERE id = $1`, c.ID)
	waitFor(t, "the sweep ends the call", func() bool { return w.outbound(w.ana, c.ID).Status == "no_answer" })
	waitFor(t, "terminate sent to WhatsApp", func() bool { return w.actions(stale, "terminate") == 1 })
	require.Equal(t, 4, w.e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = 'call_ended'`, w.tenant))
}

// Spec 0069 §9: with calls off the inbox neither asks nor calls.
func TestCalls_OutboundCallsOff(t *testing.T) {
	w := newCallWorld(t)
	conv := w.conversation(customerWA).ID
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox.ID+"/call-settings", settingsBody(false, false, 1)).Code)
	require.False(t, w.permission(w.ana, conv).Enabled)
	for _, path := range []string{"/call-permission", "/calls"} {
		rec := w.ana.Do(http.MethodPost, "/api/v1/conversations/"+conv+path, `{"sdp_offer":"`+jsonSDP+`"}`)
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, path)
		require.Contains(t, rec.Body.String(), "calls_off")
	}
}
