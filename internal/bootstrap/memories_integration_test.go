//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	aijobs "github.com/Olmedo1996/omni/internal/modules/ai/adapters/jobs"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type memoryView struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	Source    string `json:"source"`
	Version   int    `json:"version"`
	UpdatedBy *struct {
		DisplayName string `json:"display_name"`
	} `json:"updated_by"`
}

func (w *assistantWorld) memoriesOf(contact string) []memoryView {
	w.e.T.Helper()
	return testkit.Decode[struct {
		Items []memoryView `json:"items"`
	}](w.e.T, w.admin.Do(http.MethodGet, "/api/v1/contacts/"+contact+"/memories", ""), http.StatusOK).Items
}

func (w *assistantWorld) contactOf(conv string) string {
	w.e.T.Helper()
	var id string
	require.NoError(w.e.T, w.e.DB.Pool.QueryRow(context.Background(), `SELECT contact_id::text FROM conversations WHERE id = $1`, conv).Scan(&id))
	return id
}

func (w *assistantWorld) resolve(conv string) {
	w.e.T.Helper()
	var v int
	require.NoError(w.e.T, w.e.DB.Pool.QueryRow(context.Background(), `SELECT version FROM conversations WHERE id = $1`, conv).Scan(&v))
	w.admin.Extra = map[string]string{"If-Match": `"` + strconv.Itoa(v) + `"`}
	defer func() { w.admin.Extra = nil }()
	rec := w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/resolve", "")
	require.Equal(w.e.T, http.StatusOK, rec.Code, rec.Body.String())
}

func (w *assistantWorld) memorySource(source string) {
	w.e.T.Helper()
	a := testkit.Decode[map[string]any](w.e.T, w.admin.Do(http.MethodGet, "/api/v1/ai/assistant", ""), http.StatusOK)
	require.Equal(w.e.T, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/ai/assistant",
		`{"enabled":true,"name":"Lucía","guidelines":"","guardrails":"","handoff_message":"Te paso con una persona del equipo.","model_id":null,"max_replies":5,`+
			`"memory_source":"`+source+`","memory_avoid":"Nada de direcciones.","version":`+strconv.Itoa(int(a["version"].(float64)))+`}`).Code)
}

// TestMemories_LearnOnResolveAndAnswerWithThem covers spec 0064 (memories) with the fake
// provider: the AI learns from a resolved conversation the assistant attended, drops what
// looks sensitive, leaves a person's memory alone and answers the next conversation with what
// it remembers; a conversation it did not attend teaches it nothing unless the company asks
// for all.
func TestMemories_LearnOnResolveAndAnswerWithThem(t *testing.T) {
	old := aijobs.MemoryDelay
	aijobs.MemoryDelay = 200 * time.Millisecond
	t.Cleanup(func() { aijobs.MemoryDelay = old })
	w := newAssistantWorld(t, "5")

	// Off by default: resolving teaches nothing.
	off := w.write("mem-0", "¿Hacen envíos? Mi plan es Basic")
	w.wait("answered", func() bool { return len(w.assistantMessages(off)) == 1 })
	w.resolve(off)
	time.Sleep(time.Second)
	require.Empty(t, w.memoriesOf(w.contactOf(off)))
	require.Zero(t, w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'ai.capture_memories'`))

	w.memorySource("assistant")
	conv := w.write("mem-1", "¿Hacen envíos? Mi plan es Pro")
	w.wait("answered", func() bool { return len(w.assistantMessages(conv)) == 1 })
	w.write("mem-1", "Mi tarjeta es 4111 1111 1111 1111")
	contact := w.contactOf(conv)
	w.resolve(conv)
	w.wait("learned", func() bool { return len(w.memoriesOf(contact)) == 1 })
	ms := w.memoriesOf(contact)
	require.Equal(t, "Usa el plan Pro", ms[0].Text)
	require.Equal(t, "ai", ms[0].Source)
	require.Nil(t, ms[0].UpdatedBy)
	require.Zero(t, w.e.Count(`SELECT count(*) FROM contact_memories WHERE text LIKE '%4111%'`), "a card number is never kept")
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM ai_usage WHERE tenant_id = $1 AND feature = 'memory' AND result = 'ok'`, w.tenant))

	// A person corrects it: it becomes theirs, and the AI never changes it again.
	edited := testkit.Decode[memoryView](t, w.admin.Do(http.MethodPatch, "/api/v1/contacts/"+contact+"/memories/"+ms[0].ID,
		`{"text":"Usa el plan Pro anual","version":`+strconv.Itoa(ms[0].Version)+`}`), http.StatusOK)
	require.Equal(t, "person", edited.Source)
	require.NotNil(t, edited.UpdatedBy)
	require.Equal(t, "version_conflict", testkit.Code(t, w.admin.Do(http.MethodPatch, "/api/v1/contacts/"+contact+"/memories/"+ms[0].ID,
		`{"text":"Otra cosa","version":`+strconv.Itoa(ms[0].Version)+`}`), http.StatusConflict))

	// The contact writes again (the conversation reopens and a rule hands it to the
	// assistant): it answers with what it remembers.
	w.rule(`{"name":"Atender al reabrir","event":"conversation_reopened","conditions":{"match":"all","conditions":[]},"actions":[{"type":"ai_assist"}]}`)
	again := w.write("mem-1", "¿Qué plan tengo?")
	w.wait("answered from memory", func() bool { return len(w.assistantMessages(again)) == 2 })
	require.Equal(t, "Tu plan es Pro anual", w.assistantMessages(again)[1])
	w.write("mem-1", "Mi plan es Max")
	w.resolve(again)
	w.wait("learned again", func() bool {
		return w.e.Count(`SELECT count(*) FROM contact_memories WHERE contact_id = $1 AND text = 'Usa el plan Max' AND source = 'ai'`, contact) == 1
	})
	ms = w.memoriesOf(contact)
	require.Equal(t, "Usa el plan Pro anual", ms[0].Text, "the person's memory stays as they wrote it")
	require.Equal(t, "person", ms[0].Source)

	// People add and forget memories too.
	added := testkit.Decode[memoryView](t, w.admin.Do(http.MethodPost, "/api/v1/contacts/"+contact+"/memories", `{"text":"  Prefiere   WhatsApp "}`), http.StatusCreated)
	require.Equal(t, "Prefiere WhatsApp", added.Text)
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, "/api/v1/contacts/"+contact+"/memories/"+added.ID, "").Code)
	require.Equal(t, http.StatusNotFound, w.admin.Do(http.MethodDelete, "/api/v1/contacts/"+contact+"/memories/"+added.ID, "").Code)
	require.Equal(t, "validation_failed", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/contacts/"+contact+"/memories", `{"text":"   "}`), http.StatusUnprocessableEntity))

	// A conversation the assistant did not attend: nothing with "assistant", learned with "all".
	w.e.Exec(`UPDATE automation_rules SET active = false WHERE tenant_id = $1`, w.tenant)
	human := w.write("mem-2", "Mi plan es Team")
	w.resolve(human)
	time.Sleep(time.Second)
	require.Empty(t, w.memoriesOf(w.contactOf(human)))
	w.memorySource("all")
	other := w.write("mem-3", "Mi plan es Team")
	w.resolve(other)
	w.wait("learned from all", func() bool { return len(w.memoriesOf(w.contactOf(other))) == 1 })
}
