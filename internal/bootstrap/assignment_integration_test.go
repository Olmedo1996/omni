//go:build integration

package bootstrap_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/assignments"
	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/teams"
	"github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type queueBody struct {
	AutoAssign bool `json:"auto_assign"`
	Waiting    int  `json:"waiting"`
	Items      []struct {
		ID            string  `json:"id"`
		WaitingReason *string `json:"waiting_reason"`
	} `json:"items"`
	Members []struct {
		UserID    string `json:"user_id"`
		Status    string `json:"status"`
		Connected bool   `json:"connected"`
		Active    int    `json:"active"`
	} `json:"members"`
}

// assignmentWorld is a company with one simulator inbox, which assigns automatically
// because it was created through the API.
type assignmentWorld struct {
	e               *testkit.Env
	tenant          uuid.UUID
	inbox           string
	admin, ana, bob *testkit.Client
	sender          *simulator.Sender
	sent            int
}

func newAssignmentWorld(t *testing.T, account string) *assignmentWorld {
	t.Helper()
	e := testkit.New(t)
	e.WithWorker()
	tenant := e.Company("Acme", nil)
	w := &assignmentWorld{e: e, tenant: tenant}
	w.admin = e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	w.ana = e.Login(mustUser(e, "ana@example.com", tenant, "agent"))
	w.bob = e.Login(mustUser(e, "bob@example.com", tenant, "agent"))
	for _, c := range []*testkit.Client{w.admin, w.ana, w.bob} {
		c.Activate(tenant)
	}
	path := connectSimulator(t, w.admin, account)
	srv := httptest.NewServer(e.Handler)
	t.Cleanup(srv.Close)
	w.sender = &simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}
	require.NoError(t, e.DB.Pool.QueryRow(context.Background(), `SELECT id::text FROM inboxes WHERE tenant_id = $1`, tenant).Scan(&w.inbox))
	return w
}

