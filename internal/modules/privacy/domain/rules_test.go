package domain

import (
	"errors"
	"slices"
	"testing"
)

func mustCompile(t *testing.T, builtins []string, custom ...CustomRule) *Ruleset {
	t.Helper()
	rs, err := Compile(builtins, custom)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	return rs
}

func TestCards(t *testing.T) {
	rs := mustCompile(t, []string{KindCard})
	cases := []struct{ in, want string }{
		{"mi tarjeta 4509 9535 6623 3704 gracias", "mi tarjeta **** **** **** 3704 gracias"},
		{"4509953566233704", "************3704"},
		{"5031-7557-3453-0604", "****-****-****-0604"},
		{"amex 371449635398431.", "amex ***********8431."},
		{"pedido 123 4509 9535 6623 3704", "pedido 123 **** **** **** 3704"},
		// Not cards: Luhn fails, a phone with '+', a long number, a date, a short one.
		{"4509 9535 6623 3705", "4509 9535 6623 3705"},
		{"+54 9 11 2233 4455", "+54 9 11 2233 4455"},
		{"+4509953566233704", "+4509953566233704"},
		{"145099535662337041", "145099535662337041"},
		{"2026-12-28", "2026-12-28"},
		{"5491122334455", "5491122334455"},
	}
	for _, c := range cases {
		got, kinds := rs.Apply(c.in)
		if got != c.want {
			t.Errorf("Apply(%q) = %q, want %q", c.in, got, c.want)
		}
		if (got != c.in) != slices.Equal(kinds, []string{KindCard}) {
			t.Errorf("Apply(%q) kinds = %v", c.in, kinds)
		}
	}
}

func TestSecrets(t *testing.T) {
	rs := mustCompile(t, []string{KindSecret})
	cases := []struct{ in, want string }{
		{"mi contraseña: Hola1234!", "mi contraseña: ********"},
		{"Clave=abc", "Clave=********"},
		{"PIN: 4321 y nada más", "PIN: ******** y nada más"},
		{"CVV:123", "CVV:********"},
		{"código de seguridad: 987", "código de seguridad: ********"},
		{"mi contraseña es Hola123", "mi contraseña es Hola123"},
		{"spinning: yes", "spinning: yes"},
		{"la clave del éxito", "la clave del éxito"},
	}
	for _, c := range cases {
		if got, _ := rs.Apply(c.in); got != c.want {
			t.Errorf("Apply(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestDocuments(t *testing.T) {
	rs := mustCompile(t, []string{KindARTaxID, KindARBankAccount, KindBRTaxID})
	cases := []struct{ in, want, kind string }{
		{"CUIT 20-12345678-6", "CUIT **-********-*", KindARTaxID},
		{"cuil 27123456780", "cuil ***********", KindARTaxID},
		{"CUIT 20-12345678-5", "CUIT 20-12345678-5", ""},
		{"CUIT 21-12345678-6", "CUIT 21-12345678-6", ""},
		{"CBU 2850590940090418135201", "CBU **********************", KindARBankAccount},
		{"CBU 2850590940090418135202", "CBU 2850590940090418135202", ""},
		{"CPF 529.982.247-25", "CPF ***.***.***-**", KindBRTaxID},
		{"CPF 111.111.111-11", "CPF 111.111.111-11", ""},
	}
	for _, c := range cases {
		got, kinds := rs.Apply(c.in)
		if got != c.want {
			t.Errorf("Apply(%q) = %q, want %q", c.in, got, c.want)
		}
		if c.kind != "" && !slices.Contains(kinds, c.kind) {
			t.Errorf("Apply(%q) kinds = %v, want %s", c.in, kinds, c.kind)
		}
	}
}

func TestCustomRules(t *testing.T) {
	rs := mustCompile(t, nil, CustomRule{Name: "Pedido", Pattern: `PED-\d{6}`})
	got, kinds := rs.Apply("mi pedido es PED-123456")
	if got != "mi pedido es **********" || !slices.Equal(kinds, []string{"custom:Pedido"}) {
		t.Fatalf("got %q %v", got, kinds)
	}
	for i, p := range []string{"", "a*", "(", string(make([]byte, 301))} {
		_, err := Compile(nil, []CustomRule{{Name: "x", Pattern: p}})
		var pe *PatternError
		if !errors.As(err, &pe) || !errors.Is(err, ErrInvalidPattern) {
			t.Errorf("pattern %d: err %v", i, err)
		}
	}
	if _, err := Compile(nil, []CustomRule{{Name: " ", Pattern: "x"}}); !errors.Is(err, ErrInvalidName) {
		t.Errorf("empty name: %v", err)
	}
	if _, err := Compile([]string{"dni"}, nil); !errors.Is(err, ErrUnknownRule) {
		t.Errorf("unknown: %v", err)
	}
	many := make([]CustomRule, MaxCustomRules+1)
	for i := range many {
		many[i] = CustomRule{Name: "r", Pattern: "x"}
	}
	if _, err := Compile(nil, many); !errors.Is(err, ErrTooManyRules) {
		t.Errorf("many: %v", err)
	}
}

func TestOverlapLongestWins(t *testing.T) {
	rs := mustCompile(t, []string{KindCard}, CustomRule{Name: "Cuatro", Pattern: `\d{4}`})
	got, kinds := rs.Apply("4509 9535 6623 3704")
	if got != "**** **** **** 3704" || !slices.Equal(kinds, []string{KindCard}) {
		t.Fatalf("got %q %v", got, kinds)
	}
}

func TestIdempotent(t *testing.T) {
	rs := mustCompile(t, Builtins, CustomRule{Name: "Pedido", Pattern: `PED-\d{6}`})
	in := "tarjeta 4509 9535 6623 3704, clave: x1, CUIT 20-12345678-6, PED-123456"
	once, k1 := rs.Apply(in)
	twice, k2 := rs.Apply(once)
	if once == in || len(k1) != 4 {
		t.Fatalf("once %q %v", once, k1)
	}
	if twice != once || len(k2) != 0 {
		t.Fatalf("twice %q %v", twice, k2)
	}
}

func TestHTML(t *testing.T) {
	rs := mustCompile(t, []string{KindCard, KindSecret})
	in := `<p class="4509953566233704">Tarjeta <b>4509 9535 6623 3704</b></p><p>clave: secreto<br>fin</p>`
	got, kinds := rs.ApplyHTML(in)
	want := `<p class="4509953566233704">Tarjeta <b>**** **** **** 3704</b></p><p>clave: ********<br>fin</p>`
	if got != want || !slices.Equal(kinds, []string{KindCard, KindSecret}) {
		t.Fatalf("got %q %v", got, kinds)
	}
}

func TestEmptyRuleset(t *testing.T) {
	rs := mustCompile(t, nil)
	if got, k := rs.Apply("4509 9535 6623 3704"); got != "4509 9535 6623 3704" || k != nil {
		t.Fatalf("got %q %v", got, k)
	}
}
