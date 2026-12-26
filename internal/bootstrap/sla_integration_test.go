//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/sla"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// newPolicy creates an SLA policy from its JSON fields and returns its id.
func newPolicy(t *testing.T, w *automationWorld, fields string) string {
	t.Helper()
	return testkit.Decode[struct {
		ID string `json:"id"`
	}](t, w.admin.Do(http.MethodPost, "/api/v1/sla-policies", fields), http.StatusCreated).ID
}

// checkNow runs the SLA check now, as the worker's periodic job would, and waits for it.
func checkNow(t *testing.T, w *automationWorld) {
	t.Helper()
	before := w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'sla.check' AND state = 'completed'`)
	w.e.Exec(`INSERT INTO river_job (kind, args, queue, max_attempts, state, priority) VALUES ('sla.check', '{}', 'default', 3, 'available', 1)`)
	w.wait("sla check ran", func() bool {
		return w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'sla.check' AND state = 'completed'`) > before &&
			w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'sla.check' AND state IN ('available', 'running', 'retryable')`) == 0
	})
}

type convSLA struct {
	SLA *struct {
		PolicyName    string `json:"policy_name"`
		FirstResponse struct {
			Status *string    `json:"status"`
			DueAt  *time.Time `json:"due_at"`
		} `json:"first_response"`
		Resolution struct {
			Status *string `json:"status"`
		} `json:"resolution"`
	} `json:"sla"`
}

func status(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Spec 0034 §11: a rule applies the policy when the conversation is created; a missed first
// response is recorded once, with its line in the history, a notice for the owner and the
// rules that react to it.
func TestSLA_RuleAppliesAndAMissIsRecordedOnce(t *testing.T) {
	w := newAutomationWorld(t)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox+"/members", `{"user_ids":["`+w.ana.UserID.String()+`"]}`).Code)
	policy := newPolicy(t, w, `{"name":"Soporte","first_response_seconds":60,"resolution_seconds":86400}`)
	w.rule(`{"name":"SLA soporte","event":"conversation_created","conditions":{"match":"all","conditions":[]},
		"actions":[{"type":"apply_sla","policy_id":"` + policy + `"},{"type":"assign","user_id":"` + w.ana.UserID.String() + `"}]}`)
	w.rule(`{"name":"Urgente si vence","event":"sla_missed","conditions":{"match":"all","conditions":[{"field":"sla_target","op":"in","values":["first_response"]}]},
		"actions":[{"type":"set_priority","priority":"urgent"}]}`)

	conv := w.write("c1", "hola")
	w.wait("policy applied by the rule", func() bool {
		return w.e.Count(`SELECT count(*) FROM conversation_slas WHERE conversation_id = $1 AND ended_at IS NULL AND applied_by_type = 'automation'`, conv) == 1
	})
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'sla_applied'`, conv))

	checkNow(t, w)
	got := testkit.Decode[convSLA](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv, ""), http.StatusOK)
	require.NotNil(t, got.SLA, "the conversation shows its SLA")
	assert.Equal(t, "Soporte", got.SLA.PolicyName)
	assert.Equal(t, "running", status(got.SLA.FirstResponse.Status))
	require.NotNil(t, got.SLA.FirstResponse.DueAt)

	// The deadline passes: the cycle started two minutes ago.
	w.e.Exec(`UPDATE conversation_slas SET started_at = now() - interval '2 minutes', dirty = true WHERE conversation_id = $1`, conv)
	checkNow(t, w)
	checkNow(t, w) // a second run records nothing new
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM sla_misses WHERE conversation_id = $1 AND kind = 'first_response'`, conv))
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'sla_missed' AND reason = 'first_response'`, conv))
	w.wait("the owner is notified", func() bool {
		return w.e.Count(`SELECT count(*) FROM notifications WHERE conversation_id = $1 AND user_id = $2 AND reason = 'sla_missed'`, conv, w.ana.UserID) == 1
	})
	w.wait("the rule on the miss ran", func() bool {
		return w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND priority = 'urgent'`, conv) == 1
	})
	got = testkit.Decode[convSLA](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv, ""), http.StatusOK)
	assert.Equal(t, "missed", status(got.SLA.FirstResponse.Status))
	type page struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	other := w.write("c2", "otra consulta") // due in a minute: within the 15 minutes of «at risk»
	w.wait("second conversation has its SLA", func() bool {
		return w.e.Count(`SELECT count(*) FROM conversation_slas WHERE conversation_id = $1`, other) == 1
	})
	checkNow(t, w)
	ids := func() []string {
		var out []string
		for _, it := range testkit.Decode[page](t, w.admin.Do(http.MethodGet, "/api/v1/conversations?sla=at_risk", ""), http.StatusOK).Items {
			out = append(out, it.ID)
		}
		return out
	}
	assert.ElementsMatch(t, []string{conv, other}, ids(), "overdue and due within 15 minutes")
	reply(t, w.admin, conv, "message", "perdón la demora", "late")
	assert.Equal(t, []string{other}, ids(), "answered, the first no longer waits on the company")

	// Resolving ends the cycle, missed.
	resolveConversation(t, w.admin, conv)
	checkNow(t, w)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_slas WHERE conversation_id = $1 AND end_reason = 'resolved' AND outcome = 'missed'`, conv))
	got = testkit.Decode[convSLA](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv, ""), http.StatusOK)
	assert.Nil(t, got.SLA, "a resolved conversation runs no SLA")
}

