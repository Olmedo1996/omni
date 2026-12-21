package listfilter_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/customattrs"
	"github.com/Olmedo1996/omni/internal/platform/listfilter"
)

var fields listfilter.Fields = func(name string) (listfilter.Spec, bool) {
	switch name {
	case "assignee":
		return listfilter.Spec{Kind: listfilter.KindRef, Column: "c.assignee_id", Nullable: true}, true
	case "priority":
		return listfilter.Spec{Kind: listfilter.KindEnum, Column: "c.priority", Words: []string{"low", "high"}}, true
	case "created_at":
		return listfilter.Spec{Kind: listfilter.KindTimestamp, Column: "c.created_at"}, true
	case "attr.n":
		return listfilter.Spec{Kind: listfilter.KindAttr, Column: "c.a", Key: "n", Attr: customattrs.Field{Type: customattrs.TypeNumber}}, true
	case "attr.plan":
		return listfilter.Spec{Kind: listfilter.KindAttr, Column: "c.a", Key: "plan", Attr: customattrs.Field{Type: customattrs.TypeList, Options: []string{"pro"}}}, true
	case "attr.note":
		return listfilter.Spec{Kind: listfilter.KindAttr, Column: "c.a", Key: "note", Attr: customattrs.Field{Type: customattrs.TypeText}}, true
	}
	return listfilter.Spec{}, false
}

func compile(t *testing.T, raw string) (string, []any, error) {
	t.Helper()
	f, err := listfilter.Parse(raw)
	require.NoError(t, err)
	b := listfilter.NewBuilder(3)
	sql, err := listfilter.Compile(f, fields, b, time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC))
	return sql, b.Args(), err
}

func TestParse(t *testing.T) {
	f, err := listfilter.Parse(`{"conditions":[{"field":"attr.n","op":"gt","values":[12.5]},{"field":"x","op":"is","values":[true,"a"]}]}`)
	require.NoError(t, err)
	require.Equal(t, []string{"12.5"}, f.Conditions[0].Values)
	require.Equal(t, []string{"true", "a"}, f.Conditions[1].Values)
	empty, err := listfilter.Parse("  ")
	require.NoError(t, err)
	require.True(t, empty.Empty())

	for _, raw := range []string{`nope`, `{"conditions":[],"extra":1}`, `{"conditions":[{"field":"a","op":"is","values":[{"x":1}]}]}`} {
		_, err := listfilter.Parse(raw)
		var fe *listfilter.Error
		require.ErrorAs(t, err, &fe, raw)
	}
	many := `{"conditions":[` + strings.Repeat(`{"field":"a","op":"set"},`, listfilter.MaxConditions) + `{"field":"a","op":"set"}]}`
	_, err = listfilter.Parse(many)
	require.ErrorContains(t, err, "too_many_conditions")
}

func TestCompileUsesParametersOnly(t *testing.T) {
	sql, args, err := compile(t, `{"conditions":[{"field":"priority","op":"is","values":["high"]},{"field":"attr.note","op":"contains","values":["50%'; DROP TABLE x;--"]}]}`)
	require.NoError(t, err)
	require.Equal(t, `(c.priority = ANY($3::text[])) AND ((c.a ->> $4) ILIKE $5)`, sql)
	require.Equal(t, []any{[]string{"high"}, "note", `%50\%'; DROP TABLE x;--%`}, args)
	require.NotContains(t, sql, "DROP")
}

func TestCompileRefNone(t *testing.T) {
	u := uuid.New()
	sql, args, err := compile(t, `{"conditions":[{"field":"assignee","op":"is","values":["`+u.String()+`","none"]}]}`)
	require.NoError(t, err)
	require.Equal(t, `(c.assignee_id = ANY($3::uuid[]) OR c.assignee_id IS NULL)`, sql)
	require.Equal(t, []any{[]uuid.UUID{u}}, args)
	sql, _, err = compile(t, `{"conditions":[{"field":"assignee","op":"is_not","values":["none"]}]}`)
	require.NoError(t, err)
	require.Equal(t, `(NOT COALESCE(c.assignee_id IS NULL, false))`, sql)
}

func TestCompileErrors(t *testing.T) {
	for raw, reason := range map[string]string{
		`{"conditions":[{"field":"nope","op":"is","values":["a"]}]}`:                 "unknown_field",
		`{"conditions":[{"field":"priority","op":"gt","values":["a"]}]}`:             "unknown_operator",
		`{"conditions":[{"field":"priority","op":"is","values":["urgent"]}]}`:        "invalid_value",
		`{"conditions":[{"field":"assignee","op":"is","values":["x"]}]}`:             "invalid_value",
		`{"conditions":[{"field":"attr.n","op":"gt","values":["1e9"]}]}`:             "invalid_value",
		`{"conditions":[{"field":"attr.n","op":"between","values":["1"]}]}`:          "wrong_value_count",
		`{"conditions":[{"field":"attr.plan","op":"is","values":["basic"]}]}`:        "invalid_value",
		`{"conditions":[{"field":"created_at","op":"gt","values":["21/12"]}]}`:       "invalid_value",
		`{"conditions":[{"field":"created_at","op":"within_days","values":["-1"]}]}`: "invalid_value",
	} {
		_, _, err := compile(t, raw)
		var fe *listfilter.Error
		require.ErrorAs(t, err, &fe, raw)
		require.Equal(t, reason, fe.Reason, raw)
		require.Equal(t, 0, fe.Index, raw)
		require.Equal(t, "filter.conditions.0", fe.Field())
	}
}

func TestCompileDates(t *testing.T) {
	sql, args, err := compile(t, `{"conditions":[{"field":"created_at","op":"between","values":["2026-12-01","2026-12-02"]},{"field":"created_at","op":"within_days","values":["7"]}]}`)
	require.NoError(t, err)
	require.Equal(t, `(c.created_at >= $3 AND c.created_at < $4) AND (c.created_at >= $5)`, sql)
	require.Equal(t, time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), args[1], "between includes the last day")
	require.Equal(t, time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC), args[2])
}

func TestCompile_LeavesOutIgnoredFields(t *testing.T) {
	f, err := listfilter.Parse(`{"conditions":[{"field":"attr.gone","op":"set"},{"field":"priority","op":"is","values":["high"]}]}`)
	require.NoError(t, err)
	fields := func(name string) (listfilter.Spec, bool) {
		if name == "attr.gone" {
			return listfilter.Spec{Kind: listfilter.KindIgnored}, true
		}
		return listfilter.Spec{Kind: listfilter.KindEnum, Column: "c.priority", Words: []string{"high"}}, true
	}
	b := listfilter.NewBuilder(1)
	sql, err := listfilter.Compile(f, fields, b, time.Now())
	require.NoError(t, err)
	require.Equal(t, "(c.priority = ANY($1::text[]))", sql)
}
