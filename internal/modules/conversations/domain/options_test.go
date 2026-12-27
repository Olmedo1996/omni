package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

func items(titles ...string) []domain.OptionInput {
	out := make([]domain.OptionInput, len(titles))
	for i, t := range titles {
		out[i] = domain.OptionInput{Title: t}
	}
	return out
}

func TestNewOptions(t *testing.T) {
	o, err := domain.NewOptions(domain.OptionsInput{Items: items(" Ventas ", "Soporte"), ListButton: " Ver "})
	if err != nil {
		t.Fatal(err)
	}
	if o.Items[0].Key != "1" || o.Items[0].Title != "Ventas" || o.Items[1].Key != "2" || o.ListButton != "Ver" {
		t.Fatalf("options = %+v", o)
	}
	for name, in := range map[string]domain.OptionsInput{
		"none":        {},
		"eleven":      {Items: items("a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k")},
		"empty title": {Items: items(" ")},
		"long title":  {Items: items(strings.Repeat("a", 21))},
		"duplicate":   {Items: items("Pagos", "págos")},
		"long desc":   {Items: []domain.OptionInput{{Title: "a", Description: strings.Repeat("b", 73)}}},
		"long button": {Items: items("a"), ListButton: strings.Repeat("x", 21)},
	} {
		var ve *domain.OptionsValidationError
		if _, err := domain.NewOptions(in); !errors.As(err, &ve) {
			t.Errorf("%s: err = %v, want a validation error", name, err)
		}
	}
}

func TestOptionsUseList(t *testing.T) {
	three, _ := domain.NewOptions(domain.OptionsInput{Items: items("a", "b", "c")})
	four, _ := domain.NewOptions(domain.OptionsInput{Items: items("a", "b", "c", "d")})
	desc, _ := domain.NewOptions(domain.OptionsInput{Items: []domain.OptionInput{{Title: "a", Description: "x"}}})
	if three.UseList() || !four.UseList() || !desc.UseList() {
		t.Fatal("buttons up to 3 without descriptions, a list otherwise")
	}
}

func TestOptionsMatch(t *testing.T) {
	o, _ := domain.NewOptions(domain.OptionsInput{Items: items("Ventas", "Atención técnica")})
	for text, want := range map[string]string{
		"2": "2", " 2. ": "2", "1)": "1", "ventas": "1", "ATENCION   tecnica": "2",
	} {
		got, ok := o.Match(text)
		if !ok || got.Key != want {
			t.Errorf("Match(%q) = %v %v, want %s", text, got, ok, want)
		}
	}
	for _, text := range []string{"3", "0", "ventas por favor", "", "02x"} {
		if _, ok := o.Match(text); ok {
			t.Errorf("Match(%q) matched", text)
		}
	}
}

func TestOptionsNumbered(t *testing.T) {
	o, _ := domain.NewOptions(domain.OptionsInput{Items: []domain.OptionInput{{Title: "Ventas"}, {Title: "Pagos", Description: "Facturas"}}})
	want := "¿Qué necesitas?\n\n1. Ventas\n2. Pagos (Facturas)"
	if got := o.Numbered("¿Qué necesitas?\n"); got != want {
		t.Fatalf("Numbered = %q, want %q", got, want)
	}
}

func TestOptionPayload(t *testing.T) {
	id := uuid.New()
	p := domain.OptionPayload(id, "10")
	if len(p) > 64 {
		t.Fatalf("payload of %d bytes", len(p))
	}
	got, key, ok := domain.ParseOptionPayload(p)
	if !ok || got != id || key != "10" {
		t.Fatalf("Parse = %v %q %v", got, key, ok)
	}
	for _, s := range []string{"", "o:", "o:" + id.String(), "o:" + id.String() + ":", "o:" + id.String() + ":abc", "x:" + id.String() + ":1", "o:nope:1"} {
		if _, _, ok := domain.ParseOptionPayload(s); ok {
			t.Errorf("Parse(%q) accepted", s)
		}
	}
}
