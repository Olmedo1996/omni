package testkit

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

// Decode checks the status of rec and decodes its JSON body into a T.
func Decode[T any](t *testing.T, rec *httptest.ResponseRecorder, status int) T {
	t.Helper()
	require.Equal(t, status, rec.Code, rec.Body.String())
	var v T
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &v))
	return v
}

// Code checks the status of a problem response and returns its "code".
func Code(t *testing.T, rec *httptest.ResponseRecorder, status int) string {
	t.Helper()
	p := Decode[map[string]any](t, rec, status)
	c, _ := p["code"].(string)
	return c
}

// ProblemDetail is a problem body without the fields that change on every request.
func ProblemDetail(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var p map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &p))
	for _, k := range []string{"instance", "request_id", "trace_id"} {
		delete(p, k)
	}
	return p
}
