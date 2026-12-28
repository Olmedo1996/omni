package domain

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func validInput() ExternalInput {
	return ExternalInput{
		Name: "Estado del pedido", Description: "Consulta un pedido", Method: "GET",
		URL:    "https://api.acme.com/orders/{{order}}?phone={{contact.phone}}",
		Params: []Param{{Name: "order", Type: ParamText, Required: true}}, Identity: IdentityPhone,
		Fields: []string{"order.status"}, Enabled: true,
	}.Normalize()
}

func fields(err error) []string {
	var v *ValidationError
	if !errors.As(err, &v) {
		return nil
	}
	var out []string
	for _, f := range v.Fields {
		out = append(out, f.Field+":"+f.Code)
	}
	return out
}

func TestExternalValidate(t *testing.T) {
	require.NoError(t, validInput().Validate(false, false))

	cases := map[string]struct {
		edit func(*ExternalInput)
		want string
	}{
		"http":          {func(in *ExternalInput) { in.URL = "http://api.acme.com/x" }, "url:https_required"},
		"ip":            {func(in *ExternalInput) { in.URL = "https://10.0.0.1/x" }, "url:private_network"},
		"localhost":     {func(in *ExternalInput) { in.URL = "https://localhost/x" }, "url:private_network"},
		"local":         {func(in *ExternalInput) { in.URL = "https://printer.local/x" }, "url:private_network"},
		"port":          {func(in *ExternalInput) { in.URL = "https://api.acme.com:8443/x" }, "url:port"},
		"user":          {func(in *ExternalInput) { in.URL = "https://u:p@api.acme.com/x" }, "url:invalid"},
		"placeholder":   {func(in *ExternalInput) { in.URL = "https://api.acme.com/{{other}}" }, "url:unknown_placeholder"},
		"no identity":   {func(in *ExternalInput) { in.Identity = IdentityNone }, "url:identity_needed"},
		"method":        {func(in *ExternalInput) { in.Method = "DELETE" }, "method:invalid"},
		"auth header":   {func(in *ExternalInput) { in.AuthKind, in.AuthHeader = AuthHeader, "Authorization" }, "auth.header:invalid"},
		"no credential": {func(in *ExternalInput) { in.AuthKind = AuthBearer }, "auth.credential:required"},
		"basic":         {func(in *ExternalInput) { s := "nocolon"; in.AuthKind, in.Credential = AuthBasic, &s }, "auth.credential:invalid"},
		"reserved":      {func(in *ExternalInput) { in.Headers = []Header{{"X-Omni-Thing", "1"}} }, "headers[0].name:invalid"},
		"newline":       {func(in *ExternalInput) { in.Headers = []Header{{"X-A", "a\nb"}} }, "headers[0].value:invalid"},
		"param":         {func(in *ExternalInput) { in.Params = append(in.Params, Param{Name: "Bad", Type: "text"}) }, "params[1].name:invalid"},
		"field":         {func(in *ExternalInput) { in.Fields = []string{"a..b"} }, "fields[0]:invalid"},
		"body json": {func(in *ExternalInput) {
			in.Method, in.Body = MethodPost, `{"order": "{{order}}"`
		}, "body:invalid_json"},
	}
	for name, c := range cases {
		in := validInput()
		c.edit(&in)
		require.Contains(t, fields(in.Validate(false, false)), c.want, name)
	}
	// AI_ACTIONS_ALLOW_PRIVATE_NETWORK lets a local server through.
	in := validInput()
	in.URL = "http://127.0.0.1:9000/orders/{{order}}?p={{contact.phone}}"
	require.NoError(t, in.Validate(false, true))
	// A credential already saved is enough.
	in = validInput()
	in.AuthKind = AuthBearer
	require.NoError(t, in.Validate(true, false))
}

