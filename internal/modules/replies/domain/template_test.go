package domain

import "testing"

func TestRenderBlank(t *testing.T) {
	v := NewValues("Ana Pérez", "", "", "", "Soporte", "12")
	got := RenderBlank("Hola {{contact.first_name}}, {{ agent.name }}de {{inbox.name}} #{{conversation.number}} {{otra}}", v)
	if got != "Hola Ana, de Soporte #12 {{otra}}" {
		t.Fatalf("got %q", got)
	}
}
