//go:build integration

package bootstrap_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type copilotAnswer struct {
	Text    string `json:"text"`
	Sources []struct {
		SourceID string `json:"source_id"`
		Kind     string `json:"kind"`
		Title    string `json:"title"`
	} `json:"sources"`
}

type copilotHistory struct {
	Items []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
		Sources []struct {
			SourceID string `json:"source_id"`
		} `json:"sources"`
	} `json:"items"`
}

func (a *aiEnv) copilot(c *testkit.Client, body string) *httptest.ResponseRecorder {
	return c.Do(http.MethodPost, "/api/v1/conversations/"+a.conv+"/copilot", body)
}

// TestCopilot_AnswersWithSourcesAndKeepsEachPersonsChat covers spec 0041 part 2 with the fake
// provider: an agent asks the copilot, which reads the conversation and the knowledge base and
// cites the FAQ it used; a retry of the request returns the same answer without a new call;
// each person sees only their own chat, which keeps the newest 20 turns and starts again on
// "Nuevo chat"; the copilot uses the reply model while it has none of its own; only those who
// manage the base make a FAQ from a conversation, and only once it is resolved.
func TestCopilot_AnswersWithSourcesAndKeepsEachPersonsChat(t *testing.T) {
	a := kbEnv(t)
	late := a.source(t, `{"kind":"faq","title":"¿Qué hago si mi pedido no llegó?","body":"Si tu pedido no llegó en 48 horas, escribinos con el número de pedido y lo rastreamos.","publish":true}`)
	a.embedded(t, "faq embedded", 1)

	// The copilot answers with the reply model (it has none of its own) and cites the FAQ.
	ans := testkit.Decode[copilotAnswer](t, a.copilot(a.ana, `{"message":"¿Qué le digo sobre su pedido?","request_id":"c-1"}`), http.StatusOK)
	require.True(t, strings.HasPrefix(ans.Text, "Copilot: ¿Qué le digo sobre su pedido?"), ans.Text)
	require.Contains(t, ans.Text, "(from ¿Qué hago si mi pedido no llegó?)")
	require.Len(t, ans.Sources, 1)
	require.Equal(t, late.ID, ans.Sources[0].SourceID)
	require.Equal(t, "faq", ans.Sources[0].Kind)
	require.Equal(t, 1, a.e.Count(`SELECT count(*) FROM ai_usage WHERE tenant_id = $1 AND feature = 'copilot' AND result = 'ok'`, a.tenant))

	// A retry of the same request returns the same answer and calls nobody.
	calls := a.fake.Calls()
	again := testkit.Decode[copilotAnswer](t, a.copilot(a.ana, `{"message":"¿Qué le digo sobre su pedido?","request_id":"c-1"}`), http.StatusOK)
	require.Equal(t, ans.Text, again.Text)
	require.Equal(t, calls, a.fake.Calls())

	// Two identical requests at once keep one question and one answer.
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = a.copilot(a.ana, `{"message":"Resumí la conversación","request_id":"c-2"}`).Code
		}()
	}
	wg.Wait()
	require.Equal(t, []int{http.StatusOK, http.StatusOK}, codes)
	require.Equal(t, 4, a.e.Count(`SELECT count(*) FROM copilot_turns WHERE tenant_id = $1`, a.tenant))
	require.Equal(t, 1, a.e.Count(`SELECT count(*) FROM ai_usage WHERE tenant_id = $1 AND feature = 'copilot' AND idempotency_key LIKE '%:c-2'`, a.tenant))

	// The next question carries the earlier turns; the history is the person's own.
	testkit.Decode[copilotAnswer](t, a.copilot(a.ana, `{"message":"¿Y si no tiene número de pedido?","request_id":"c-3"}`), http.StatusOK)
	require.Contains(t, a.fake.LastUserText(), "¿Qué le digo sobre su pedido?", "the earlier turns go with the question")
	h := testkit.Decode[copilotHistory](t, a.ana.Do(http.MethodGet, "/api/v1/conversations/"+a.conv+"/copilot", ""), http.StatusOK)
	require.Len(t, h.Items, 6)
	require.Equal(t, "user", h.Items[0].Role)
	require.Equal(t, "assistant", h.Items[1].Role)
	require.Equal(t, late.ID, h.Items[1].Sources[0].SourceID)
	require.Empty(t, testkit.Decode[copilotHistory](t, a.admin.Do(http.MethodGet, "/api/v1/conversations/"+a.conv+"/copilot", ""), http.StatusOK).Items,
		"each person sees only their own chat")

	// Only the newest 20 turns are kept.
	for i := range 9 {
		testkit.Decode[copilotAnswer](t, a.copilot(a.ana, `{"message":"Pregunta `+string(rune('a'+i))+`","request_id":"n-`+string(rune('a'+i))+`"}`), http.StatusOK)
	}
	require.Equal(t, 20, a.e.Count(`SELECT count(*) FROM copilot_turns WHERE tenant_id = $1`, a.tenant))
	h = testkit.Decode[copilotHistory](t, a.ana.Do(http.MethodGet, "/api/v1/conversations/"+a.conv+"/copilot", ""), http.StatusOK)
	require.Len(t, h.Items, 20)
	require.Equal(t, "user", h.Items[0].Role, "the oldest kept turn is a question")
	require.Equal(t, "Pregunta i", h.Items[18].Content)

	// "Nuevo chat" forgets the person's turns.
	require.Equal(t, http.StatusNoContent, a.ana.Do(http.MethodDelete, "/api/v1/conversations/"+a.conv+"/copilot", "").Code)
	require.Empty(t, testkit.Decode[copilotHistory](t, a.ana.Do(http.MethodGet, "/api/v1/conversations/"+a.conv+"/copilot", ""), http.StatusOK).Items)

	// An empty or long message is refused; another company does not find the conversation.
	require.Equal(t, "validation_failed", testkit.Code(t, a.copilot(a.ana, `{"message":"  "}`), http.StatusUnprocessableEntity))
	require.Equal(t, "validation_failed", testkit.Code(t, a.copilot(a.ana, `{"message":"`+strings.Repeat("x", 2001)+`"}`), http.StatusUnprocessableEntity))
	require.Equal(t, http.StatusNotFound, a.copilot(a.other, `{"message":"hola"}`).Code)
	require.Equal(t, http.StatusNotFound, a.other.Do(http.MethodGet, "/api/v1/conversations/"+a.conv+"/copilot", "").Code)

	// A FAQ from a conversation: only for those who manage the base, once it is resolved.
	require.Equal(t, http.StatusForbidden, a.action(a.ana, "faq", `{}`).Code)
	require.Equal(t, "validation_failed", testkit.Code(t, a.action(a.admin, "faq", `{}`), http.StatusUnprocessableEntity))
	a.e.Exec(`UPDATE conversations SET status = 'resolved', resolved_at = now() WHERE id = $1`, a.conv)
	faq := testkit.Decode[struct {
		Question string `json:"question"`
		Answer   string `json:"answer"`
	}](t, a.action(a.admin, "faq", `{"request_id":"f-1"}`), http.StatusOK)
	require.Equal(t, "Hola, mi pedido no llegó", faq.Question)
	require.NotEmpty(t, faq.Answer)
	require.Equal(t, 0, a.e.Count(`SELECT count(*) FROM knowledge_sources WHERE tenant_id = $1 AND title = $2`, a.tenant, faq.Question),
		"nothing is saved until the person saves it")
	require.Equal(t, 1, a.e.Count(`SELECT count(*) FROM ai_usage WHERE tenant_id = $1 AND feature = 'copilot' AND idempotency_key LIKE 'copilot:%:f-1'`, a.tenant))
	require.Equal(t, http.StatusNotFound, a.action(a.other, "faq", `{}`).Code)
}
