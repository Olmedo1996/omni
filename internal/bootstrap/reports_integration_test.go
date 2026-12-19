//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/analytics"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type reportCard struct {
	Metric    string   `json:"metric"`
	CountedBy string   `json:"counted_by"`
	Count     int64    `json:"count"`
	Average   *float64 `json:"average"`
	Median    *float64 `json:"median"`
}

type reportSummary struct {
	TimeZone  string       `json:"time_zone"`
	UpdatedAt *string      `json:"updated_at"`
	Current   []reportCard `json:"current"`
	Previous  []reportCard `json:"previous"`
}

func (s reportSummary) card(metric string) reportCard {
	for _, c := range s.Current {
		if c.Metric == metric {
			return c
		}
	}
	return reportCard{}
}

type reportTable struct {
	Rows []struct {
		ID    string       `json:"id"`
		Name  string       `json:"name"`
		Gone  bool         `json:"gone"`
		Cards []reportCard `json:"cards"`
	} `json:"rows"`
}

// today is the company's day (the test company is in UTC).
func reportToday() string { return time.Now().UTC().Format(time.DateOnly) }

func rollup(t *testing.T, e *testkit.Env) {
	t.Helper()
	_, err := analytics.New(analytics.Deps{Pool: e.DB.Pool}).Rollup(context.Background())
	require.NoError(t, err)
}

func resolveConversation(t *testing.T, c *testkit.Client, id string) {
	t.Helper()
	v := testkit.Decode[struct {
		Version int `json:"version"`
	}](t, c.Do(http.MethodGet, "/api/v1/conversations/"+id, ""), http.StatusOK).Version
	c.Extra = map[string]string{"If-Match": `"` + itoa(v) + `"`}
	defer func() { c.Extra = nil }()
	require.Equal(t, http.StatusOK, c.Do(http.MethodPost, "/api/v1/conversations/"+id+"/resolve", "").Code)
}

func reply(t *testing.T, c *testkit.Client, id, kind, body, cid string) {
	t.Helper()
	require.Equal(t, http.StatusCreated, c.Do(http.MethodPost, "/api/v1/conversations/"+id+"/messages",
		`{"kind":"`+kind+`","body":"`+body+`","client_message_id":"`+cid+`"}`).Code)
}

