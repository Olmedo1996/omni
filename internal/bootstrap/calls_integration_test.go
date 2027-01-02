//go:build integration

package bootstrap_test

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp/whatsapptest"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/tests/testkit"
)

const callOffer = "v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=-\r\nt=0 0\r\nm=audio 9 UDP/TLS/RTP/SAVPF 111\r\n"

type liveCall struct {
	ID         string  `json:"id"`
	Status     string  `json:"status"`
	Reason     *string `json:"reason"`
	RingsForMe bool    `json:"rings_for_me"`
	SDPOffer   *string `json:"sdp_offer"`
	AcceptedBy *string `json:"accepted_by"`
	Duration   *int    `json:"duration_seconds"`
	Contact    string  `json:"contact_name"`
}

type callWorld struct {
	*waEnv
	ana, bob *testkit.Client
}

// newCallWorld is a WhatsApp inbox with calls on and two agents who take calls and have the
// panel open; the customer wrote first, so the reply window is open.
func newCallWorld(t *testing.T, opts ...func(*config.Config)) *callWorld {
	t.Helper()
	w := &callWorld{waEnv: newWhatsApp(t, opts...)}
	w.ana = w.e.Login(mustUser(w.e, "ana@example.com", w.tenant, "agent"))
	w.ana.Activate(w.tenant)
	w.bob = w.e.Login(mustUser(w.e, "bob@example.com", w.tenant, "agent"))
	w.bob.Activate(w.tenant)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox.ID+"/members",
		`{"user_ids":["`+w.ana.UserID.String()+`","`+w.bob.UserID.String()+`"]}`).Code)
	for _, c := range []*testkit.Client{w.ana, w.bob} {
		require.Equal(t, http.StatusOK, c.Do(http.MethodPut, "/api/v1/me/call-availability", `{"accepts_calls":true}`).Code)
	}
	w.present()
	rec := w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox.ID+"/call-settings", settingsBody(true, false, 0))
	require.Equal(t, 1, testkit.Decode[struct {
		Version int `json:"version"`
	}](t, rec, http.StatusOK).Version)
	w.inbound("wamid.call-hello", "5491155550010", "hola", time.Now())
	return w
}

func settingsBody(enabled, hours bool, version int) string {
	b := map[bool]string{true: "true", false: "false"}
	return `{"enabled":` + b[enabled] + `,"missed_message":"Perdón, no pudimos atender. Te escribimos enseguida.","use_inbox_hours":` + b[hours] +
		`,"callback_permission":false,"permission_text":"","record":false,"transcribe":false,"version":` + strconv.Itoa(version) + `}`
}

func (w *callWorld) present() {
	for _, c := range []*testkit.Client{w.ana, w.bob} {
		w.e.Exec(`INSERT INTO agent_availability (tenant_id, user_id, last_seen_at) VALUES ($1, $2, now())
			ON CONFLICT (tenant_id, user_id) DO UPDATE SET last_seen_at = now()`, w.tenant, c.UserID)
	}
}

func (w *callWorld) ring(id string) {
	w.t.Helper()
	w.post(whatsapptest.CallWebhook(waNumber, whatsapptest.Call{ID: id, From: "5491155550010", Name: "Beto", Event: "connect", SDP: callOffer}))
}

func (w *callWorld) hangUp(id string, seconds int) {
	w.t.Helper()
	c := whatsapptest.Call{ID: id, From: "5491155550010", Event: "terminate", Status: "COMPLETED"}
	if seconds > 0 {
		c.End = time.Now()
		c.Start, c.Duration = c.End.Add(-time.Duration(seconds)*time.Second), seconds
	}
	w.post(whatsapptest.CallWebhook(waNumber, c))
}

func (w *callWorld) live(c *testkit.Client) []liveCall {
	w.t.Helper()
	return testkit.Decode[struct {
		Items []liveCall `json:"items"`
	}](w.t, c.Do(http.MethodGet, "/api/v1/calls/live", ""), http.StatusOK).Items
}

func (w *callWorld) call(provider string) liveCall {
	w.t.Helper()
	var id string
	require.NoError(w.t, w.e.DB.Pool.QueryRow(w.t.Context(), `SELECT id::text FROM calls WHERE tenant_id = $1 AND provider_call_id = $2`, w.tenant, provider).Scan(&id))
	return testkit.Decode[liveCall](w.t, w.admin.Do(http.MethodGet, "/api/v1/calls/"+id, ""), http.StatusOK)
}

