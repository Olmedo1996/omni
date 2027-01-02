//go:build integration

package bootstrap_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type campaignOut struct {
	ID          string  `json:"id"`
	Status      string  `json:"status"`
	Version     int     `json:"version"`
	PauseReason *string `json:"pause_reason"`
}

type campaignReport struct {
	Total, Pending, Sending, Sent, Failed, Skipped int
	Delivered, Read, Replied                       int
	Reasons                                        map[string]int
	Campaign                                       campaignOut
}

func (w *waEnv) contact(name, phone string) string {
	w.t.Helper()
	body := fmt.Sprintf(`{"name":%q}`, name)
	if phone != "" {
		body = fmt.Sprintf(`{"name":%q,"phone":%q}`, name, phone)
	}
	return testkit.Decode[struct {
		ID string `json:"id"`
	}](w.t, w.admin.Do(http.MethodPost, "/api/v1/contacts", body), http.StatusCreated).ID
}

func (w *waEnv) consent(contact, status string) {
	w.t.Helper()
	require.Equal(w.t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/contacts/"+contact+"/consent", `{"status":"`+status+`"}`).Code)
}

func (w *waEnv) report(id string) campaignReport {
	w.t.Helper()
	return testkit.Decode[campaignReport](w.t, w.admin.Do(http.MethodGet, "/api/v1/campaigns/"+id+"/report", ""), http.StatusOK)
}

func (w *waEnv) templatesTo(to string) int {
	n := 0
	for _, s := range w.meta.Sent() {
		if s.Type == "template" && s.To == to {
			n++
		}
	}
	return n
}

// Spec 0059 §12 through the whole stack with a fake Meta: consent by hand and by an opt-out
// word (with its reply), the audience preview, a campaign that sends once to whom it may
// with each contact's variables, leaves out the rest with their reasons, completes, counts
// a reply, and the state changes of another campaign.
func TestCampaigns_SendConsentAndReport(t *testing.T) {
	w := newWhatsApp(t)
	sup := w.e.Login(mustUser(w.e, "sup@example.com", w.tenant, "supervisor"))
	sup.Activate(w.tenant)
	agent := w.e.Login(mustUser(w.e, "agent@example.com", w.tenant, "agent"))
	agent.Activate(w.tenant)

	// The company's words, with a reply to an opt-out.
	m := testkit.Decode[map[string]any](t, w.admin.Do(http.MethodGet, "/api/v1/tenant/marketing", ""), http.StatusOK)
	assert.EqualValues(t, 0, m["version"])
	assert.Contains(t, m["opt_out_words"], "BAJA")
	require.Equal(t, http.StatusForbidden, sup.Do(http.MethodPut, "/api/v1/tenant/marketing", `{}`).Code)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/tenant/marketing",
		`{"opt_out_words":["baja","stop"],"opt_out_reply":"Listo, no te escribimos más.","opt_in_words":["alta"],"opt_in_reply":"","version":0}`).Code)

	// A customer who writes and then unsubscribes with a word: consent revoked, reply sent.
	at := time.Now().UTC().Add(-time.Minute)
	w.inbound("wamid.k1", "5491100000009", "Hola", at)
	w.inbound("wamid.k2", "5491100000009", "¡Baja!", at.Add(time.Second))
	waitFor(t, "consent revoked by the word", func() bool {
		return w.e.Count(`SELECT count(*) FROM contacts WHERE tenant_id = $1 AND marketing_consent = 'revoked'`, w.tenant) == 1
	})
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM contact_consent_events WHERE tenant_id = $1 AND source = 'keyword' AND status = 'revoked'`, w.tenant))
	waitFor(t, "reply to the opt-out word", func() bool {
		for _, s := range w.meta.Sent() {
			if s.To == "5491100000009" && s.Text == "Listo, no te escribimos más." {
				return true
			}
		}
		return false
	})
	// A longer message with the word inside changes nothing.
	w.inbound("wamid.k3", "5491100000009", "no quiero que me den de baja todavía", at.Add(2*time.Second))

	// Contacts imported with their phone, with and without consent.
	ana := w.contact("Ana Pérez", "+5491100000001")
	w.consent(ana, "granted")
	beto := w.contact("Beto", "+5491100000002")
	caro := w.contact("Caro", "+5491100000003")
	w.consent(caro, "granted")
	w.consent(caro, "revoked")
	dani := w.contact("Dani", "")
	w.consent(dani, "granted")
	_ = beto

	// Who may write and read campaigns.
	draft := fmt.Sprintf(`{"name":"Pedidos listos","inbox_id":%q,"template_name":"order_ready","template_language":"es",
		"variables":{"1":{"field":"first_name"},"2":{"text":"A-1"}},"consent_mode":"not_revoked","rate_per_minute":60}`, w.inbox.ID)
	require.Equal(t, http.StatusForbidden, sup.Do(http.MethodPost, "/api/v1/campaigns", draft).Code)
	require.Equal(t, http.StatusForbidden, agent.Do(http.MethodGet, "/api/v1/campaigns", "").Code)
	require.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPost, "/api/v1/campaigns",
		fmt.Sprintf(`{"name":"x","inbox_id":%q,"template_name":"order_ready","template_language":"es","variables":{"1":{"field":"secret"}}}`, w.inbox.ID)).Code)

	// The preview counts whom it would reach in each mode.
	prev := testkit.Decode[map[string]int](t, w.admin.Do(http.MethodPost, "/api/v1/campaigns/audience-preview", `{"consent_mode":"not_revoked"}`), http.StatusOK)
	assert.Equal(t, 5, prev["total"])
	assert.Equal(t, 2, prev["receivers"], "Ana and Beto: Caro and the customer unsubscribed, Dani has no phone")
	prev = testkit.Decode[map[string]int](t, w.admin.Do(http.MethodPost, "/api/v1/campaigns/audience-preview", `{"consent_mode":"granted"}`), http.StatusOK)
	assert.Equal(t, 1, prev["receivers"])

	c := testkit.Decode[campaignOut](t, w.admin.Do(http.MethodPost, "/api/v1/campaigns", draft), http.StatusCreated)
	require.Equal(t, "draft", c.Status)
	got := testkit.Decode[campaignOut](t, sup.Do(http.MethodGet, "/api/v1/campaigns/"+c.ID, ""), http.StatusOK)
	assert.Equal(t, c.ID, got.ID)
	assert.Equal(t, "campaign_invalid_transition", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/campaigns/"+c.ID+"/status",
		fmt.Sprintf(`{"action":"pause","version":%d}`, c.Version)), http.StatusConflict))
	assert.Equal(t, "version_conflict", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/campaigns/"+c.ID+"/status",
		`{"action":"schedule","version":99}`), http.StatusConflict))

	// Scheduled now: it starts, freezes its audience and sends.
	c = testkit.Decode[campaignOut](t, w.admin.Do(http.MethodPost, "/api/v1/campaigns/"+c.ID+"/status",
		fmt.Sprintf(`{"action":"schedule","version":%d}`, c.Version)), http.StatusOK)
	require.Equal(t, "scheduled", c.Status)
	waitFor(t, "campaign completed", func() bool { return w.report(c.ID).Campaign.Status == "completed" })
	rep := w.report(c.ID)
	assert.Equal(t, 5, rep.Total)
	assert.Equal(t, 2, rep.Sent)
	assert.Equal(t, 3, rep.Skipped)
	assert.Equal(t, map[string]int{"revoked": 2, "no_phone": 1}, rep.Reasons)
	// The messages go to Meta by the delivery job, after the campaign recorded them.
	waitFor(t, "templates at Meta", func() bool {
		return w.templatesTo("5491100000001") == 1 && w.templatesTo("5491100000002") == 1
	})
	assert.Equal(t, 0, w.templatesTo("5491100000003"))
	for _, s := range w.meta.Sent() {
		if s.Type == "template" && s.To == "5491100000001" {
			assert.Equal(t, map[string]string{"1": "Ana", "2": "A-1"}, s.Variables)
		}
	}
	// The messages are in the contacts' conversations, labelled with the campaign.
	assert.Equal(t, 2, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND content_type = 'template'
		AND sender_type = 'automation' AND client_message_id LIKE 'campaign:%'`, w.tenant))

	// Ana answers: the report counts a reply, and her answer joins the same contact.
	w.inbound("wamid.r1", "5491100000001", "Gracias, paso mañana", time.Now().UTC())
	waitFor(t, "reply counted", func() bool { return w.report(c.ID).Replied == 1 })
	list := testkit.Decode[struct {
		Items []struct {
			ContactName string `json:"contact_name"`
			Replied     bool   `json:"replied"`
		} `json:"items"`
	}](t, sup.Do(http.MethodGet, "/api/v1/campaigns/"+c.ID+"/recipients?state=replied", ""), http.StatusOK)
	require.Len(t, list.Items, 1)
	assert.Equal(t, "Ana Pérez", list.Items[0].ContactName)

	// A campaign for later: paused, resumed, cancelled; a draft deleted.
	later := testkit.Decode[campaignOut](t, w.admin.Do(http.MethodPost, "/api/v1/campaigns", draft), http.StatusCreated)
	at2 := time.Now().UTC().Add(48 * time.Hour).Format(time.RFC3339)
	later = testkit.Decode[campaignOut](t, w.admin.Do(http.MethodPost, "/api/v1/campaigns/"+later.ID+"/status",
		fmt.Sprintf(`{"action":"schedule","version":%d,"scheduled_at":%q}`, later.Version, at2)), http.StatusOK)
	later = testkit.Decode[campaignOut](t, w.admin.Do(http.MethodPost, "/api/v1/campaigns/"+later.ID+"/status",
		fmt.Sprintf(`{"action":"pause","version":%d}`, later.Version)), http.StatusOK)
	require.Equal(t, "paused", later.Status)
	later = testkit.Decode[campaignOut](t, w.admin.Do(http.MethodPost, "/api/v1/campaigns/"+later.ID+"/status",
		fmt.Sprintf(`{"action":"resume","version":%d}`, later.Version)), http.StatusOK)
	require.Equal(t, "scheduled", later.Status, "it never started: back to its time")
	assert.Equal(t, "campaign_not_editable", testkit.Code(t, w.admin.Do(http.MethodDelete,
		fmt.Sprintf("/api/v1/campaigns/%s?version=%d", later.ID, later.Version), ""), http.StatusConflict))
	later = testkit.Decode[campaignOut](t, w.admin.Do(http.MethodPost, "/api/v1/campaigns/"+later.ID+"/status",
		fmt.Sprintf(`{"action":"cancel","version":%d}`, later.Version)), http.StatusOK)
	require.Equal(t, "cancelled", later.Status)
	gone := testkit.Decode[campaignOut](t, w.admin.Do(http.MethodPost, "/api/v1/campaigns", draft), http.StatusCreated)
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, fmt.Sprintf("/api/v1/campaigns/%s?version=%d", gone.ID, gone.Version), "").Code)
	require.Equal(t, http.StatusNotFound, w.admin.Do(http.MethodGet, "/api/v1/campaigns/"+gone.ID, "").Code)

	// Nothing more went: each contact got the campaign once.
	assert.Equal(t, 1, w.templatesTo("5491100000001"))
}

