//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type apiKeyOut struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Hint     string `json:"hint"`
	ReadOnly bool   `json:"read_only"`
	State    string `json:"state"`
	ByName   string `json:"created_by_name"`
}

type createdKey struct {
	Key    apiKeyOut `json:"key"`
	Secret string    `json:"secret"`
}

// keyDo serves one request of an integration: the key in Authorization, no cookie, no
// Origin and no CSRF token.
func keyDo(e *testkit.Env, key, method, path, body string) *httptest.ResponseRecorder {
	var r *strings.Reader
	if body == "" {
		r = strings.NewReader("")
	} else {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequestWithContext(context.Background(), method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	rec := httptest.NewRecorder()
	e.Handler.ServeHTTP(rec, req)
	return rec
}

// Spec 0043 §12: an administrator creates keys; a key reads and writes contacts and
// conversations without session or CSRF, a read-only key only reads, a key never manages
// anything, and a revoked or unknown key is 401.
func TestAPIKeys_CreateUseAndRevoke(t *testing.T) {
	w := newAutomationWorld(t)
	conv := w.write("c1", "hola")

	// Only administrators manage keys.
	require.Equal(t, http.StatusForbidden, w.ana.Do(http.MethodGet, "/api/v1/api-keys", "").Code)
	require.Equal(t, "validation_failed", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/api-keys", `{"name":" ","read_only":false,"expires_in_days":90}`), http.StatusUnprocessableEntity))

	rw := testkit.Decode[createdKey](t, w.admin.Do(http.MethodPost, "/api/v1/api-keys", `{"name":"Mi CRM","read_only":false,"expires_in_days":90}`), http.StatusCreated)
	require.True(t, strings.HasPrefix(rw.Secret, "omni_"))
	assert.Equal(t, rw.Secret[len(rw.Secret)-4:], rw.Key.Hint)
	assert.Equal(t, "active", rw.Key.State)
	assert.NotEmpty(t, rw.Key.ByName)
	require.Equal(t, "name_taken", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/api-keys", `{"name":"mi crm","read_only":true,"expires_in_days":0}`), http.StatusConflict))
	ro := testkit.Decode[createdKey](t, w.admin.Do(http.MethodPost, "/api/v1/api-keys", `{"name":"Tablero","read_only":true,"expires_in_days":0}`), http.StatusCreated)

	// The list never shows a secret, and the database keeps only its hash.
	list := w.admin.Do(http.MethodGet, "/api/v1/api-keys", "")
	require.Equal(t, http.StatusOK, list.Code)
	assert.NotContains(t, list.Body.String(), rw.Secret)
	assert.Len(t, testkit.Decode[struct {
		Items []apiKeyOut `json:"items"`
	}](t, list, http.StatusOK).Items, 2)
	// The stored value is the 32-byte hash of the secret (a hash can hold any byte, so it is
	// compared, never read as text).
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM api_keys WHERE octet_length(secret_hash) = 32 AND secret_hash = sha256(convert_to($1, 'UTF8'))`, rw.Secret))

	// The key reads conversations and writes contacts and messages.
	got := keyDo(w.e, rw.Secret, http.MethodGet, "/api/v1/conversations/"+conv, "")
	require.Equal(t, http.StatusOK, got.Code, got.Body.String())
	created := keyDo(w.e, rw.Secret, http.MethodPost, "/api/v1/contacts", `{"name":"Desde el CRM","email":"crm@cliente.test"}`)
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	note := keyDo(w.e, rw.Secret, http.MethodPost, "/api/v1/conversations/"+conv+"/messages", `{"kind":"note","body":"pedido 123 en camino","client_message_id":"k-1"}`)
	require.Equal(t, http.StatusCreated, note.Code, note.Body.String())

	// Never the keys, the AI or the company settings.
	assert.Equal(t, http.StatusForbidden, keyDo(w.e, rw.Secret, http.MethodGet, "/api/v1/api-keys", "").Code)
	assert.Equal(t, http.StatusForbidden, keyDo(w.e, rw.Secret, http.MethodGet, "/api/v1/ai/settings", "").Code)
	assert.Equal(t, http.StatusForbidden, keyDo(w.e, rw.Secret, http.MethodPost, "/api/v1/conversations/"+conv+"/ai/summary", "").Code)
	assert.Equal(t, http.StatusForbidden, keyDo(w.e, rw.Secret, http.MethodPost, "/api/v1/inboxes", `{"name":"x"}`).Code)
	assert.Equal(t, http.StatusForbidden, keyDo(w.e, rw.Secret, http.MethodPatch, "/api/v1/tenant", `{"name":"x"}`).Code)

	// A read-only key only reads.
	require.Equal(t, http.StatusOK, keyDo(w.e, ro.Secret, http.MethodGet, "/api/v1/contacts", "").Code)
	require.Equal(t, "read_only_key", testkit.Code(t, keyDo(w.e, ro.Secret, http.MethodPost, "/api/v1/contacts", `{"name":"No"}`), http.StatusForbidden))

	// Revoked, unknown or of another company: 401, and revoking twice is fine.
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, "/api/v1/api-keys/"+rw.Key.ID, "").Code)
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, "/api/v1/api-keys/"+rw.Key.ID, "").Code)
	require.Equal(t, "invalid_api_key", testkit.Code(t, keyDo(w.e, rw.Secret, http.MethodGet, "/api/v1/conversations", ""), http.StatusUnauthorized))
	require.Equal(t, "invalid_api_key", testkit.Code(t, keyDo(w.e, "omni_nope", http.MethodGet, "/api/v1/conversations", ""), http.StatusUnauthorized))
	forged := "omni_" + strings.Repeat("A", 64)
	require.Equal(t, "invalid_api_key", testkit.Code(t, keyDo(w.e, forged, http.MethodGet, "/api/v1/conversations", ""), http.StatusUnauthorized))

	listed := testkit.Decode[struct {
		Items []apiKeyOut `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/api-keys", ""), http.StatusOK)
	states := map[string]string{}
	for _, k := range listed.Items {
		states[k.Name] = k.State
	}
	assert.Equal(t, map[string]string{"Mi CRM": "revoked", "Tablero": "active"}, states)
	require.Equal(t, http.StatusNotFound, w.admin.Do(http.MethodDelete, "/api/v1/api-keys/0193a6a4-0000-7000-8000-000000000099", "").Code)
}
