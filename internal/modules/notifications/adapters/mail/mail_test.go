package mail_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/notifications/adapters/mail"
	"github.com/Olmedo1996/omni/internal/modules/notifications/app"
	"github.com/Olmedo1996/omni/internal/modules/notifications/domain"
)

func TestRender(t *testing.T) {
	e := app.Email{
		To: "lucia@example.com", TenantName: "Acme", InboxName: "Ventas", ContactName: "Ana\nPérez",
		Reason: domain.ReasonNewMessage, Count: 3, ConversationNumber: 42, Link: "https://omni.example.com/c/1",
	}
	m := mail.Render("es", e)
	assert.Equal(t, "La conversación #42 · Ana Pérez tiene 3 mensajes nuevos", m.Subject)
	assert.Contains(t, m.Text, "https://omni.example.com/c/1")
	assert.Contains(t, m.Text, "Ventas (Acme)")
	require.NoError(t, m.Validate())

	e.Reason, e.ContactName = domain.ReasonAssigned, ""
	m = mail.Render("en", e)
	assert.Equal(t, "Conversation #42 was assigned to you", m.Subject)
	assert.Contains(t, m.Text, "Settings > Notifications")
}
