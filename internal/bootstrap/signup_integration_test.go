//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/bootstrap"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/mail/mailtest"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
)

func post(t *testing.T, h http.Handler, path, body string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", devOrigin)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// Spec 0003 acceptance: sign-up → the worker sends the email through SMTP (Mailpit) →
// the link confirms the email → login. The api role only enqueues; the worker role
// sends, as two separate jobs clients.
func TestSignup_EndToEndWithMailpit(t *testing.T) {
	ctx := context.Background()
	d := testdb.NewMigrated(t)
	mp := mailtest.StartMailpit(t)
	cfg := loadConfig(t, config.Test)
	cfg.Auth.SignupEnabled = true
	cfg.SMTP = mp.SMTP

	inserter, err := jobs.New(d.AppPool, jobs.Config{Logger: discard})
	require.NoError(t, err)
	h, err := bootstrap.Build(ctx, cfg, d.AppPool, bootstrap.Infra{Jobs: inserter}, discard)
	require.NoError(t, err)

	workers, err := bootstrap.Workers(cfg, d.AppPool, discard)
	require.NoError(t, err)
	worker, err := jobs.New(d.AppPool, jobs.Config{Logger: discard, Workers: workers, Queues: jobs.DefaultQueues()})
	require.NoError(t, err)
	require.NoError(t, worker.Start(ctx))
	t.Cleanup(func() { _ = worker.Stop(ctx) })

	rec := post(t, h, "/api/v1/auth/signup", `{"email":"ana@example.com","display_name":"Ana","password":"correct horse battery","time_zone":"Europe/Madrid"}`, "Accept-Language", "en")
	require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
	// Same answer for an existing email.
	again := post(t, h, "/api/v1/auth/signup", `{"email":"ana@example.com","display_name":"Ana","password":"another password here"}`)
	require.Equal(t, http.StatusAccepted, again.Code)
	require.Equal(t, rec.Body.String(), again.Body.String())

	msgs := mp.WaitFor(t, 1)
	require.Equal(t, "ana@example.com", msgs[0].To)
	require.Equal(t, "Confirm your email for omni", msgs[0].Subject)
	i := strings.Index(msgs[0].Text, devOrigin+"/verify-email?token=")
	require.GreaterOrEqual(t, i, 0, msgs[0].Text)
	token := strings.Fields(msgs[0].Text[i+len(devOrigin+"/verify-email?token="):])[0]

	rec = post(t, h, "/api/v1/auth/login", `{"email":"ana@example.com","password":"correct horse battery"}`)
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Equal(t, "email_not_verified", problem(t, rec)["code"])

	rec = post(t, h, "/api/v1/auth/email-verification", `{"token":"`+token+`"}`)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	rec = post(t, h, "/api/v1/auth/email-verification", `{"token":"`+token+`"}`)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Equal(t, "invalid_token", problem(t, rec)["code"])

	rec = post(t, h, "/api/v1/auth/login", `{"email":"ana@example.com","password":"correct horse battery"}`)
	require.Equal(t, http.StatusOK, rec.Code)
}

func TestSignup_DisabledByDefault(t *testing.T) {
	d := testdb.NewMigrated(t)
	inserter, err := jobs.New(d.AppPool, jobs.Config{Logger: discard})
	require.NoError(t, err)
	h, err := bootstrap.Build(context.Background(), loadConfig(t, config.Test), d.AppPool, bootstrap.Infra{Jobs: inserter}, discard)
	require.NoError(t, err)
	rec := post(t, h, "/api/v1/auth/signup", `{"email":"ana@example.com","display_name":"Ana","password":"correct horse battery"}`)
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Equal(t, "signup_disabled", problem(t, rec)["code"])
}
