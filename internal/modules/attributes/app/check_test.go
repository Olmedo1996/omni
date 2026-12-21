package app_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/attributes/app"
	"github.com/Olmedo1996/omni/internal/modules/attributes/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
)

func TestCheck(t *testing.T) {
	defs := map[string]domain.Definition{
		"order": {Key: "order", Type: domain.TypeText},
		"vip":   {Key: "vip", Type: domain.TypeCheckbox},
	}
	ch, err := app.Check(defs, map[string]json.RawMessage{"order": json.RawMessage(`"A-1"`), "vip": json.RawMessage(`""`)}, nil)
	require.NoError(t, err)
	require.Equal(t, map[string]any{"order": "A-1"}, ch.Set)
	require.Equal(t, []string{"vip"}, ch.Unset, "an empty value removes the key")

	_, err = app.Check(defs, map[string]json.RawMessage{"other": json.RawMessage(`"x"`)}, nil)
	var unknown *customattrs.UnknownAttributeError
	require.ErrorAs(t, err, &unknown)
	require.Equal(t, "other", unknown.Key)

	_, err = app.Check(defs, nil, []string{"gone"})
	require.ErrorAs(t, err, &unknown)

	_, err = app.Check(defs, map[string]json.RawMessage{"vip": json.RawMessage(`"yes"`)}, nil)
	var invalid *customattrs.InvalidValueError
	require.ErrorAs(t, err, &invalid)
	require.Equal(t, "vip", invalid.Key)

	_, err = app.Check(defs, map[string]json.RawMessage{"vip": json.RawMessage(`true`)}, []string{"vip"})
	require.ErrorAs(t, err, &invalid, "a key both set and removed")

	many := map[string]json.RawMessage{}
	for i := range app.MaxChangesPerRequest + 1 {
		many[strings.Repeat("k", i+1)] = json.RawMessage(`"x"`)
	}
	_, err = app.Check(defs, many, nil)
	var tooMany *customattrs.TooManyChangesError
	require.ErrorAs(t, err, &tooMany)
}
