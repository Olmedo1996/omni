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

// Spec 0023: the health alert email names the inbox, explains each reason in words and
// keeps the subject on one line even when the inbox name has line breaks.
func TestRenderHealthAlert(t *testing.T) {
	e := app.HealthAlertEmail{
		To: "admin@example.com", TenantName: "Acme", InboxName: "Ventas\nWhatsApp", Kind: app.HealthAlertProblem,
		Reasons: []string{"credentials_invalid", "unknown_code"}, Link: "https://app.example.com/settings/inboxes/x?tab=health",
	}
	msg, err := mail.RenderHealthAlert("es", e)
	require.NoError(t, err)
	require.Equal(t, "La bandeja Ventas WhatsApp tiene un problema de conexión", msg.Subject)
	require.Contains(t, msg.Text, "El proveedor rechazó las credenciales.")
	require.NotContains(t, msg.Text, "unknown_code")
	require.Contains(t, msg.HTML, "https://app.example.com/settings/inboxes/x?tab=health")

	e.Kind = app.HealthAlertRecovered
	msg, err = mail.RenderHealthAlert("en", e)
	require.NoError(t, err)
	require.Equal(t, "The inbox Ventas WhatsApp is working again", msg.Subject)

	e.Kind, e.InboxName, e.Link = app.HealthAlertWebhookPaused, "CRM", "https://app.example.com/settings/integrations?tab=webhooks"
	msg, err = mail.RenderHealthAlert("es", e)
	require.NoError(t, err)
	require.Equal(t, "El webhook CRM se pausó", msg.Subject)
	require.Contains(t, msg.Text, "fallaron durante tres días seguidos")
	require.Contains(t, msg.HTML, "settings/integrations?tab=webhooks")
	msg, err = mail.RenderHealthAlert("en", e)
	require.NoError(t, err)
	require.Equal(t, "The webhook CRM was paused", msg.Subject)

	e.Kind = "other"
	_, err = mail.RenderHealthAlert("en", e)
	require.Error(t, err)
}