// write sends one message of each contact, waits until all are stored and returns the ids
// of their conversations, in order.
func (w *assignmentWorld) write(contacts ...string) []string {
	w.e.T.Helper()
	for _, c := range contacts {
		w.sent++
		n := strconv.Itoa(w.sent)
		_, err := w.sender.Send(context.Background(), []channels.InboundEvent{
			simulator.Message("ev-"+n, c, "pm-"+n, "hola", time.Now().UTC()),
		}, simulator.Plan{})
		require.NoError(w.e.T, err)
	}
	waitFor(w.e.T, "messages stored", func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND direction = 'incoming'`, w.tenant) == w.sent
	})
	ids := make([]string, len(contacts))
	for i, c := range contacts {
		require.NoError(w.e.T, w.e.DB.Pool.QueryRow(context.Background(), `SELECT cv.id::text FROM conversations cv
			JOIN contact_identities ci ON ci.contact_id = cv.contact_id AND ci.tenant_id = cv.tenant_id
			WHERE cv.tenant_id = $1 AND ci.external_id = $2`, w.tenant, c).Scan(&ids[i]))
	}
	return ids
}

// wait is waitFor that shows the warnings of the worker when the condition never holds.
func (w *assignmentWorld) wait(what string, cond func() bool) {
	w.e.T.Helper()
	if !assert.Eventually(w.e.T, cond, 20*time.Second, 50*time.Millisecond, what) {
		for _, l := range strings.Split(w.e.Logs.String(), "\n") {
			if strings.Contains(l, `"level":"WARN"`) || strings.Contains(l, `"level":"ERROR"`) {
				w.e.T.Log(l)
			}
		}
		rows, err := w.e.DB.Pool.Query(context.Background(), `SELECT id, state, args::text, attempt, coalesce(array_to_string(errors::text[], ' | '), ''), created_at, finalized_at FROM river_job WHERE kind LIKE 'assignments.%' ORDER BY id`)
		if err == nil {
			for rows.Next() {
				var id int64
				var state, args, errs string
				var attempt int
				var created time.Time
				var fin *time.Time
				_ = rows.Scan(&id, &state, &args, &attempt, &errs, &created, &fin)
				w.e.T.Logf("job %d %s %s attempt=%d created=%s fin=%v %s", id, state, args, attempt, created.Format("15:04:05.000"), fin, errs)
			}
			rows.Close()
		}
		rows, err = w.e.DB.Pool.Query(context.Background(), `SELECT id::text, status, coalesce(assignee_id::text,''), coalesce(waiting_reason,''), created_at FROM conversations WHERE tenant_id = $1 ORDER BY created_at`, w.tenant)
		if err == nil {
			for rows.Next() {
				var id, st, a, r string
				var c time.Time
				_ = rows.Scan(&id, &st, &a, &r, &c)
				w.e.T.Logf("conv %s %s %s %s %s", id, st, a, r, c.Format("15:04:05.000"))
			}
			rows.Close()
		}
		w.e.T.FailNow()
	}
}

// present marks the people as having the app open now, as the realtime gateway does.
func (w *assignmentWorld) present(cs ...*testkit.Client) {
	for _, c := range cs {
		w.e.Exec(`INSERT INTO agent_availability (tenant_id, user_id, last_seen_at) VALUES ($1, $2, now())
			ON CONFLICT (tenant_id, user_id) DO UPDATE SET last_seen_at = now()`, w.tenant, c.UserID)
	}
}

func (w *assignmentWorld) assignee(id string) string {
	var a *uuid.UUID
	require.NoError(w.e.T, w.e.DB.Pool.QueryRow(context.Background(), `SELECT assignee_id FROM conversations WHERE id = $1`, id).Scan(&a))
	if a == nil {
		return ""
	}
	return a.String()
}

func (w *assignmentWorld) reason(id string) string {
	var r *string
	require.NoError(w.e.T, w.e.DB.Pool.QueryRow(context.Background(), `SELECT waiting_reason FROM conversations WHERE id = $1`, id).Scan(&r))
	if r == nil {
		return ""
	}
	return *r
}

func (w *assignmentWorld) patchInbox(body string) {
	w.e.T.Helper()
	var v int
	require.NoError(w.e.T, w.e.DB.Pool.QueryRow(context.Background(), `SELECT version FROM inboxes WHERE id = $1`, w.inbox).Scan(&v))
	rec := w.admin.Do(http.MethodPatch, "/api/v1/inboxes/"+w.inbox, `{"version":`+strconv.Itoa(v)+`,`+body+`}`)
	require.Equal(w.e.T, http.StatusOK, rec.Code, rec.Body.String())
}

func (w *assignmentWorld) addMembers(cs ...*testkit.Client) {
	w.e.T.Helper()
	ids := ""
	for i, c := range cs {
		if i > 0 {
			ids += ","
		}
		ids += `"` + c.UserID.String() + `"`
	}
	require.Equal(w.e.T, http.StatusOK, w.admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox+"/members", `{"user_ids":[`+ids+`]}`).Code)
}

func (w *assignmentWorld) setAvailability(c *testkit.Client, status string) {
	w.e.T.Helper()
	rec := c.Do(http.MethodPut, "/api/v1/me/availability", `{"status":"`+status+`"}`)
	require.Equal(w.e.T, http.StatusOK, rec.Code, rec.Body.String())
}

func (w *assignmentWorld) resolve(c *testkit.Client, id string) {
	w.e.T.Helper()
	var v int
	require.NoError(w.e.T, w.e.DB.Pool.QueryRow(context.Background(), `SELECT version FROM conversations WHERE id = $1`, id).Scan(&v))
	c.Extra = map[string]string{"If-Match": `"` + strconv.Itoa(v) + `"`}
	defer func() { c.Extra = nil }()
	rec := c.Do(http.MethodPost, "/api/v1/conversations/"+id+"/resolve", "")
	require.Equal(w.e.T, http.StatusOK, rec.Code, rec.Body.String())
}

// Spec 0027 end to end: the queue waits while nobody is connected, then is shared by load;
// busy keeps what it has and receives nothing; the limit per inbox holds a conversation
// until someone frees a place; leaving the inbox returns what the person owned.
func TestAssignment_EndToEnd(t *testing.T) {
	w := newAssignmentWorld(t, "sim-asg")
	e := w.e
	// The first conversations arrive before anyone is a member: they wait.
	ids := w.write("c-1", "c-2")
	require.Equal(t, 1, e.Count(`SELECT count(*) FROM inboxes WHERE id = $1 AND auto_assign`, w.inbox), "a new inbox assigns automatically")

	// Members, but nobody has the app open: they wait for someone online.
	w.addMembers(w.admin, w.ana, w.bob)
	// The admin watches the inbox but never receives automatically.
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPatch, "/api/v1/inboxes/"+w.inbox+"/members/"+w.admin.UserID.String(),
		`{"auto_assign":false}`).Code)
	w.present(w.admin)
	w.patchInbox(`"auto_assign_max_per_agent":2`)
	w.wait("nobody online", func() bool { return w.reason(ids[0]) == "nobody_online" && w.reason(ids[1]) == "nobody_online" })

	// Ana and Bob come online: one each (lowest load, then the one who received longest ago).
	w.present(w.ana, w.bob)
	w.setAvailability(w.ana, "online")
	w.wait("both assigned", func() bool { return w.assignee(ids[0]) != "" && w.assignee(ids[1]) != "" })
	require.NotEqual(t, w.assignee(ids[0]), w.assignee(ids[1]), "shared by load")
	require.Equal(t, 2, e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = 'auto_assigned' AND actor_type = 'system'`, w.tenant))
	require.Equal(t, "", w.reason(ids[0]), "an assigned conversation has no waiting reason")

	// Ana busy: Bob receives the next one. A fourth one waits: Bob is at his limit of 2.
	w.setAvailability(w.ana, "busy")
	more := w.write("c-3", "c-4")
	w.wait("c-3 to bob", func() bool {
		return w.assignee(more[0]) == w.bob.UserID.String() || w.assignee(more[1]) == w.bob.UserID.String()
	})
	waiting := more[1]
	if w.assignee(more[1]) == w.bob.UserID.String() {
		waiting = more[0]
	}
	w.wait("at limit", func() bool { return w.reason(waiting) == "all_at_limit" })
	require.Equal(t, 2, e.Count(`SELECT count(*) FROM conversations WHERE assignee_id = $1 AND status = 'open'`, w.bob.UserID))

	// The queue screen: admin sees it, an agent does not even learn the inbox exists.
	q := testkit.Decode[queueBody](t, w.admin.Do(http.MethodGet, "/api/v1/inboxes/"+w.inbox+"/assignment-queue", ""), http.StatusOK)
	require.True(t, q.AutoAssign)
	require.Equal(t, 1, q.Waiting)
	require.Len(t, q.Items, 1)
	require.Equal(t, waiting, q.Items[0].ID)
	require.Equal(t, "all_at_limit", *q.Items[0].WaitingReason)
	require.Equal(t, "not_found", testkit.Code(t, w.ana.Do(http.MethodGet, "/api/v1/inboxes/"+w.inbox+"/assignment-queue", ""), http.StatusNotFound))

	// Bob resolves one: his place goes to the waiting conversation.
	var bobs string
	for _, id := range append(ids, more...) {
		if id != waiting && w.assignee(id) == w.bob.UserID.String() {
			bobs = id
			break
		}
	}
	w.resolve(w.bob, bobs)
	w.wait("freed place", func() bool { return w.assignee(waiting) == w.bob.UserID.String() })

	// Bob leaves the inbox: his active conversations go back to the queue, with a trace.
	active := e.Count(`SELECT count(*) FROM conversations WHERE assignee_id = $1 AND status IN ('open', 'pending')`, w.bob.UserID)
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, "/api/v1/inboxes/"+w.inbox+"/members/"+w.bob.UserID.String(), "").Code)
	require.Equal(t, 0, e.Count(`SELECT count(*) FROM conversations WHERE assignee_id = $1 AND status IN ('open', 'pending')`, w.bob.UserID))
	require.Equal(t, active, e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = 'returned_to_queue' AND reason = 'access_lost'`, w.tenant))
	// Ana is busy, so they wait for someone online.
	w.wait("back in queue", func() bool {
		return e.Count(`SELECT count(*) FROM conversations WHERE tenant_id = $1 AND status = 'open' AND assignee_id IS NULL AND waiting_reason = 'nobody_online'`, w.tenant) == active
	})
	busy := testkit.Decode[map[string]string](t, w.ana.Do(http.MethodGet, "/api/v1/me/availability", ""), http.StatusOK)
	require.Equal(t, "busy", busy["status"])
	require.Equal(t, "validation_failed", testkit.Code(t, w.ana.Do(http.MethodPut, "/api/v1/me/availability", `{"status":"away"}`), http.StatusUnprocessableEntity))
}

// Spec 0027 (A5): a conversation reopened by its contact keeps its owner when the owner is
// connected; when not, it goes back to the queue with owner_unavailable and someone else
// receives it.
func TestAssignment_ReopenByContact(t *testing.T) {
	w := newAssignmentWorld(t, "sim-reopen")
	e := w.e
	ids := w.write("r-1")
	w.addMembers(w.ana, w.bob)
	w.setAvailability(w.bob, "offline")
	w.present(w.ana)
	w.setAvailability(w.ana, "online")
	w.wait("ana", func() bool { return w.assignee(ids[0]) == w.ana.UserID.String() })
	w.resolve(w.ana, ids[0])

	// The contact writes again while Ana is connected: still hers.
	again := w.write("r-1")
	require.Equal(t, ids[0], again[0])
	require.Equal(t, w.ana.UserID.String(), w.assignee(ids[0]))
	w.resolve(w.ana, ids[0])

	// Ana goes offline and Bob comes online: the reopened one goes to Bob.
	w.setAvailability(w.ana, "offline")
	w.present(w.bob)
	w.setAvailability(w.bob, "online")
	w.write("r-1")
	w.wait("bob", func() bool { return w.assignee(ids[0]) == w.bob.UserID.String() })
	require.Equal(t, 1, e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'returned_to_queue' AND reason = 'owner_unavailable'`, ids[0]))
}