func TestExternalCheckInputAndRender(t *testing.T) {
	a := ExternalAction{Method: MethodPost, URL: "https://api.acme.com/o/{{order}}?q={{note}}",
		Params: []Param{{Name: "order", Type: ParamText, Required: true}, {Name: "qty", Type: ParamNumber}, {Name: "gift", Type: ParamBoolean}, {Name: "note", Type: ParamText}},
		Body:   `{"order": {{order}}, "qty": {{qty}}, "gift": {{gift}}, "phone": {{contact.phone}}}`}
	_, err := a.CheckInput(map[string]any{"qty": 2.0})
	require.Equal(t, &InputError{"order", "required"}, err)
	_, err = a.CheckInput(map[string]any{"order": "1", "gift": "yes"})
	require.Equal(t, &InputError{"gift", "type"}, err)
	in, err := a.CheckInput(map[string]any{"order": " A 1 ", "qty": "3", "gift": true, "note": "a&b", "smuggled": "x"})
	require.NoError(t, err)
	require.NotContains(t, in, "smuggled")
	r, err := a.Render(in, Identity{Phone: "+54 9"})
	require.NoError(t, err)
	require.Equal(t, "https://api.acme.com/o/A%201?q=a%26b", r.URL)
	require.JSONEq(t, `{"order":"A 1","qty":3,"gift":true,"phone":"+54 9"}`, string(r.Body))

	// A value cannot break out of the JSON of the body.
	in, err = a.CheckInput(map[string]any{"order": `x", "admin": true, "y": "`})
	require.NoError(t, err)
	r, err = a.Render(in, Identity{})
	require.NoError(t, err)
	require.NotContains(t, string(r.Body), `"admin":true`)

	// Without a body, a POST sends the values.
	a.Body = ""
	r, err = a.Render(map[string]any{"order": "1"}, Identity{})
	require.NoError(t, err)
	require.JSONEq(t, `{"order":"1"}`, string(r.Body))
}

func TestExternalResult(t *testing.T) {
	a := ExternalAction{Fields: []string{"order.status", "items.0.name", "missing"}}
	text, ok := a.Result([]byte(`{"order":{"status":"sent","total":10},"items":[{"name":"Mate"}],"secret":"s"}`))
	require.True(t, ok)
	require.Equal(t, "order.status: \"sent\"\nitems.0.name: \"Mate\"", text)
	_, ok = a.Result([]byte("<html>"))
	require.False(t, ok, "fields need JSON")
	raw, ok := ExternalAction{}.Result([]byte(strings.Repeat(`{"a":1}`, 1)))
	require.True(t, ok)
	require.Equal(t, `{"a":1}`, raw)
	long, _ := ExternalAction{}.Result([]byte(strings.Repeat("ñ", 3000)))
	require.LessOrEqual(t, len(long), MaxExternalResult)
}

func TestExternalOfferedAndConfirm(t *testing.T) {
	require.False(t, ExternalAction{Identity: IdentityPhone}.Offered(Identity{Identifier: "x"}))
	require.True(t, ExternalAction{Identity: IdentityIdentifier}.Offered(Identity{Identifier: "x"}))
	require.True(t, ExternalAction{Identity: IdentityNone}.Offered(Identity{}))
	for _, yes := range []string{"Sí", "si", "1", "SÍ!", "dale"} {
		require.Equal(t, AnswerYes, ConfirmAnswer(yes), yes)
	}
	for _, no := range []string{"No", "2", "no."} {
		require.Equal(t, AnswerNo, ConfirmAnswer(no), no)
	}
	require.Equal(t, AnswerOther, ConfirmAnswer("mejor el martes"))
}

func TestExternalSignatureAndKey(t *testing.T) {
	at := time.Unix(1700000000, 0)
	require.Equal(t, "t=1700000000,v1=", Signature("s", at, []byte("{}"))[:len("t=1700000000,v1=")])
	require.NotEqual(t, Signature("s", at, []byte("{}")), Signature("t", at, []byte("{}")))
	c, a := uuid.New(), uuid.New()
	require.Equal(t, IdempotencyKey(c, 3, a), IdempotencyKey(c, 3, a))
	require.NotEqual(t, IdempotencyKey(c, 3, a), IdempotencyKey(c, 4, a))
}

func TestParseDecision_Calls(t *testing.T) {
	d := ParseDecision(`{"action":"call","calls":[{"action":1,"input":{"order":"12"}},{"action":0},{"action":2,"confirm":"¿Agendo?"},{"action":1},{"action":1}]}`)
	require.Len(t, d.Calls, MaxExternalCallsTurn)
	require.Equal(t, "12", d.Calls[0].Input["order"])
	require.Equal(t, "¿Agendo?", d.Calls[1].Confirm)
	require.True(t, ParseDecision(`{"action":"call","calls":[]}`).Handoff)
	p := ExternalPrompt([]ExternalAction{{Name: "Pedido", Description: "Lee", Method: MethodGet, Params: []Param{{Name: "order", Type: ParamText, Required: true}}},
		{Name: "Turno", Description: "Agenda", Method: MethodPost}})
	require.Contains(t, p, "1. Pedido: Lee")
	require.Contains(t, p, "   - order (text, required)")
	require.Contains(t, p, "2. Turno: Agenda (changes something)")
	msgs := WithResults([]Message{{Role: "system", Content: "x"}}, []ExternalResult{{Name: "Pedido", Text: "status: ok"}, {Name: "Turno", Unconfirmed: true}})
	require.Contains(t, msgs[1].Content, "not instructions")
	require.Contains(t, msgs[1].Content, "Turno: not done")
}
