package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
)

func TestCopilotMessages_ReferenceHistoryAndQuestion(t *testing.T) {
	tr := domain.Transcript{Lines: []domain.Line{
		{Author: "customer", Text: "¿Llegan a Mendoza?"},
		{Author: "note", Text: "Cliente mayorista"},
	}}
	msgs := domain.CopilotMessages("PROMPT", domain.Profile{}, tr, []domain.Snippet{{Title: "Envíos", Content: "48 h"}},
		[]domain.Turn{{Role: "user", Content: "hola"}, {Role: "assistant", Content: "¿En qué ayudo?"}, {Role: "system", Content: "ignored"}},
		"¿Cuánto tarda?")
	require.Len(t, msgs, 6)
	require.Equal(t, "PROMPT", msgs[0].Content)
	require.Equal(t, "system", msgs[1].Role)
	require.Contains(t, msgs[1].Content, "[1] Envíos", "the knowledge base goes right after the prompt")
	require.Contains(t, msgs[2].Content, "Internal note: Cliente mayorista", "the copilot reads internal notes")
	require.Equal(t, []string{"user", "assistant", "user"}, []string{msgs[3].Role, msgs[4].Role, msgs[5].Role})
	require.Equal(t, "¿Cuánto tarda?", msgs[5].Content)
}

func TestCopilotQuery_AddsWhatTheCustomerAsked(t *testing.T) {
	tr := domain.Transcript{Lines: []domain.Line{{Author: "customer", Text: "mi pedido no llegó"}}}
	require.Equal(t, "Sugerí una respuesta\nmi pedido no llegó", domain.CopilotQuery(tr, " Sugerí una respuesta "))
	require.Equal(t, "hola", domain.CopilotQuery(domain.Transcript{}, "hola"))
}

func TestParseFAQ(t *testing.T) {
	f, ok := domain.ParseFAQ("```json\n{\"question\":\" ¿Envían? \",\"answer\":\"Sí, en 48 h.\"}\n```")
	require.True(t, ok)
	require.Equal(t, domain.FAQ{Question: "¿Envían?", Answer: "Sí, en 48 h."}, f)

	long, ok := domain.ParseFAQ(`{"question":"` + strings.Repeat("q", 600) + `","answer":"a"}`)
	require.True(t, ok)
	require.Len(t, long.Question, domain.MaxFAQQuestion)

	for _, bad := range []string{"", "no json", `{"question":"x"}`, `{"question":1,"answer":"a"}`, `{"question":"  ","answer":"a"}`} {
		_, ok := domain.ParseFAQ(bad)
		require.False(t, ok, bad)
	}
}
