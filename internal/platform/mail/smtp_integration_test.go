//go:build integration

package mail_test

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/mail"
	"github.com/Olmedo1996/omni/internal/platform/mail/mailtest"
)

func TestSMTPSender_SendsToMailpit(t *testing.T) {
	mp := mailtest.StartMailpit(t)
	s, err := mail.NewSMTPSender(mp.SMTP)
	require.NoError(t, err)

	require.NoError(t, s.Send(context.Background(), mail.Message{
		To: "ana@example.com", Subject: "Confirma tu email · omni", Text: "Abre https://app.example.com/verify-email?token=x", HTML: "<p>Confirma</p>",
	}))

	got := mp.WaitFor(t, 1)
	require.Equal(t, "ana@example.com", got[0].To)
	require.Equal(t, "no-reply@omni.local", got[0].From)
	require.Equal(t, "Confirma tu email · omni", got[0].Subject)
	require.Contains(t, got[0].Text, "verify-email?token=x")
	require.Contains(t, got[0].HTML, "<p>Confirma</p>")
}

// A dead server fails within the timeout and the error carries neither the recipient
// nor the body.
func TestSMTPSender_ServerDown(t *testing.T) {
	var logs bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	s, err := mail.NewSMTPSender(config.SMTP{Host: "127.0.0.1", Port: 1, From: "no-reply@omni.local", TLS: config.SMTPNone, Timeout: 2 * time.Second})
	require.NoError(t, err)
	start := time.Now()
	err = s.Send(context.Background(), mail.Message{To: "ana@example.com", Subject: "s", Text: "secret-link"})
	require.Error(t, err)
	require.Less(t, time.Since(start), 5*time.Second)
	require.NotContains(t, err.Error(), "ana@example.com")
	require.NotContains(t, err.Error(), "secret-link")
	require.NotContains(t, logs.String(), "ana@example.com")
}