// Spec 0027 (§7): concurrent passes over the same inbox never go past the limit of a
// person, and a large queue is shared evenly.
func TestAssignment_ConcurrentPassesRespectTheLimit(t *testing.T) {
	w := newAssignmentWorld(t, "sim-race")
	e := w.e
	contacts := make([]string, 12)
	for i := range contacts {
		contacts[i] = fmt.Sprintf("race-%02d", i)
	}
	w.write(contacts...)
	carl := e.Login(mustUser(e, "carl@example.com", w.tenant, "agent"))
	carl.Activate(w.tenant)
	w.addMembers(w.ana, w.bob, carl)
	w.patchInbox(`"auto_assign_max_per_agent":3`)

	logger := testkit.Discard
	inb := inboxes.New(inboxes.Deps{Pool: e.DB.AppPool, Logger: logger})
	conv := conversations.New(conversations.Deps{Pool: e.DB.AppPool, Logger: logger})
	asg := assignments.New(assignments.Deps{
		Pool: e.DB.AppPool, Logger: logger, Conversations: conv, Inboxes: inb,
		Teams: teams.New(teams.Deps{Pool: e.DB.AppPool, Logger: logger}),
	})
	w.present(w.ana, w.bob, carl)
	inbox := uuid.MustParse(w.inbox)
	ctx := tenancy.WithTenantID(context.Background(), w.tenant)
	var wg sync.WaitGroup
	errs := make([]error, 6)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = asg.RunInbox(ctx, w.tenant, inbox)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	for _, c := range []*testkit.Client{w.ana, w.bob, carl} {
		require.Equal(t, 3, e.Count(`SELECT count(*) FROM conversations WHERE assignee_id = $1`, c.UserID), "exactly the limit")
	}
	require.Equal(t, 3, e.Count(`SELECT count(*) FROM conversations WHERE tenant_id = $1 AND assignee_id IS NULL AND waiting_reason = 'all_at_limit'`, w.tenant))
	require.Equal(t, 9, e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = 'auto_assigned'`, w.tenant), "one event per assignment, never twice")
}
