package domain

import (
	"errors"
	"testing"
)

func TestParse_TSQuery(t *testing.T) {
	cases := map[string]string{
		"pedido 4412":                "pedido & 4412:*",
		"Facturación":                "Facturación:*",
		`"factura de marzo" urgente`: "(factura <-> de <-> marzo) & urgente:*",
		`urgente "factura de marzo"`: "urgente & (factura <-> de <-> marzo)",
		`"sin cerrar`:                "sin & cerrar:*",
		"a b":                        "a & b",
		"o'neil & (x|y) :* <->":      "o & neil & x & y",
		"e-mail":                     "e & mail:*",
		"!!":                         "",
	}
	for in, want := range cases {
		q, err := Parse(in)
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if q.TSQuery != want {
			t.Errorf("%q: got %q, want %q", in, q.TSQuery, want)
		}
	}
}

func TestParse_ShortAndNumbers(t *testing.T) {
	if _, err := Parse("a"); !errors.Is(err, ErrQueryTooShort) {
		t.Errorf("one letter: %v", err)
	}
	if _, err := Parse("   "); !errors.Is(err, ErrQueryTooShort) {
		t.Errorf("blank: %v", err)
	}
	for in, want := range map[string]int64{"7": 7, "#1532": 1532, " 1532 ": 1532} {
		q, err := Parse(in)
		if err != nil || q.Number == nil || *q.Number != want {
			t.Errorf("%q: %v %v", in, q.Number, err)
		}
	}
	if q, _ := Parse("15a"); q.Number != nil {
		t.Error("15a is not a number")
	}
}

func TestParse_ContactParts(t *testing.T) {
	q, _ := Parse("0981 123-456")
	if q.Phone != "%981123456%" {
		t.Errorf("phone %q", q.Phone)
	}
	if q, _ := Parse("12345"); q.Phone != "" {
		t.Errorf("short digits made a phone pattern %q", q.Phone)
	}
	q, _ = Parse("Ana_100%")
	if q.Contains != `%ana\_100\%%` || q.IDPrefix != `Ana\_100\%%` {
		t.Errorf("escape %q %q", q.Contains, q.IDPrefix)
	}
	q, _ = Parse("Ana@Example.com")
	if q.Email != "ana@example.com" {
		t.Errorf("email %q", q.Email)
	}
	q, _ = Parse("+595 981 123456")
	if q.E164 != "+595981123456" {
		t.Errorf("e164 %q", q.E164)
	}
	q, _ = Parse(string(make([]rune, 300)) + "xx")
	if len([]rune(q.Text)) > MaxQueryRunes {
		t.Error("text not cut")
	}
}

func TestFold(t *testing.T) {
	if got := Fold("FACTURACIÓN Ñandú"); got != "facturacion nandu" {
		t.Errorf("got %q", got)
	}
}

func TestMakeSnippet(t *testing.T) {
	s := MakeSnippet("Hola, mi pedido es el 4412 y la facturación llegó", []string{"4412", "factu"})
	if s.CutStart || s.CutEnd || len(s.Ranges) != 2 {
		t.Fatalf("%+v", s)
	}
	if got := s.Text[s.Ranges[0].Start:s.Ranges[0].End]; got != "4412" {
		t.Errorf("first %q", got)
	}
	// UTF-16 offsets: "facturación" has one accented letter, still one unit.
	r := s.Ranges[1]
	if got := string([]rune(s.Text)[r.Start:r.End]); got != "facturación" {
		t.Errorf("second %q", got)
	}

	long := ""
	for range 40 {
		long += "palabra "
	}
	s = MakeSnippet(long+"objetivo "+long, []string{"objetivo"})
	if !s.CutStart || !s.CutEnd || len(s.Ranges) != 1 {
		t.Fatalf("%+v", s)
	}
	if got := s.Text[s.Ranges[0].Start:s.Ranges[0].End]; got != "objetivo" {
		t.Errorf("long %q", got)
	}
	if s := MakeSnippet("sin coincidencia", []string{"zzz"}); s.Text != "sin coincidencia" || len(s.Ranges) != 0 {
		t.Errorf("%+v", s)
	}
}

func TestFilters(t *testing.T) {
	if (Filters{Sender: "x"}).Validate() == nil || (Filters{Statuses: []string{"done"}}).Validate() == nil {
		t.Error("bad filters accepted")
	}
	if err := (Filters{Sender: SenderNote, Statuses: []string{"open"}}).Validate(); err != nil {
		t.Error(err)
	}
}
