//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

var surveyLink = regexp.MustCompile(`/survey/([A-Za-z0-9_-]{64})`)

// surveysDone waits until every queued survey decision ran.
func surveysDone(t *testing.T, w *automationWorld, before int) {
	t.Helper()
	w.wait("survey decision ran", func() bool {
		return w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'csat.send' AND state = 'completed'`) > before &&
			w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'csat.send' AND state IN ('available', 'running', 'retryable', 'scheduled')`) == 0
	})
}

func sendJobs(w *automationWorld) int {
	return w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'csat.send' AND state = 'completed'`)
}

type publicSurvey struct {
	Company  string `json:"company"`
	Open     bool   `json:"open"`
	Response *struct {
		Rating  int    `json:"rating"`
		Comment string `json:"comment"`
	} `json:"response"`
}

type csatReport struct {
	Sent         int64    `json:"sent"`
	Responses    int64    `json:"responses"`
	Satisfied    int64    `json:"satisfied"`
	Score        *float64 `json:"score"`
	ResponseRate *float64 `json:"response_rate"`
	ByRating     []int64  `json:"by_rating"`
}

// Spec 0042 §12: a resolution nobody answered gets no survey; one that was answered gets one,
// once; the customer rates through the link and changes the rating while it is open; the
// conversation, the rules and the report see it; a closed survey takes nothing.
func TestCSAT_SurveyOnResolveAnswerAndReport(t *testing.T) {
	w := newAutomationWorld(t)
	anon := w.e.Anon()
	got := testkit.Decode[map[string]any](t, w.admin.Do(http.MethodGet, "/api/v1/inboxes/"+w.inbox+"/csat", ""), http.StatusOK)
	assert.Equal(t, false, got["enabled"])
	assert.EqualValues(t, 0, got["version"])
	assert.Equal(t, http.StatusForbidden, w.ana.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox+"/csat",
		`{"enabled":true,"message":"","window_days":7,"tag_rule":"none","tags":[],"version":0}`).Code, "an agent may not change it")
	assert.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox+"/csat",
		`{"enabled":true,"message":"","window_days":7,"tag_rule":"any","tags":[],"version":0}`).Code, "a tag rule needs tags")
	saved := testkit.Decode[map[string]any](t, w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox+"/csat",
		`{"enabled":true,"message":"¿Qué tal te atendimos?","window_days":7,"tag_rule":"none","tags":[],"version":0}`), http.StatusOK)
	assert.EqualValues(t, 1, saved["version"])
	assert.Equal(t, http.StatusConflict, w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox+"/csat",
		`{"enabled":true,"message":"","window_days":7,"tag_rule":"none","tags":[],"version":0}`).Code, "a stale version")

	w.rule(`{"name":"Mala nota","event":"csat_received","conditions":{"match":"all","conditions":[{"field":"csat_rating","op":"in","values":["1","2"]}]},
		"actions":[{"type":"add_tags","tags":["mala-nota"]}]}`)

	// Nobody of the team answered: no survey.
	conv := w.write("c1", "hola")
	before := sendJobs(w)
	resolveConversation(t, w.admin, conv)
	surveysDone(t, w, before)
	require.Equal(t, 0, w.e.Count(`SELECT count(*) FROM csat_surveys WHERE conversation_id = $1`, conv))

	// The contact writes again, the team answers, and the conversation is resolved.
	require.Equal(t, conv, w.write("c1", "sigo sin respuesta"), "the conversation reopens")
	reply(t, w.admin, conv, "message", "ya lo resolvemos", "r1")
	before = sendJobs(w)
	resolveConversation(t, w.admin, conv)
	surveysDone(t, w, before)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM csat_surveys WHERE conversation_id = $1`, conv))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'csat_sent'`, conv))
	var body, label string
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT body, coalesce(sender_label, '') FROM messages
		WHERE conversation_id = $1 AND direction = 'outgoing' ORDER BY seq DESC LIMIT 1`, conv).Scan(&body, &label))
	assert.Contains(t, body, "¿Qué tal te atendimos?")
	assert.Equal(t, "csat", label)
	m := surveyLink.FindStringSubmatch(body)
	require.Len(t, m, 2, "the message carries the survey's link")
	token := m[1]
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND status = 'resolved'`, conv),
		"sending the survey keeps the conversation resolved")

	// A repeated decision of the same resolution sends nothing again.
	w.e.Exec(`INSERT INTO river_job (kind, args, queue, max_attempts, state, priority, metadata)
		SELECT kind, args, queue, max_attempts, 'available', priority, metadata FROM river_job WHERE kind = 'csat.send' ORDER BY id DESC LIMIT 1`)
	surveysDone(t, w, sendJobs(w))
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM csat_surveys WHERE conversation_id = $1`, conv))
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND sender_label = 'csat'`, conv))

	// The customer opens the link: the company, open, no answer yet.
	ps := testkit.Decode[publicSurvey](t, anon.Do(http.MethodGet, "/api/public/v1/surveys/"+token, ""), http.StatusOK)
	assert.Equal(t, "Acme", ps.Company)
	assert.True(t, ps.Open)
	assert.Nil(t, ps.Response)
	assert.Equal(t, http.StatusNotFound, anon.Do(http.MethodGet, "/api/public/v1/surveys/nope", "").Code)
	assert.Equal(t, http.StatusUnprocessableEntity, anon.Do(http.MethodPut, "/api/public/v1/surveys/"+token, `{"rating":9}`).Code)

	// A 2 with a comment: the history shows it and the rule reacts.
	ps = testkit.Decode[publicSurvey](t, anon.Do(http.MethodPut, "/api/public/v1/surveys/"+token, `{"rating":2,"comment":"tardaron mucho"}`), http.StatusOK)
	require.NotNil(t, ps.Response)
	assert.Equal(t, 2, ps.Response.Rating)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'csat_received' AND reason = '2'`, conv))
	w.wait("the rule on the rating ran", func() bool {
		return w.e.Count(`SELECT count(*) FROM conversation_tags WHERE conversation_id = $1 AND tag = 'mala-nota'`, conv) == 1
	})
	// The same answer again writes no second line; a new rating does.
	anon.Do(http.MethodPut, "/api/public/v1/surveys/"+token, `{"rating":2,"comment":"tardaron mucho"}`)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'csat_received'`, conv))
	testkit.Decode[publicSurvey](t, anon.Do(http.MethodPut, "/api/public/v1/surveys/"+token, `{"rating":5,"comment":"al final bien"}`), http.StatusOK)
	assert.Equal(t, 2, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'csat_received'`, conv))

	surveys := testkit.Decode[struct {
		Items []struct {
			Response *struct {
				Rating  int    `json:"rating"`
				Comment string `json:"comment"`
			} `json:"response"`
		} `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv+"/csat", ""), http.StatusOK)
	require.Len(t, surveys.Items, 1)
	require.NotNil(t, surveys.Items[0].Response)
	assert.Equal(t, 5, surveys.Items[0].Response.Rating)
	assert.Equal(t, "al final bien", surveys.Items[0].Response.Comment)

	// The report of the day.
	day := time.Now().UTC()
	q := "?from=" + day.AddDate(0, 0, -1).Format(time.DateOnly) + "&to=" + day.AddDate(0, 0, 1).Format(time.DateOnly)
	rep := testkit.Decode[csatReport](t, w.admin.Do(http.MethodGet, "/api/v1/reports/csat"+q, ""), http.StatusOK)
	assert.EqualValues(t, 1, rep.Sent)
	assert.EqualValues(t, 1, rep.Responses)
	assert.EqualValues(t, 1, rep.Satisfied)
	require.NotNil(t, rep.Score)
	assert.InDelta(t, 100, *rep.Score, 0.001)
	assert.Equal(t, []int64{0, 0, 0, 0, 1}, rep.ByRating)
	assert.Equal(t, http.StatusForbidden, w.ana.Do(http.MethodGet, "/api/v1/reports/csat"+q, "").Code, "an agent has no company report")
	mine := testkit.Decode[csatReport](t, w.ana.Do(http.MethodGet, "/api/v1/reports/csat/me"+q, ""), http.StatusOK)
	assert.EqualValues(t, 0, mine.Sent, "ana resolved nothing")
	list := testkit.Decode[struct {
		Items []struct {
			Rating      int    `json:"rating"`
			ContactName string `json:"contact_name"`
		} `json:"items"`
		NextCursor *string `json:"next_cursor"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/reports/csat/responses"+q+"&rating=5", ""), http.StatusOK)
	require.Len(t, list.Items, 1)
	assert.Nil(t, list.NextCursor)
	assert.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodGet, "/api/v1/reports/csat/responses"+q+"&cursor=bad", "").Code)

	// Another resolution within 24 hours gets no second survey.
	require.Equal(t, conv, w.write("c1", "una cosa más"))
	reply(t, w.admin, conv, "message", "claro", "r2")
	before = sendJobs(w)
	resolveConversation(t, w.admin, conv)
	surveysDone(t, w, before)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM csat_surveys WHERE conversation_id = $1`, conv))

	// Closed: the answer stays as it was.
	w.e.Exec(`UPDATE csat_surveys SET expires_at = now() - interval '1 second' WHERE conversation_id = $1`, conv)
	assert.Equal(t, http.StatusGone, anon.Do(http.MethodPut, "/api/public/v1/surveys/"+token, `{"rating":1}`).Code)
	ps = testkit.Decode[publicSurvey](t, anon.Do(http.MethodGet, "/api/public/v1/surveys/"+token, ""), http.StatusOK)
	assert.False(t, ps.Open)
	assert.Equal(t, 5, ps.Response.Rating)
}
