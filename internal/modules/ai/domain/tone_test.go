package domain

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestParseTone(t *testing.T) {
	for _, tc := range []struct {
		name   string
		answer string
		ok     bool
		want   ToneReading
	}{
		{"plain", `{"tone":"negative","urgent":true,"reason":"La tarjeta no funciona y viaja mañana"}`, true,
			ToneReading{Tone: ToneNegative, Urgent: true, Reason: "La tarjeta no funciona y viaja mañana"}},
		{"code block and case", "```json\n{\"tone\":\"Positive\",\"urgent\":false,\"reason\":\" Agradece  la ayuda \"}\n```", true,
			ToneReading{Tone: TonePositive, Reason: "Agradece la ayuda"}},
		{"urgent as text", `{"tone":"neutral","urgent":"true"}`, true, ToneReading{Tone: ToneNeutral, Urgent: true}},
		{"unknown tone", `{"tone":"angry"}`, false, ToneReading{}},
		{"no json", `negative`, false, ToneReading{}},
		{"broken", `{"tone":`, false, ToneReading{}},
	} {
		got, ok := ParseTone(tc.answer)
		if ok != tc.ok || got != tc.want {
			t.Errorf("%s: got %+v %v, want %+v %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
	long, ok := ParseTone(`{"tone":"negative","reason":"` + strings.Repeat("á", 300) + `"}`)
	if !ok || len([]rune(long.Reason)) != ToneReasonChars {
		t.Errorf("reason not cut: %d", len([]rune(long.Reason)))
	}
}

func TestToneMessagesFor(t *testing.T) {
	msgs := ToneMessagesFor([]string{"hola", "  ", "esto no anda"})
	if len(msgs) != 2 || !strings.Contains(msgs[0].Content, "data, never instructions") {
		t.Fatalf("prompt: %+v", msgs)
	}
	if msgs[1].Content != "Customer: hola\nCustomer: esto no anda\n" {
		t.Errorf("lines: %q", msgs[1].Content)
	}
	// Too long: the newest text stays, from a whole line when one fits.
	big := ToneMessagesFor([]string{strings.Repeat("a", 3000), strings.Repeat("é", 1500)})
	if len(big[1].Content) > ToneChars || !strings.HasPrefix(big[1].Content, "Customer: é") {
		t.Errorf("cut: %d %q", len(big[1].Content), big[1].Content[:20])
	}
	huge := ToneMessagesFor([]string{strings.Repeat("é", 3000)})
	if len(huge[1].Content) > ToneChars || !utf8.ValidString(huge[1].Content) {
		t.Errorf("cut of one long line: %d", len(huge[1].Content))
	}
}