// Spec 0033 §12: one conversation reopened and resolved twice, with a greeting of the inbox
// and a note, gives exact numbers in the summary, the tables, «Mis métricas» and live.
func TestReports_CountWhatHappened(t *testing.T) {
	w := newAutomationWorld(t)
	// A greeting of the inbox (always open) must not count as the first response.
	open := strings.Repeat(`{"mode":"all_day"},`, 6) + `{"mode":"all_day"}`
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox+"/auto-replies",
		`{"hours":[`+open+`],"greeting_message":"Hola, ya te leemos","version":0}`).Code)

	conv := w.write("c1", "hola, necesito ayuda")
	w.wait("greeting sent", func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND sender_type = 'automation'`, conv) == 1
	})
	assert.Equal(t, 0, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND first_reply_at IS NOT NULL`, conv),
		"a greeting is not a first reply")
	reply(t, w.admin, conv, "note", "mirando", "n1") // a note is not a reply either
	assert.Equal(t, 0, w.e.Count(`SELECT count(*) FROM report_events WHERE conversation_id = $1 AND kind = 'first_response'`, conv))
	reply(t, w.admin, conv, "message", "te ayudo", "r1")
	resolveConversation(t, w.admin, conv)

	// The contact writes again: the conversation reopens and a second cycle starts.
	w.write("c1", "una cosa más")
	w.wait("reopened", func() bool {
		return w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND status = 'open'`, conv) == 1
	})
	reply(t, w.admin, conv, "message", "listo", "r2")
	resolveConversation(t, w.admin, conv)

	// Another conversation stays open without a reply.
	other := w.write("c2", "¿hay alguien?")
	require.NotEqual(t, conv, other)

	rollup(t, w.e)
	day := reportToday()
	q := "?from=" + day + "&to=" + day

	sum := testkit.Decode[reportSummary](t, w.admin.Do(http.MethodGet, "/api/v1/reports/summary"+q, ""), http.StatusOK)
	assert.Equal(t, "UTC", sum.TimeZone)
	assert.NotNil(t, sum.UpdatedAt)
	assert.EqualValues(t, 2, sum.card("conversations_created").Count)
	assert.EqualValues(t, 2, sum.card("conversations_resolved").Count)
	assert.EqualValues(t, 1, sum.card("conversations_reopened").Count)
	assert.EqualValues(t, 3, sum.card("messages_received").Count)
	assert.EqualValues(t, 2, sum.card("messages_sent").Count, "the greeting and the note are not counted")
	first := sum.card("first_response_time")
	assert.EqualValues(t, 2, first.Count, "one first response per cycle")
	assert.Equal(t, "replied", first.CountedBy)
	require.NotNil(t, first.Average)
	require.NotNil(t, first.Median)
	assert.EqualValues(t, 2, sum.card("customer_waiting_time").Count)
	assert.EqualValues(t, 2, sum.card("resolution_time").Count)

	// The series of the same range gives the same total (no mismatch with the summary).
	series := testkit.Decode[struct {
		Points []struct {
			Count int64 `json:"count"`
		} `json:"points"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/reports/series"+q+"&metric=conversations_resolved", ""), http.StatusOK)
	var total int64
	for _, p := range series.Points {
		total += p.Count
	}
	assert.EqualValues(t, 2, total)

	agents := testkit.Decode[reportTable](t, w.admin.Do(http.MethodGet, "/api/v1/reports/agents"+q, ""), http.StatusOK)
	require.NotEmpty(t, agents.Rows)
	found := false
	for _, r := range agents.Rows {
		for _, c := range r.Cards {
			if c.Metric == "messages_sent" && c.Count == 2 {
				found = true
				assert.False(t, r.Gone)
				assert.NotEmpty(t, r.Name)
			}
		}
	}
	assert.True(t, found, "the admin sent both replies")
	inboxes := testkit.Decode[reportTable](t, w.admin.Do(http.MethodGet, "/api/v1/reports/inboxes"+q, ""), http.StatusOK)
	require.Len(t, inboxes.Rows, 1)
	assert.Equal(t, w.inbox, inboxes.Rows[0].ID)

	// «Mis métricas»: the admin answered twice; Ana nothing. Ana cannot read the company's.
	me := testkit.Decode[reportSummary](t, w.admin.Do(http.MethodGet, "/api/v1/reports/me"+q, ""), http.StatusOK)
	assert.EqualValues(t, 2, me.card("first_response_time").Count)
	anaMe := testkit.Decode[reportSummary](t, w.ana.Do(http.MethodGet, "/api/v1/reports/me"+q, ""), http.StatusOK)
	assert.EqualValues(t, 0, anaMe.card("first_response_time").Count)
	assert.Nil(t, anaMe.card("first_response_time").Average)
	assert.Equal(t, http.StatusForbidden, w.ana.Do(http.MethodGet, "/api/v1/reports/summary"+q, "").Code)
	assert.Equal(t, http.StatusForbidden, w.ana.Do(http.MethodGet, "/api/v1/reports/live", "").Code)

	live := testkit.Decode[struct {
		Open, Unattended, Unassigned int64
	}](t, w.admin.Do(http.MethodGet, "/api/v1/reports/live", ""), http.StatusOK)
	assert.EqualValues(t, 1, live.Open)
	assert.EqualValues(t, 1, live.Unattended)
	assert.EqualValues(t, 1, live.Unassigned)
	liveAgents := testkit.Decode[struct {
		Items []struct {
			Name     string `json:"name"`
			Presence string `json:"presence"`
		} `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/reports/live/agents", ""), http.StatusOK)
	assert.Len(t, liveAgents.Items, 2)

	// Invalid requests.
	tomorrow := time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)
	assert.Equal(t, "invalid_range", testkit.Code(t, w.admin.Do(http.MethodGet, "/api/v1/reports/summary?from="+day+"&to="+tomorrow, ""), http.StatusUnprocessableEntity))
	// Two filters read the facts: the inbox and the admin give the admin's numbers there.
	adminID := testkit.Decode[struct {
		ID string `json:"id"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/me", ""), http.StatusOK).ID
	both := testkit.Decode[reportSummary](t, w.admin.Do(http.MethodGet,
		"/api/v1/reports/summary"+q+"&inbox_id="+w.inbox+"&agent_id="+adminID, ""), http.StatusOK)
	assert.EqualValues(t, 2, both.card("first_response_time").Count)
	assert.EqualValues(t, 2, both.card("messages_sent").Count)
	assert.Equal(t, "invalid_range", testkit.Code(t, w.admin.Do(http.MethodGet, "/api/v1/reports/series"+q+"&metric=conversations_created&group_by=month", ""), http.StatusUnprocessableEntity))
}

// §6: rolling up again, twice at once, gives the same numbers, and a new time zone moves the
// facts and rebuilds the days.
func TestReports_RollupIsRepeatable(t *testing.T) {
	w := newAutomationWorld(t)
	for _, c := range []string{"a", "b", "c"} {
		id := w.write(c, "hola")
		reply(t, w.admin, id, "message", "hola "+c, "r-"+c)
		resolveConversation(t, w.admin, id)
	}
	rollup(t, w.e)
	day := reportToday()
	q := "/api/v1/reports/summary?from=" + day + "&to=" + day
	before := testkit.Decode[reportSummary](t, w.admin.Do(http.MethodGet, q, ""), http.StatusOK)
	assert.EqualValues(t, 3, before.card("conversations_resolved").Count)

	w.e.Exec(`UPDATE report_events SET rolled = false WHERE tenant_id = $1`, w.tenant)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := analytics.New(analytics.Deps{Pool: w.e.DB.Pool}).Rollup(context.Background())
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	rollup(t, w.e) // whatever one run skipped
	after := testkit.Decode[reportSummary](t, w.admin.Do(http.MethodGet, q, ""), http.StatusOK)
	assert.Equal(t, before.Current, after.Current)
	assert.Equal(t, 0, w.e.Count(`SELECT count(*) FROM report_events WHERE tenant_id = $1 AND NOT rolled`, w.tenant))

	// A fact recorded twice (a retried transaction) is one fact.
	w.e.Exec(`SELECT omni_report_fact(tenant_id, kind, source_id, conversation_id, inbox_id, team_id, agent_id, started_at, occurred_at)
		FROM report_events WHERE tenant_id = $1`, w.tenant)
	assert.Equal(t, 0, w.e.Count(`SELECT count(*) FROM report_events WHERE tenant_id = $1 AND NOT rolled`, w.tenant))

	// A new time zone: the facts move to their day there and the aggregates are rebuilt.
	w.e.Exec(`UPDATE tenants SET time_zone = 'Pacific/Kiritimati' WHERE id = $1`, w.tenant)
	assert.Equal(t, 0, w.e.Count(`SELECT count(*) FROM report_daily WHERE tenant_id = $1`, w.tenant))
	rollup(t, w.e)
	loc, err := time.LoadLocation("Pacific/Kiritimati")
	require.NoError(t, err)
	local := time.Now().In(loc).Format(time.DateOnly)
	earlier := time.Now().In(loc).AddDate(0, 0, -2).Format(time.DateOnly)
	moved := testkit.Decode[reportSummary](t, w.admin.Do(http.MethodGet, "/api/v1/reports/summary?from="+earlier+"&to="+local, ""), http.StatusOK)
	assert.Equal(t, "Pacific/Kiritimati", moved.TimeZone)
	assert.EqualValues(t, 3, moved.card("conversations_resolved").Count)
}

// §5.3: with business hours always closed, times count zero in business hours.
func TestReports_BusinessHours(t *testing.T) {
	w := newAutomationWorld(t)
	closed := strings.Repeat(`{"mode":"closed"},`, 6) + `{"mode":"closed"}`
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox+"/auto-replies",
		`{"hours":[`+closed+`],"version":0}`).Code)
	id := w.write("c1", "hola")
	time.Sleep(20 * time.Millisecond)
	reply(t, w.admin, id, "message", "hola", "r1")
	// The rollup of the worker (every 30 s) counts business seconds with the inbox hours.
	if !assert.Eventually(t, func() bool {
		return w.e.Count(`SELECT count(*) FROM report_events WHERE conversation_id = $1 AND kind = 'first_response' AND rolled`, id) == 1
	}, 45*time.Second, 200*time.Millisecond, "the worker rolls the facts up") {
		for _, l := range strings.Split(w.e.Logs.String(), "\n") {
			if strings.Contains(l, "analytics") || strings.Contains(l, `"level":"ERROR"`) {
				t.Log(l)
			}
		}
		t.Logf("rollup jobs: %d, errors: %d, facts: %d", w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'analytics.rollup'`),
			w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'analytics.rollup' AND errors <> '{}'`),
			w.e.Count(`SELECT count(*) FROM report_events WHERE conversation_id = $1`, id))
		var errs string
		_ = w.e.DB.Pool.QueryRow(context.Background(), `SELECT COALESCE(string_agg(errors::text, ' | '), '') FROM river_job WHERE kind = 'analytics.rollup'`).Scan(&errs)
		t.Log(errs)
		t.FailNow()
	}
	day := reportToday()
	base := "/api/v1/reports/summary?from=" + day + "&to=" + day
	all := testkit.Decode[reportSummary](t, w.admin.Do(http.MethodGet, base, ""), http.StatusOK).card("first_response_time")
	biz := testkit.Decode[reportSummary](t, w.admin.Do(http.MethodGet, base+"&business_hours=true", ""), http.StatusOK).card("first_response_time")
	require.NotNil(t, all.Average)
	require.NotNil(t, biz.Average)
	assert.Greater(t, *all.Average, 0.0)
	assert.Zero(t, *biz.Average)
}
