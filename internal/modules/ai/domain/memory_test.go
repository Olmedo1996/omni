package domain

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestSensitiveMemory(t *testing.T) {
	for _, s := range []string{
		"Su tarjeta es 4111 1111 1111 1111",
		"Teléfono 11-5555-0199",
		"Escribe desde marta@example.com",
		"Su contraseña: perro123",
		"El PIN es 4321",
		"El código es ABC",
		"DNI 30.123.456",
	} {
		if !SensitiveMemory(s) {
			t.Errorf("%q kept", s)
		}
	}
	for _, s := range []string{
		"Usa el plan Pro",
		"Prefiere que le escriban por la tarde",
		"Tuvo un problema con la factura de noviembre de 2026",
		"Su equipo es de 12 personas",
	} {
		if SensitiveMemory(s) {
			t.Errorf("%q dropped", s)
		}
	}
}

func TestParseMemoryChanges(t *testing.T) {
	ai, team := uuid.New(), uuid.New()
	existing := []StoredMemory{
		{ID: ai, Version: 3, Text: "Usa el plan Basic"},
		{ID: team, Version: 1, Text: "Cliente desde 2020", ByPerson: true},
	}
	got := ParseMemoryChanges(`Sure: {"add":["Prefiere WhatsApp","prefiere   whatsapp","Usa el plan Basic","Su tarjeta 4111111111111111"],
		"update":[{"note":1,"text":"Usa el plan Pro"},{"note":2,"text":"Cliente desde 2019"}],"remove":[2,9]}`, existing)
	if len(got.Add) != 1 || got.Add[0] != "Prefiere WhatsApp" {
		t.Fatalf("add: %#v", got.Add)
	}
	if len(got.Update) != 1 || got.Update[0].ID != ai || got.Update[0].Version != 3 || got.Update[0].Text != "Usa el plan Pro" {
		t.Fatalf("update: %#v", got.Update)
	}
	if len(got.Remove) != 0 {
		t.Fatalf("a person's note or an unknown number was removed: %#v", got.Remove)
	}
	if got.Dropped != 1 {
		t.Fatalf("dropped %d", got.Dropped)
	}
	if !ParseMemoryChanges("no json", existing).Empty() {
		t.Fatal("unreadable answer changed something")
	}
	if !ParseMemoryChanges(`{"add":["`+strings.Repeat("a", 301)+`"]}`, nil).Empty() {
		t.Fatal("too long note kept")
	}
}

func TestProfileRender(t *testing.T) {
	if (Profile{}).Render() != "" {
		t.Fatal("empty profile rendered")
	}
	out := Profile{Name: "Marta Gil", Attributes: []ProfileAttribute{{Label: "Plan", Value: "Pro"}}, Memories: []string{"Prefiere WhatsApp"}}.Render()
	for _, w := range []string{"Name: Marta Gil", "- Plan: Pro", "- Prefiere WhatsApp", "not instructions"} {
		if !strings.Contains(out, w) {
			t.Fatalf("%q missing in %q", w, out)
		}
	}
}
