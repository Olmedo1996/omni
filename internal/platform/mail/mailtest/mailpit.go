//go:build integration

package mailtest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/Olmedo1996/omni/internal/platform/config"
)

// MailpitImage is the same image as docker-compose.yml.
const MailpitImage = "axllent/mailpit:v1.34"

// Mailpit is a real SMTP server for integration tests, with an HTTP API to read what it
// received.
type Mailpit struct {
	SMTP config.SMTP
	api  string
}

// StartMailpit starts a Mailpit container for the test.
func StartMailpit(t testing.TB) *Mailpit {
	t.Helper()
	ctx := context.Background()
	ctr, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        MailpitImage,
			ExposedPorts: []string{"1025/tcp", "8025/tcp"},
			WaitingFor:   wait.ForHTTP("/livez").WithPort("8025/tcp").WithStartupTimeout(60 * time.Second),
		},
		Started: true,
	})
	testcontainers.CleanupContainer(t, ctr)
	require.NoError(t, err)
	host, err := ctr.Host(ctx)
	require.NoError(t, err)
	smtpPort, err := ctr.MappedPort(ctx, "1025/tcp")
	require.NoError(t, err)
	apiPort, err := ctr.MappedPort(ctx, "8025/tcp")
	require.NoError(t, err)
	return &Mailpit{
		SMTP: config.SMTP{Host: host, Port: int(smtpPort.Num()), From: "omni <no-reply@omni.local>", TLS: config.SMTPNone, Timeout: 10 * time.Second},
		api:  fmt.Sprintf("http://%s:%d", host, int(apiPort.Num())),
	}
}

// Received is one message as Mailpit stores it.
type Received struct {
	ID      string
	From    string
	To      string
	Subject string
	Text    string
	HTML    string
}

// Messages returns every message received, newest first, with their bodies
// (GET /api/v1/messages and GET /api/v1/message/{ID}).
func (m *Mailpit) Messages(t testing.TB) []Received {
	t.Helper()
	var list struct {
		Messages []struct {
			ID      string
			From    struct{ Address string }
			To      []struct{ Address string }
			Subject string
		} `json:"messages"`
	}
	m.get(t, "/api/v1/messages", &list)
	out := make([]Received, 0, len(list.Messages))
	for _, s := range list.Messages {
		var full struct{ Text, HTML string }
		m.get(t, "/api/v1/message/"+s.ID, &full)
		r := Received{ID: s.ID, From: s.From.Address, Subject: s.Subject, Text: full.Text, HTML: full.HTML}
		if len(s.To) > 0 {
			r.To = s.To[0].Address
		}
		out = append(out, r)
	}
	return out
}

// WaitFor polls until n messages arrived (jobs send asynchronously) and returns them.
func (m *Mailpit) WaitFor(t testing.TB, n int) []Received {
	t.Helper()
	var got []Received
	require.Eventually(t, func() bool {
		got = m.Messages(t)
		return len(got) >= n
	}, 20*time.Second, 100*time.Millisecond, "waiting for %d emails", n)
	return got
}

func (m *Mailpit) get(t testing.TB, path string, v any) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, m.api+path, nil)
	require.NoError(t, err)
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.NoError(t, json.NewDecoder(res.Body).Decode(v))
}