func (w *callWorld) actions(callID, action string) int {
	n := 0
	for _, a := range w.meta.CallActions() {
		if a.CallID == callID && a.Action == action {
			n++
		}
	}
	return n
}

// Spec 0069 §6: a call rings both agents, the first who answers takes it (the other gets
// call_taken), WhatsApp gets pre_accept and accept with the answer, the conversation goes to
// who answered, and the customer's hang-up ends it with its seconds.
func TestCalls_RingAnswerHangUp(t *testing.T) {
	w := newCallWorld(t)
	require.Len(t, w.meta.CallSettingsSent(), 1)
	require.Contains(t, string(w.meta.CallSettingsSent()[0].Calling), `"status":"ENABLED"`)

	// The conversation is in the queue: who answers the call takes it. Auto-assignment is
	// turned off and its pending run waited for, so nothing hands it out again meanwhile.
	w.e.Exec(`UPDATE inboxes SET auto_assign = false WHERE tenant_id = $1`, w.tenant)
	waitFor(t, "auto-assignment settled", func() bool {
		return w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'assignments.assign_inbox' AND state IN ('available', 'running', 'retryable', 'scheduled')`) == 0
	})
	w.e.Exec(`UPDATE conversations SET assignee_id = NULL WHERE tenant_id = $1`, w.tenant)
	w.ring("wacid.A1")
	w.ring("wacid.A1") // Meta repeats a webhook: still one call
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM calls WHERE tenant_id = $1`, w.tenant))
	for _, c := range []*testkit.Client{w.ana, w.bob} {
		ls := w.live(c)
		require.Len(t, ls, 1)
		require.Equal(t, "ringing", ls[0].Status)
		require.True(t, ls[0].RingsForMe)
		require.NotNil(t, ls[0].SDPOffer)
		require.Equal(t, "Contacto 5491155550010", ls[0].Contact)
	}
	id := w.live(w.ana)[0].ID

	// Both answer at once: one takes it.
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, c := range []*testkit.Client{w.ana, w.bob} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = c.Do(http.MethodPost, "/api/v1/calls/"+id+"/accept", `{"sdp_answer":"v=0\r\no=- 2 2 IN IP4 127.0.0.1\r\n"}`).Code
		}()
	}
	wg.Wait()
	require.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, codes)
	winner, loser := w.ana, w.bob
	if codes[1] == http.StatusOK {
		winner, loser = w.bob, w.ana
	}
	require.Equal(t, 1, w.actions("wacid.A1", "pre_accept"))
	require.Equal(t, 1, w.actions("wacid.A1", "accept"))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM calls WHERE id = $1 AND status = 'in_progress' AND accepted_by = $2`, id, winner.UserID))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations c JOIN calls k ON k.conversation_id = c.id WHERE k.id = $1 AND c.assignee_id = $2`, id, winner.UserID))
	require.Empty(t, w.live(loser))
	// The call window keeps who is in the call present from any page, so the sweep does not
	// take the call as lost while they are on it (80 seconds ago is still inside the window, so the
	// sweep cannot end the call meanwhile).
	w.e.Exec(`UPDATE agent_availability SET last_seen_at = now() - interval '80 seconds' WHERE tenant_id = $1`, w.tenant)
	require.Len(t, w.live(winner), 1)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM agent_availability WHERE tenant_id = $1 AND user_id = $2 AND last_seen_at > now() - interval '10 seconds'`, w.tenant, winner.UserID))
	require.Equal(t, 0, w.e.Count(`SELECT count(*) FROM agent_availability WHERE tenant_id = $1 AND user_id = $2 AND last_seen_at > now() - interval '10 seconds'`, w.tenant, loser.UserID))
	// The other agent cannot hang up a call that is not theirs.
	require.Equal(t, http.StatusConflict, loser.Do(http.MethodPost, "/api/v1/calls/"+id+"/end", "").Code)

	w.hangUp("wacid.A1", 42)
	c := w.call("wacid.A1")
	require.Equal(t, "completed", c.Status)
	require.NotNil(t, c.Duration)
	require.Equal(t, 42, *c.Duration)
	require.Empty(t, w.live(winner))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = 'call_started'`, w.tenant))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = 'call_ended' AND fields[1] = 'completed' AND fields[3] = '42'`, w.tenant))
	// A late, repeated terminate changes nothing.
	w.hangUp("wacid.A1", 42)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = 'call_ended'`, w.tenant))
}

