package mail_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/webchat/adapters/mail"
	"github.com/Olmedo1996/omni/internal/modules/webchat/app"
)

func TestRender(t *testing.T) {
	m := mail.Render(app.NoticeEmail{To: "ana@example.com", Locale: "es", InboxName: "Tienda", AgentName: "Lucía\nRuiz", Link: "https://shop.example.com/p"})
	require.Equal(t, "Tienes una respuesta de Lucía Ruiz", m.Subject)
	require.Contains(t, m.Text, "https://shop.example.com/p")
	require.NoError(t, m.Validate())

	m = mail.Render(app.NoticeEmail{To: "ana@example.com", Locale: "en", InboxName: "Shop"})
	require.Equal(t, "You have a reply from Shop", m.Subject)
	require.NotContains(t, m.Text, "Open the chat")
}
