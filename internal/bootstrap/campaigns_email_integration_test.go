//go:build integration

package bootstrap_test

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

var unsubscribeRE = regexp.MustCompile(`/api/public/v1/unsubscribe/([A-Za-z0-9_-]{64})`)

// Spec 0059 PR 2 through the whole stack with a fake mail server: an email campaign sends
// each contact its rendered mail with List-Unsubscribe once, leaves out who has no address,
// and the link of the mail reads without changing anything and unsubscribes on its post,
// the same any number of times.
func TestCampaigns_EmailUnsubscribe(t *testing.T) {
	w := newEmail(t)
	mk := func(name, addr string) string {
		body := fmt.Sprintf(`{"name":%q}`, name)
		if addr != "" {
			body = fmt.Sprintf(`{"name":%q,"email":%q}`, name, addr)
		}
		return testkit.Decode[struct {
			ID string `json:"id"`
		}](t, w.admin.Do(http.MethodPost, "/api/v1/contacts", body), http.StatusCreated).ID
	}
	ana := mk("Ana Pérez", "ana@cliente.test")
	mk("Beto", "beto@cliente.test")
	mk("Sin correo", "")
	_ = ana

	// A WhatsApp template is not a mail: the inbox must be an email one and the text valid.
	require.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPost, "/api/v1/campaigns",
		fmt.Sprintf(`{"name":"x","inbox_id":%q,"channel":"email","email_subject":"Hola {{secret}}","email_body":"b"}`, w.inbox)).Code)

	prev := testkit.Decode[map[string]int](t, w.admin.Do(http.MethodPost, "/api/v1/campaigns/audience-preview",
		`{"consent_mode":"not_revoked","channel":"email"}`), http.StatusOK)
	assert.Equal(t, 3, prev["total"])
	assert.Equal(t, 2, prev["receivers"])
	assert.Equal(t, 1, prev["no_email"])

	draft := fmt.Sprintf(`{"name":"Novedades","inbox_id":%q,"channel":"email","consent_mode":"not_revoked",
		"email_subject":"Hola {{first_name}}","email_body":"Tenemos novedades para ti, {{first_name}}.","rate_per_minute":60}`, w.inbox)
	c := testkit.Decode[campaignOut](t, w.admin.Do(http.MethodPost, "/api/v1/campaigns", draft), http.StatusCreated)
	c = testkit.Decode[campaignOut](t, w.admin.Do(http.MethodPost, "/api/v1/campaigns/"+c.ID+"/status",
		fmt.Sprintf(`{"action":"schedule","version":%d}`, c.Version)), http.StatusOK)
	waitFor(t, "campaign completed", func() bool {
		r := testkit.Decode[campaignReport](t, w.admin.Do(http.MethodGet, "/api/v1/campaigns/"+c.ID+"/report", ""), http.StatusOK)
		return r.Campaign.Status == "completed"
	})
	rep := testkit.Decode[campaignReport](t, w.admin.Do(http.MethodGet, "/api/v1/campaigns/"+c.ID+"/report", ""), http.StatusOK)
	assert.Equal(t, 2, rep.Sent)
	assert.Equal(t, map[string]int{"no_email": 1}, rep.Reasons)

	waitFor(t, "mails at the server", func() bool { return len(w.srv.Sent()) == 2 })
	var raw string
	for _, s := range w.srv.Sent() {
		if s.To[0] == "ana@cliente.test" {
			raw = string(s.Raw)
		}
	}
	require.NotEmpty(t, raw)
	assert.Contains(t, raw, "Subject: Hola Ana")
	assert.Contains(t, raw, "List-Unsubscribe-Post: List-Unsubscribe=One-Click")
	m := unsubscribeRE.FindStringSubmatch(raw)
	require.Len(t, m, 2)
	tok := m[1]
	assert.Contains(t, raw, "/unsubscribe/"+tok)

	anon := w.e.Anon()
	path := "/api/public/v1/unsubscribe/" + tok
	st := testkit.Decode[map[string]bool](t, anon.Do(http.MethodGet, path, ""), http.StatusOK)
	assert.False(t, st["unsubscribed"], "opening the link changes nothing")
	assert.Equal(t, 0, w.e.Count(`SELECT count(*) FROM contacts WHERE tenant_id = $1 AND marketing_consent = 'revoked'`, w.tenant))

	r := anon.DoRaw(http.MethodPost, path, strings.NewReader("List-Unsubscribe=One-Click"), "application/x-www-form-urlencoded")
	require.Equal(t, http.StatusOK, r.Code)
	for range 2 {
		st = testkit.Decode[map[string]bool](t, anon.Do(http.MethodPost, path, ""), http.StatusOK)
		assert.True(t, st["unsubscribed"])
	}
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM contact_consent_events WHERE tenant_id = $1 AND source = 'email_link'`, w.tenant))
	st = testkit.Decode[map[string]bool](t, anon.Do(http.MethodGet, path, ""), http.StatusOK)
	assert.True(t, st["unsubscribed"])

	// A made-up token of the right shape, and a malformed one, find nothing.
	require.Equal(t, http.StatusNotFound, anon.Do(http.MethodGet, "/api/public/v1/unsubscribe/"+strings.Repeat("A", 22)+tok[22:], "").Code)
	require.Equal(t, http.StatusNotFound, anon.Do(http.MethodPost, "/api/public/v1/unsubscribe/corto", "").Code)

	// The next email campaign leaves Ana out.
	prev = testkit.Decode[map[string]int](t, w.admin.Do(http.MethodPost, "/api/v1/campaigns/audience-preview",
		`{"consent_mode":"not_revoked","channel":"email"}`), http.StatusOK)
	assert.Equal(t, 1, prev["receivers"])
}