// Spec 0069 §8: every agent rejects, so the call is rejected at WhatsApp, missed, and the
// customer gets the inbox's message once.
func TestCalls_AllRejectIsMissedWithMessage(t *testing.T) {
	w := newCallWorld(t)
	w.ring("wacid.B1")
	id := w.live(w.ana)[0].ID
	require.Equal(t, http.StatusNoContent, w.ana.Do(http.MethodPost, "/api/v1/calls/"+id+"/reject", "").Code)
	require.Equal(t, "ringing", w.call("wacid.B1").Status)
	require.Empty(t, w.live(w.ana))
	require.Equal(t, http.StatusNoContent, w.bob.Do(http.MethodPost, "/api/v1/calls/"+id+"/reject", "").Code)
	c := w.call("wacid.B1")
	require.Equal(t, "missed", c.Status)
	require.Equal(t, "rejected", *c.Reason)
	waitFor(t, "reject sent to WhatsApp", func() bool { return w.actions("wacid.B1", "reject") == 1 })
	waitFor(t, "missed-call message", func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND body LIKE 'Perdón, no pudimos atender%'`, w.tenant) == 1
	})
	require.Equal(t, http.StatusConflict, w.ana.Do(http.MethodPost, "/api/v1/calls/"+id+"/accept", `{"sdp_answer":"v=0\r\n"}`).Code)
}

// Spec 0069 §5: with nobody who takes calls the call is rejected at once; a customer who
// hangs up while it rings leaves a missed call; outside the inbox's hours it is missed too.
func TestCalls_MissedReasons(t *testing.T) {
	w := newCallWorld(t)

	w.ring("wacid.C1")
	w.hangUp("wacid.C1", 0)
	c := w.call("wacid.C1")
	require.Equal(t, "missed", c.Status)
	require.Equal(t, "nobody_answered", *c.Reason)

	for _, a := range []*testkit.Client{w.ana, w.bob} {
		require.Equal(t, http.StatusOK, a.Do(http.MethodPut, "/api/v1/me/call-availability", `{"accepts_calls":false}`).Code)
	}
	w.ring("wacid.C2")
	c = w.call("wacid.C2")
	require.Equal(t, "missed", c.Status)
	require.Equal(t, "nobody_available", *c.Reason)
	waitFor(t, "reject sent to WhatsApp", func() bool { return w.actions("wacid.C2", "reject") == 1 })
	for _, a := range []*testkit.Client{w.ana, w.bob} {
		require.Equal(t, http.StatusOK, a.Do(http.MethodPut, "/api/v1/me/call-availability", `{"accepts_calls":true}`).Code)
	}

	// Today is closed in the inbox's hours (UTC), every other day is open.
	days := make([]string, 7)
	for i := range days {
		days[i] = `{"mode":"all_day"}`
	}
	days[time.Now().UTC().Weekday()] = `{"mode":"closed"}`
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox.ID+"/auto-replies",
		`{"time_zone":"UTC","hours":[`+strings.Join(days, ",")+`],"greeting_message":"","out_of_office_message":"","version":0}`).Code)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox.ID+"/call-settings", settingsBody(true, true, 1)).Code)
	sent := w.meta.CallSettingsSent()
	require.Contains(t, string(sent[len(sent)-1].Calling), `"timezone_id":"UTC"`)
	w.ring("wacid.C3")
	c = w.call("wacid.C3")
	require.Equal(t, "missed", c.Status)
	require.Equal(t, "outside_hours", *c.Reason)
}

// Spec 0069 §4: WhatsApp refuses the settings, nothing is saved; an agent may not read them.
func TestCalls_SettingsRefusedAndPermissions(t *testing.T) {
	w := newCallWorld(t)
	w.meta.RefuseCallSettings(true)
	rec := w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox.ID+"/call-settings", settingsBody(false, false, 1))
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	require.Contains(t, rec.Body.String(), "provider_rejected")
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM inbox_call_settings WHERE tenant_id = $1 AND enabled AND version = 1`, w.tenant))
	require.Equal(t, http.StatusForbidden, w.ana.Do(http.MethodGet, "/api/v1/inboxes/"+w.inbox.ID+"/call-settings", "").Code)
	require.Equal(t, http.StatusConflict, w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox.ID+"/call-settings", settingsBody(false, false, 0)).Code)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM audit_events WHERE tenant_id = $1 AND action = 'inbox.call_settings_changed'`, w.tenant))
}
