package mail_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/adapters/mail"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/app"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
)

func TestRender_Invitation(t *testing.T) {
	e := app.InvitationEmail{
		To: "zoe@example.com", TenantName: "Acme <b>\nS.L.", InviterName: "Ana", Role: domain.RoleSupervisor,
		Link: "https://app.example.com/invite?token=abc", ExpiresAt: time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC),
	}
	es, err := mail.Render("es", e)
	require.NoError(t, err)
	require.Equal(t, "zoe@example.com", es.To)
	require.Equal(t, "Ana te invita a Acme <b> S.L. en omni", es.Subject, "one line")
	require.Contains(t, es.Text, "como supervisor/a")
	require.Contains(t, es.Text, "https://app.example.com/invite?token=abc")
	require.Contains(t, es.Text, "2026-12-14 10:00 UTC")
	require.Contains(t, es.HTML, "Acme &lt;b&gt; S.L.", "names are escaped in HTML")
	require.NotContains(t, es.HTML, "<b>")

	en, err := mail.Render("fr", e)
	require.NoError(t, err)
	require.Contains(t, en.Subject, "te invita", "unknown locale → es")
	en, err = mail.Render("en", app.InvitationEmail{To: "zoe@example.com", TenantName: "Acme", Role: domain.RoleAgent, Link: "x"})
	require.NoError(t, err)
	require.Equal(t, "Someone invited you to Acme on omni", en.Subject)
	require.Contains(t, en.Text, "as agent")
}