// The last recipients of a campaign finish at the same time: one of them completes it at
// once, instead of each seeing the other still sending and leaving it to the next batch.
func TestCampaigns_LastSendsCompleteTogether(t *testing.T) {
	w := newWhatsApp(t)
	for i := range 30 {
		c := w.contact(fmt.Sprintf("Cliente %d", i), fmt.Sprintf("+54911000010%02d", i))
		w.consent(c, "granted")
	}
	draft := fmt.Sprintf(`{"name":"Todos juntos","inbox_id":%q,"template_name":"order_ready","template_language":"es",
		"variables":{"1":{"field":"first_name"},"2":{"text":"A-1"}},"consent_mode":"granted","rate_per_minute":60}`, w.inbox.ID)
	c := testkit.Decode[campaignOut](t, w.admin.Do(http.MethodPost, "/api/v1/campaigns", draft), http.StatusCreated)
	c = testkit.Decode[campaignOut](t, w.admin.Do(http.MethodPost, "/api/v1/campaigns/"+c.ID+"/status",
		fmt.Sprintf(`{"action":"schedule","version":%d}`, c.Version)), http.StatusOK)
	waitFor(t, "campaign completed", func() bool { return w.report(c.ID).Campaign.Status == "completed" })
	rep := w.report(c.ID)
	assert.Equal(t, 30, rep.Sent)
}
