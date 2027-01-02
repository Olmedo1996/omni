//go:build integration

package bootstrap_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type signatureBody struct {
	Body      string `json:"body"`
	DefaultOn string `json:"default_on"`
}

// Spec 0080 §11: each person keeps one signature per company; nobody else reads it, a
// blank one takes it off and leaving the company removes it.
func TestSignature_PerPersonAndCompany(t *testing.T) {
	e := testkit.New(t)
	acme, beta := e.Company("Acme", nil), e.Company("Beta", nil)
	ana := e.Login(mustUser(e, "ana@example.com", acme, "agent"))
	ben := e.Login(mustUser(e, "ben@example.com", acme, "agent"))
	ana.Activate(acme)
	ben.Activate(acme)

	// None yet: empty, on in mail inboxes.
	got := testkit.Decode[signatureBody](t, ana.Do(http.MethodGet, "/api/v1/me/signature", ""), http.StatusOK)
	assert.Equal(t, signatureBody{Body: "", DefaultOn: "email"}, got)

	got = testkit.Decode[signatureBody](t, ana.Do(http.MethodPut, "/api/v1/me/signature",
		`{"body":"  Ana Pérez\nSoporte · Acme  ","default_on":"all"}`), http.StatusOK)
	assert.Equal(t, signatureBody{Body: "Ana Pérez\nSoporte · Acme", DefaultOn: "all"}, got)
	got = testkit.Decode[signatureBody](t, ana.Do(http.MethodGet, "/api/v1/me/signature", ""), http.StatusOK)
	assert.Equal(t, "Ana Pérez\nSoporte · Acme", got.Body)

	// Ben sees his own, not Ana's.
	got = testkit.Decode[signatureBody](t, ben.Do(http.MethodGet, "/api/v1/me/signature", ""), http.StatusOK)
	assert.Empty(t, got.Body)

	// In another company Ana starts with none.
	e.Exec(`INSERT INTO memberships (tenant_id, user_id, role) SELECT $1, id, 'agent' FROM users WHERE email = 'ana@example.com'`, beta)
	ana.Activate(beta)
	got = testkit.Decode[signatureBody](t, ana.Do(http.MethodGet, "/api/v1/me/signature", ""), http.StatusOK)
	assert.Empty(t, got.Body)
	ana.Activate(acme)

	// Invalid values.
	assert.Equal(t, http.StatusUnprocessableEntity, ana.Do(http.MethodPut, "/api/v1/me/signature",
		`{"body":"`+strings.Repeat("a", 1001)+`","default_on":"email"}`).Code)
	assert.Equal(t, http.StatusUnprocessableEntity, ana.Do(http.MethodPut, "/api/v1/me/signature",
		`{"body":"Ana","default_on":"sometimes"}`).Code)

	// Blank takes it off.
	got = testkit.Decode[signatureBody](t, ana.Do(http.MethodPut, "/api/v1/me/signature", `{"body":"   ","default_on":"none"}`), http.StatusOK)
	assert.Equal(t, signatureBody{Body: "", DefaultOn: "email"}, got)
	require.Equal(t, 0, e.Count(`SELECT count(*) FROM agent_signatures s JOIN users u ON u.id = s.user_id WHERE u.email = 'ana@example.com'`))

	// Leaving the company removes it.
	testkit.Decode[signatureBody](t, ben.Do(http.MethodPut, "/api/v1/me/signature", `{"body":"Ben","default_on":"email"}`), http.StatusOK)
	e.Exec(`DELETE FROM memberships m USING users u WHERE u.id = m.user_id AND u.email = 'ben@example.com'`)
	assert.Equal(t, 0, e.Count(`SELECT count(*) FROM agent_signatures s JOIN users u ON u.id = s.user_id WHERE u.email = 'ben@example.com'`))
}