// Spec 0034 §5: a reply in time hits the first response; the contact's next wait starts the
// next response, once per wait; editing the policy leaves the applied cycle as it was; pending
// pauses the resolution; reopening starts a new cycle of the same policy.
func TestSLA_ByHandHitWaitsPausesAndReopen(t *testing.T) {
	w := newAutomationWorld(t)
	policy := newPolicy(t, w, `{"name":"Chat","first_response_seconds":600,"next_response_seconds":60,"resolution_seconds":86400}`)
	conv := w.write("c1", "hola")

	assert.Equal(t, http.StatusForbidden, w.ana.Do(http.MethodPut, "/api/v1/conversations/"+conv+"/sla", `{"policy_id":"`+policy+`"}`).Code,
		"an agent may not apply an SLA")
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/conversations/"+conv+"/sla", `{"policy_id":"`+policy+`"}`).Code)

	// Editing the policy changes only the cycles applied later.
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPatch, "/api/v1/sla-policies/"+policy,
		`{"name":"Chat","first_response_seconds":7200,"next_response_seconds":60,"resolution_seconds":86400,"version":1}`).Code)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_slas WHERE conversation_id = $1 AND first_response_seconds = 600`, conv))

	reply(t, w.admin, conv, "message", "te ayudo", "r1")
	checkNow(t, w)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_slas WHERE conversation_id = $1 AND first_response_status = 'hit'`, conv))

	// The contact writes after the reply: a wait starts, and its deadline passes.
	w.write("c1", "¿sigue ahí?")
	w.wait("wait started", func() bool {
		return w.e.Count(`SELECT count(*) FROM sla_waits s JOIN conversation_slas c ON c.id = s.conversation_sla_id
			WHERE c.conversation_id = $1 AND s.ended_at IS NULL`, conv) == 1
	})
	// The cycle started before the wait, as when a policy runs for a while.
	w.e.Exec(`UPDATE conversation_slas SET started_at = started_at - interval '5 minutes' WHERE conversation_id = $1`, conv)
	w.e.Exec(`UPDATE sla_waits SET started_at = started_at - interval '2 minutes' WHERE conversation_sla_id IN
		(SELECT id FROM conversation_slas WHERE conversation_id = $1)`, conv)
	w.e.Exec(`UPDATE conversation_slas SET dirty = true WHERE conversation_id = $1`, conv)
	checkNow(t, w)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM sla_misses WHERE conversation_id = $1 AND kind = 'next_response'`, conv))
	reply(t, w.admin, conv, "message", "sí, acá estoy", "r2")
	w.write("c1", "gracias, una más")
	w.wait("second wait started", func() bool {
		return w.e.Count(`SELECT count(*) FROM sla_waits s JOIN conversation_slas c ON c.id = s.conversation_sla_id
			WHERE c.conversation_id = $1`, conv) == 2
	})
	w.e.Exec(`UPDATE sla_waits SET started_at = started_at - interval '2 minutes' WHERE ended_at IS NULL AND conversation_sla_id IN
		(SELECT id FROM conversation_slas WHERE conversation_id = $1)`, conv)
	w.e.Exec(`UPDATE conversation_slas SET dirty = true WHERE conversation_id = $1`, conv)
	checkNow(t, w)
	assert.Equal(t, 2, w.e.Count(`SELECT count(*) FROM sla_misses WHERE conversation_id = $1 AND kind = 'next_response'`, conv),
		"one miss per wait of the contact")

	// Pending pauses the resolution clock.
	w.e.Exec(`UPDATE conversations SET status = 'pending' WHERE id = $1`, conv)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM sla_pauses p JOIN conversation_slas c ON c.id = p.conversation_sla_id
		WHERE c.conversation_id = $1 AND p.ended_at IS NULL`, conv))
	checkNow(t, w)
	got := testkit.Decode[convSLA](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv, ""), http.StatusOK)
	require.NotNil(t, got.SLA)
	assert.Equal(t, "paused", status(got.SLA.Resolution.Status))

	// Resolve, then the contact writes again: the same policy starts a new cycle.
	w.e.Exec(`UPDATE conversations SET status = 'open' WHERE id = $1`, conv)
	resolveConversation(t, w.admin, conv)
	w.write("c1", "volví")
	w.wait("reopened with a new cycle", func() bool {
		return w.e.Count(`SELECT count(*) FROM conversation_slas WHERE conversation_id = $1 AND ended_at IS NULL AND policy_id = $2`, conv, policy) == 1 &&
			w.e.Count(`SELECT count(*) FROM conversation_slas WHERE conversation_id = $1`, conv) == 2
	})

	// Removing it by hand ends the cycle with its history.
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, "/api/v1/conversations/"+conv+"/sla", "").Code)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_slas WHERE conversation_id = $1 AND end_reason = 'removed'`, conv))
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'sla_removed'`, conv))

	// The report counts the finished cycles and lists the misses.
	today := time.Now().UTC().Format(time.DateOnly)
	rep := testkit.Decode[struct {
		Cycles int `json:"cycles"`
		Misses int `json:"misses"`
		Items  []struct {
			Kind string `json:"kind"`
		} `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/reports/sla?from="+today+"&to="+today, ""), http.StatusOK)
	assert.Equal(t, 2, rep.Misses)
	assert.Len(t, rep.Items, 2)
}

// Spec 0034 §6: two people applying at once leave one running cycle; two checks at once
// record each miss once.
func TestSLA_Concurrency(t *testing.T) {
	w := newAutomationWorld(t)
	a := newPolicy(t, w, `{"name":"A","first_response_seconds":60}`)
	b := newPolicy(t, w, `{"name":"B","first_response_seconds":60}`)
	conv := w.write("c1", "hola")

	var wg sync.WaitGroup
	codes := make([]int, 20)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := a
			if i%2 == 1 {
				p = b
			}
			codes[i] = w.admin.Do(http.MethodPut, "/api/v1/conversations/"+conv+"/sla", `{"policy_id":"`+p+`"}`).Code
		}()
	}
	wg.Wait()
	for i, c := range codes {
		assert.Equal(t, http.StatusOK, c, "apply "+strconv.Itoa(i))
	}
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_slas WHERE conversation_id = $1 AND ended_at IS NULL`, conv))

	w.e.Exec(`UPDATE conversation_slas SET started_at = now() - interval '2 minutes', dirty = true WHERE conversation_id = $1 AND ended_at IS NULL`, conv)
	m := sla.New(sla.Deps{Pool: w.e.DB.AppPool, Logger: testkit.Discard})
	var cw sync.WaitGroup
	for range 4 {
		cw.Add(1)
		go func() {
			defer cw.Done()
			_, err := m.Check(context.Background())
			assert.NoError(t, err)
		}()
	}
	cw.Wait()
	// The world's worker runs the periodic check too: when it holds the cycle, the four
	// checks above skip it, so its miss lands once that check commits.
	misses := func() int {
		return w.e.Count(`SELECT count(*) FROM sla_misses WHERE conversation_id = $1 AND kind = 'first_response'`, conv)
	}
	require.Eventually(t, func() bool { return misses() > 0 }, 10*time.Second, 50*time.Millisecond)
	_, err := m.Check(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, misses())
}
