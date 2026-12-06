package mail_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/mail"
	"github.com/Olmedo1996/omni/internal/platform/mail/mailtest"
)

func TestMessage_Validate(t *testing.T) {
	ok := mail.Message{To: "ana@example.com", Subject: "Hola", Text: "texto", HTML: "<p>texto</p>"}
	require.NoError(t, ok.Validate())
	for name, m := range map[string]mail.Message{
		"no recipient":   {Subject: "s", Text: "t"},
		"bad recipient":  {To: "not-an-email", Subject: "s", Text: "t"},
		"two recipients": {To: "a@example.com, b@example.com", Subject: "s", Text: "t"},
		"no subject":     {To: "a@example.com", Text: "t"},
		"header inject":  {To: "a@example.com", Subject: "s\r\nBcc: x@example.com", Text: "t"},
		"no body":        {To: "a@example.com", Subject: "s"},
	} {
		require.Error(t, m.Validate(), name)
	}
}

func TestMemorySender(t *testing.T) {
	s := mailtest.NewSender()
	m := mail.Message{To: "ana@example.com", Subject: "Hola", Text: "t"}
	require.NoError(t, s.Send(context.Background(), m))
	require.Equal(t, []mail.Message{m}, s.Sent())

	s.FailNext(1)
	require.Error(t, s.Send(context.Background(), m))
	require.Len(t, s.Sent(), 1, "a failed send is not recorded")
}

func TestSMTPSender_InvalidMessageFailsBeforeDialing(t *testing.T) {
	s, err := mail.NewSMTPSender(config.SMTP{Host: "127.0.0.1", Port: 1, From: "omni <no-reply@omni.local>", TLS: config.SMTPNone, Timeout: time.Second})
	require.NoError(t, err)
	require.ErrorIs(t, s.Send(context.Background(), mail.Message{}), mail.ErrInvalidMessage)
}

func TestNewSMTPSender_InvalidFrom(t *testing.T) {
	_, err := mail.NewSMTPSender(config.SMTP{Host: "localhost", Port: 1025, From: "nope", TLS: config.SMTPNone, Timeout: time.Second})
	require.Error(t, err)
}
