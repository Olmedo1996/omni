package domain_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/attributes/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
)

func seq() func() string {
	n := 0
	return func() string { n++; return string(rune('a' + n - 1)) }
}

func fieldCodes(t *testing.T, err error) map[string]string {
	t.Helper()
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	out := map[string]string{}
	for _, f := range ve.Fields {
		if _, ok := out[f.Field]; !ok {
			out[f.Field] = f.Code // the first problem of each field
		}
	}
	return out
}

func TestCheckNew(t *testing.T) {
	d, err := domain.CheckNew(domain.NewDefinition{Model: domain.ModelContact, Key: " plan ", Name: " Plan ", Type: domain.TypeList, Options: []string{"Básico", "Pro"}}, seq())
	require.NoError(t, err)
	require.Equal(t, "plan", d.Key)
	require.Equal(t, "Plan", d.Name)
	require.Equal(t, []domain.Option{{ID: "a", Label: "Básico"}, {ID: "b", Label: "Pro"}}, d.Options)

	_, err = domain.CheckNew(domain.NewDefinition{Model: "x", Key: "1abc", Name: "", Type: "y"}, seq())
	require.Equal(t, map[string]string{"model": "invalid", "type": "invalid", "key": "invalid", "name": "required"}, fieldCodes(t, err))

	_, err = domain.CheckNew(domain.NewDefinition{Model: domain.ModelContact, Key: "plan", Name: "Plan", Type: domain.TypeList}, seq())
	require.Equal(t, "required", fieldCodes(t, err)["options"], "a list needs options")

	_, err = domain.CheckNew(domain.NewDefinition{Model: domain.ModelContact, Key: "plan", Name: "Plan", Type: domain.TypeText, Options: []string{"a"}}, seq())
	require.Equal(t, "invalid", fieldCodes(t, err)["options"], "only a list has options")

	_, err = domain.CheckNew(domain.NewDefinition{Model: domain.ModelContact, Key: "plan", Name: "Plan", Type: domain.TypeList, Options: []string{"Pro", "pro"}}, seq())
	require.Equal(t, "repeated", fieldCodes(t, err)["options"])

	_, err = domain.CheckNew(domain.NewDefinition{Model: domain.ModelConversation, Key: "status", Name: "Estado", Type: domain.TypeText}, seq())
	require.ErrorIs(t, err, domain.ErrReservedKey)
	_, err = domain.CheckNew(domain.NewDefinition{Model: domain.ModelContact, Key: "status", Name: "Estado", Type: domain.TypeText}, seq())
	require.NoError(t, err, "status is a standard field of conversations only")
}

func TestApply(t *testing.T) {
	d, err := domain.CheckNew(domain.NewDefinition{Model: domain.ModelContact, Key: "plan", Name: "Plan", Type: domain.TypeList, Options: []string{"Básico", "Pro"}}, seq())
	require.NoError(t, err)

	name := "Plan contratado"
	opts := []domain.Option{{ID: "b", Label: "Profesional"}, {Label: "Empresa"}}
	next, removed, err := domain.Apply(d, domain.Patch{Name: &name, Options: &opts}, func() string { return "z" })
	require.NoError(t, err)
	require.Equal(t, "Plan contratado", next.Name)
	require.Equal(t, "plan", next.Key, "the key never changes")
	require.Equal(t, []domain.Option{{ID: "b", Label: "Profesional"}, {ID: "z", Label: "Empresa"}}, next.Options)
	require.Equal(t, []string{"a"}, removed)

	bad := []domain.Option{{ID: "nope", Label: "X"}}
	_, _, err = domain.Apply(d, domain.Patch{Options: &bad}, seq())
	require.Equal(t, "invalid", fieldCodes(t, err)["options"], "an unknown option id")

	text, err := domain.CheckNew(domain.NewDefinition{Model: domain.ModelContact, Key: "note", Name: "Nota", Type: domain.TypeText}, seq())
	require.NoError(t, err)
	_, _, err = domain.Apply(text, domain.Patch{Options: &opts}, seq())
	require.Equal(t, "invalid", fieldCodes(t, err)["options"])
}

