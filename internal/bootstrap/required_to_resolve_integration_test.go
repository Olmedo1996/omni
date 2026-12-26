//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type requiredProblem struct {
	Code   string `json:"code"`
	Errors []struct {
		Field string `json:"field"`
		Code  string `json:"code"`
	} `json:"errors"`
}

// resolveAt resolves conv at its current version, with body (may be "").
func (w *automationWorld) resolveAt(conv, body string) *httptest.ResponseRecorder {
	w.e.T.Helper()
	var v int
	require.NoError(w.e.T, w.e.DB.Pool.QueryRow(context.Background(), `SELECT version FROM conversations WHERE id = $1`, conv).Scan(&v))
	w.admin.Extra = map[string]string{"If-Match": `"` + strconv.Itoa(v) + `"`}
	defer func() { w.admin.Extra = nil }()
	return w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/resolve", body)
}

func TestRequiredToResolve(t *testing.T) {
	w := newAutomationWorld(t)

	// Only conversations can require it, and only with inboxes of the company.
	assert.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPost, "/api/v1/attributes",
		`{"model":"contact","key":"plan","name":"Plan","type":"text","required_to_resolve":true}`).Code)
	assert.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPost, "/api/v1/attributes",
		`{"model":"conversation","key":"x","name":"X","type":"text","required_to_resolve":true,"resolve_inbox_ids":["`+uuid.NewString()+`"]}`).Code)

	reason := testkit.Decode[attrDef](t, w.admin.Do(http.MethodPost, "/api/v1/attributes",
		`{"model":"conversation","key":"reason","name":"Motivo","type":"list","options":["Precio","Otro"],"required_to_resolve":true}`), http.StatusCreated)
	testkit.Decode[attrDef](t, w.admin.Do(http.MethodPost, "/api/v1/attributes",
		`{"model":"conversation","key":"signed","name":"Firmado","type":"checkbox","required_to_resolve":true,"resolve_inbox_ids":["`+w.inbox+`"]}`), http.StatusCreated)
	price := reason.Options[0].ID

	// A person cannot resolve with them empty, and is told which ones.
	conv := w.write("q1", "Hola")
	p := testkit.Decode[requiredProblem](t, w.resolveAt(conv, ""), http.StatusUnprocessableEntity)
	require.Equal(t, "required_attributes_missing", p.Code)
	require.Len(t, p.Errors, 2)
	assert.Equal(t, "reason", p.Errors[0].Field)
	assert.Equal(t, "signed", p.Errors[1].Field)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND status <> 'resolved'`, conv))

	// With the values in the same call it stores them and resolves; false is an answer.
	got := testkit.Decode[map[string]any](t, w.resolveAt(conv, `{"attributes":{"reason":"`+price+`","signed":false}}`), http.StatusOK)
	assert.Equal(t, "resolved", got["status"])
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND custom_attributes->>'reason' = $2
		AND custom_attributes->'signed' = 'false'::jsonb`, conv, price))

	// A bad value is refused and nothing changes.
	conv2 := w.write("q2", "Hola")
	assert.Equal(t, "invalid_attribute_value", testkit.Code(t, w.resolveAt(conv2, `{"attributes":{"reason":"nope","signed":true}}`), http.StatusUnprocessableEntity))
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND custom_attributes = '{}'::jsonb`, conv2))

	// A rule that resolves does the rest and leaves resolve skipped with the reason.
	id := w.rule(`{"name":"Cerrar","event":"message_received","conditions":{"match":"all","conditions":[{"field":"message.text","op":"contains_any","values":["listo"]}]},"actions":[{"type":"add_tags","tags":["cerrar"]},{"type":"resolve"}]}`)
	w.write("q2", "listo, gracias")
	w.wait("rule ran", func() bool { return len(w.outcomes(id)) > 0 })
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_tags WHERE conversation_id = $1 AND tag = 'cerrar'`, conv2))
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND status <> 'resolved'`, conv2))
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM automation_runs r, jsonb_array_elements(r.details) d
		WHERE r.rule_id = $1 AND d->>'type' = 'resolve' AND d->>'reason' = 'required_attributes_missing'`, id))

	// Bulk: the one with values resolves, the other is reported.
	conv3 := w.write("q3", "Hola")
	testkit.Decode[map[string]any](t, w.admin.Do(http.MethodPatch, "/api/v1/conversations/"+conv3+"/attributes",
		`{"set":{"reason":"`+price+`","signed":true}}`), http.StatusOK)
	r := testkit.Decode[bulkResult](t, w.admin.Do(http.MethodPost, "/api/v1/conversations/bulk",
		bulkBody("k-req", []string{conv2, conv3}, `{"type":"resolve"}`)), http.StatusOK)
	require.Equal(t, 1, r.Summary.Changed, "%+v", r.Items)
	require.Equal(t, 1, r.Summary.Failed)
	assert.Equal(t, "required_attributes_missing", *r.Items[0].Reason)

	// Out of the inbox scope, or once the attribute is deleted, nothing is required.
	sig := w.e.Count(`SELECT count(*) FROM attribute_definitions WHERE tenant_id = $1 AND key = 'signed'`, w.tenant)
	require.Equal(t, 1, sig)
	var reasonID string
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT id::text FROM attribute_definitions WHERE tenant_id = $1 AND key = 'reason'`, w.tenant).Scan(&reasonID))
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, "/api/v1/attributes/"+reasonID, "").Code)
	conv4 := w.write("q4", "Hola")
	testkit.Decode[map[string]any](t, w.admin.Do(http.MethodPatch, "/api/v1/conversations/"+conv4+"/attributes", `{"set":{"signed":true}}`), http.StatusOK)
	got = testkit.Decode[map[string]any](t, w.resolveAt(conv4, ""), http.StatusOK)
	assert.Equal(t, "resolved", got["status"])
}
