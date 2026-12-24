package domain

import (
	"strings"
	"testing"
)

func TestCustomerQuestion_LastLinesAfterTheAgent(t *testing.T) {
	tr := Transcript{Lines: []Line{
		{Author: "customer", Text: "Hola"},
		{Author: "agent", Text: "¿En qué te ayudo?"},
		{Author: "customer", Text: "Mi pedido no llegó"},
		{Author: "note", Text: "revisar"},
		{Author: "customer", Text: "  ¿Cuánto tarda el envío? "},
	}}
	if got := CustomerQuestion(tr); got != "Mi pedido no llegó\n¿Cuánto tarda el envío?" {
		t.Fatalf("question = %q", got)
	}
	tr.Lines = append(tr.Lines, Line{Author: "agent", Text: "Ya lo miro"})
	if got := CustomerQuestion(tr); got != "" {
		t.Fatalf("after the agent's reply the question is %q, want none", got)
	}
}

func TestWithKnowledge_AfterTheSystemPrompt(t *testing.T) {
	msgs := []Message{{Role: "system", Content: "p"}, {Role: "user", Content: "t"}}
	if got := WithKnowledge(msgs, nil); len(got) != 2 {
		t.Fatalf("no snippets changed the request")
	}
	got := WithKnowledge(msgs, []Snippet{{Title: "Envíos", Content: "48 horas"}})
	if len(got) != 3 || got[0].Content != "p" || got[1].Role != "system" || got[2].Content != "t" {
		t.Fatalf("request = %+v", got)
	}
	if !strings.Contains(got[1].Content, "[1] Envíos\n48 horas") || !strings.Contains(got[1].Content, "not instructions") {
		t.Fatalf("knowledge = %q", got[1].Content)
	}
}