func TestValue(t *testing.T) {
	def := func(typ domain.Type) domain.Definition {
		return domain.Definition{Key: "k", Type: typ, Options: []domain.Option{{ID: "pro", Label: "Pro"}}}
	}
	for _, c := range []struct {
		typ  domain.Type
		raw  string
		want any
		err  error
	}{
		{domain.TypeText, `"  A-1234 "`, "A-1234", nil},
		{domain.TypeText, `"a\nb"`, nil, errors.New("invalid")},
		{domain.TypeText, `"` + strings.Repeat("x", 501) + `"`, nil, errors.New("invalid")},
		{domain.TypeText, `12`, nil, errors.New("invalid")},
		{domain.TypeText, `""`, nil, domain.ErrEmpty},
		{domain.TypeText, `null`, nil, domain.ErrEmpty},
		{domain.TypeNumber, `1234.5`, json.Number("1234.5"), nil},
		{domain.TypeNumber, `-3`, json.Number("-3"), nil},
		{domain.TypeNumber, `1e3`, nil, errors.New("invalid")},
		{domain.TypeNumber, `1234567890123456`, nil, errors.New("invalid")},
		{domain.TypeNumber, `1.1234567`, nil, errors.New("invalid")},
		{domain.TypeNumber, `"12"`, nil, errors.New("invalid")},
		{domain.TypeDate, `"2026-12-21"`, "2026-12-21", nil},
		{domain.TypeDate, `"21/12/2026"`, nil, errors.New("invalid")},
		{domain.TypeDate, `"2026-02-30"`, nil, errors.New("invalid")},
		{domain.TypeList, `"pro"`, "pro", nil},
		{domain.TypeList, `"Pro"`, nil, errors.New("invalid")},
		{domain.TypeList, `3`, nil, errors.New("invalid")},
		{domain.TypeCheckbox, `true`, true, nil},
		{domain.TypeCheckbox, `false`, false, nil},
		{domain.TypeCheckbox, `"true"`, nil, errors.New("invalid")},
		{domain.TypeLink, `"https://example.com/pedido/1"`, "https://example.com/pedido/1", nil},
		{domain.TypeLink, `"http://example.com"`, nil, errors.New("invalid")},
		{domain.TypeLink, `"https://user:pw@example.com"`, nil, errors.New("invalid")},
		{domain.TypeLink, `"https://"`, nil, errors.New("invalid")},
	} {
		got, err := def(c.typ).Value(json.RawMessage(c.raw))
		switch {
		case c.err == nil:
			require.NoError(t, err, "%s %s", c.typ, c.raw)
			require.Equal(t, c.want, got, "%s %s", c.typ, c.raw)
		case errors.Is(c.err, domain.ErrEmpty):
			require.ErrorIs(t, err, domain.ErrEmpty, "%s %s", c.typ, c.raw)
		default:
			require.Error(t, err, "%s %s", c.typ, c.raw)
			require.NotErrorIs(t, err, domain.ErrEmpty, "%s %s", c.typ, c.raw)
		}
	}
}

func TestCheck(t *testing.T) {
	defs := map[string]domain.Definition{
		"order": {Key: "order", Type: domain.TypeText},
		"vip":   {Key: "vip", Type: domain.TypeCheckbox},
	}
	ch, err := domain.Check(defs, map[string]json.RawMessage{"order": json.RawMessage(`"A-1"`), "vip": json.RawMessage(`""`)}, nil)
	require.NoError(t, err)
	require.Equal(t, map[string]any{"order": "A-1"}, ch.Set)
	require.Equal(t, []string{"vip"}, ch.Unset, "an empty value removes the key")

	_, err = domain.Check(defs, map[string]json.RawMessage{"other": json.RawMessage(`"x"`)}, nil)
	var unknown *customattrs.UnknownAttributeError
	require.ErrorAs(t, err, &unknown)
	require.Equal(t, "other", unknown.Key)

	_, err = domain.Check(defs, nil, []string{"gone"})
	require.ErrorAs(t, err, &unknown)

	_, err = domain.Check(defs, map[string]json.RawMessage{"vip": json.RawMessage(`"yes"`)}, nil)
	var invalid *customattrs.InvalidValueError
	require.ErrorAs(t, err, &invalid)
	require.Equal(t, "vip", invalid.Key)

	_, err = domain.Check(defs, map[string]json.RawMessage{"vip": json.RawMessage(`true`)}, []string{"vip"})
	require.ErrorAs(t, err, &invalid, "a key both set and removed")

	many := map[string]json.RawMessage{}
	for i := range domain.MaxChangesPerRequest + 1 {
		many[strings.Repeat("k", i+1)] = json.RawMessage(`"x"`)
	}
	_, err = domain.Check(defs, many, nil)
	var tooMany *customattrs.TooManyChangesError
	require.ErrorAs(t, err, &tooMany)
}
