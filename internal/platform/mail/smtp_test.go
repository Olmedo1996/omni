package mail_test

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/mail"
)

// rejectingSMTP is a minimal SMTP server that refuses every recipient with 550.
func rejectingSMTP(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				_ = c.SetDeadline(time.Now().Add(5 * time.Second))
				r := bufio.NewReader(c)
				write := func(s string) { _, _ = c.Write([]byte(s + "\r\n")) }
				write("220 test ESMTP")
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					switch cmd := strings.ToUpper(strings.TrimSpace(line)); {
					case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
						write("250 test")
					case strings.HasPrefix(cmd, "MAIL FROM"):
						write("250 ok")
					case strings.HasPrefix(cmd, "RCPT TO"):
						write("550 5.1.1 mailbox unavailable")
					case strings.HasPrefix(cmd, "QUIT"):
						write("221 bye")
						return
					default:
						write("250 ok")
					}
				}
			}(conn)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// Spec 0003 §10: job errors are stored and logged, so they must not carry the recipient.
func TestSMTPSender_ErrorHasNoRecipient(t *testing.T) {
	s, err := mail.NewSMTPSender(config.SMTP{
		Host: "127.0.0.1", Port: rejectingSMTP(t), From: "omni <no-reply@omni.local>",
		TLS: config.SMTPNone, Timeout: 5 * time.Second,
	})
	require.NoError(t, err)
	err = s.Send(context.Background(), mail.Message{To: "victim@example.com", Subject: "Hola", Text: "t"})
	require.Error(t, err)
	require.NotContains(t, err.Error(), "victim")
	require.Contains(t, err.Error(), "550")
}
