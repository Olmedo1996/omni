package customattrs_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/customattrs"
)

func TestChangedKeys(t *testing.T) {
	current := map[string]any{"plan": "pro", "seats": json.Number("3"), "vip": true}
	ch := customattrs.Changes{Set: map[string]any{"plan": "pro", "seats": json.Number("4"), "order": "A-1"}, Unset: []string{"vip", "missing"}}
	require.Equal(t, []string{"order", "seats", "vip"}, ch.ChangedKeys(current))
	require.Empty(t, customattrs.Changes{Set: map[string]any{"plan": "pro"}}.ChangedKeys(current), "the same value changes nothing")
}

func TestDecodeKeepsNumbersExact(t *testing.T) {
	v, err := customattrs.Decode([]byte(`{"n": 123456789012345, "d": 0.1}`))
	require.NoError(t, err)
	require.Equal(t, json.Number("123456789012345"), v["n"])
	require.Equal(t, `{"d":0.1,"n":123456789012345}`, string(customattrs.Encode(v)))
	empty, err := customattrs.Decode(nil)
	require.NoError(t, err)
	require.Empty(t, empty)
	require.Equal(t, "{}", string(customattrs.Encode(nil)))
}

func TestRequestFromKeepsFifteenDigits(t *testing.T) {
	var body struct {
		Set map[string]any `json:"set"`
	}
	require.NoError(t, json.Unmarshal([]byte(`{"set":{"n":123456789012345,"d":1234.56,"b":true,"s":"x"}}`), &body))
	r, err := customattrs.RequestFrom(body.Set, nil)
	require.NoError(t, err)
	require.JSONEq(t, `123456789012345`, string(r.Set["n"]))
	require.Equal(t, `123456789012345`, string(r.Set["n"]))
	require.Equal(t, `1234.56`, string(r.Set["d"]))
	require.Equal(t, `true`, string(r.Set["b"]))
}

func TestMergeKeepsOwnValues(t *testing.T) {
	require.Equal(t, map[string]any{"a": 1, "b": 2}, customattrs.Merge(map[string]any{"a": 1}, map[string]any{"a": 9, "b": 2}))
}

func TestPath(t *testing.T) {
	require.Equal(t, `$."order_id"`, customattrs.Path("order_id"))
}

func TestMissingToResolve(t *testing.T) {
	sales, support := uuid.New(), uuid.New()
	fields := map[string]customattrs.Field{
		"reason":  {Type: "list", Name: "Motivo", RequiredToResolve: true},
		"order":   {Type: "text", Name: "Pedido", RequiredToResolve: true, ResolveInboxes: []uuid.UUID{sales}},
		"signed":  {Type: "checkbox", Name: "Firmado", RequiredToResolve: true},
		"comment": {Type: "text", Name: "Comentario"},
	}
	got := customattrs.MissingToResolve(fields, map[string]any{"order": "  ", "signed": false}, sales)
	if len(got) != 2 || got[0].Key != "order" || got[1].Key != "reason" {
		t.Fatalf("sales: %+v", got)
	}
	if got := customattrs.MissingToResolve(fields, map[string]any{"reason": "opt1", "signed": true}, support); len(got) != 0 {
		t.Fatalf("support: %+v", got)
	}
}
