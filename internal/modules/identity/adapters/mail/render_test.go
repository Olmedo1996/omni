package mail_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	identitymail "github.com/Olmedo1996/omni/internal/modules/identity/adapters/mail"
	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

func TestRender(t *testing.T) {
	ana := domain.User{Email: "ana@example.com", DisplayName: `Win a prize at evil.example`}
	link := "https://app.example.com/verify-email?token=abc"
	for _, kind := range []app.EmailKind{app.EmailVerification, app.EmailAccountExists, app.EmailPasswordReset, app.EmailFinishSignup,
		app.EmailMFAEnabled, app.EmailMFADisabled, app.EmailMFAReset, app.EmailMFABackupCodeUsed,
		app.EmailPasskeyAdded, app.EmailPasskeyRejected} {
		for _, locale := range []string{"es", "en", "fr"} {
			m, err := identitymail.Render(kind, locale, ana, link)
			require.NoError(t, err)
			require.NoError(t, m.Validate())
			require.Equal(t, "ana@example.com", m.To)
			require.Contains(t, m.Text, link)
			require.Contains(t, m.HTML, `href="https://app.example.com/verify-email?token=abc"`)
			require.NotContains(t, m.Text+m.HTML, "evil.example", "no text chosen by whoever signed up")
		}
	}
	es, _ := identitymail.Render(app.EmailVerification, "es", ana, link)
	en, _ := identitymail.Render(app.EmailVerification, "en", ana, link)
	fr, _ := identitymail.Render(app.EmailVerification, "fr", ana, link)
	require.Equal(t, "Confirma tu email en omni", es.Subject)
	require.Equal(t, "Confirm your email for omni", en.Subject)
	require.Equal(t, es.Subject, fr.Subject, "unknown locales fall back to es")
}
