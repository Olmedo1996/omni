package whatsapp_test

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp/whatsapptest"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

func healthSetup(t *testing.T) (*whatsapptest.Meta, whatsapp.Provider) {
	t.Helper()
	fake := whatsapptest.New([]string{token}, whatsapptest.Number{PhoneNumberID: phoneID, BusinessAccountID: wabaID,
		DisplayPhoneNumber: "+1 555 0100", VerifiedName: "Omni"})
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	return fake, whatsapp.Provider{Graph: whatsapp.NewClient(srv.URL, fakeVers)}
}

func TestCheckHealth_MapsTheNumbersStateAndQuality(t *testing.T) {
	fake, p := healthSetup(t)
	ctx := context.Background()

	r, err := p.CheckHealth(ctx, account(), "")
	require.NoError(t, err)
	require.False(t, r.Restricted)
	require.False(t, r.QualityLow)
	require.False(t, r.WebhookMoved)
	require.Nil(t, r.TokenExpiresAt)
	require.Equal(t, map[string]string{whatsapp.DetailStatus: "CONNECTED", whatsapp.DetailQuality: "GREEN",
		whatsapp.DetailNameStatus: "APPROVED", whatsapp.DetailMessagingLimit: "TIER_1K"}, r.Details)

	for _, c := range []struct {
		health     whatsapptest.NumberHealth
		restricted bool
		low        bool
	}{
		{whatsapptest.NumberHealth{Quality: "YELLOW"}, false, true},
		{whatsapptest.NumberHealth{Quality: "RED"}, false, true},
		{whatsapptest.NumberHealth{Status: "FLAGGED"}, false, true},
		{whatsapptest.NumberHealth{Status: "RESTRICTED"}, true, false},
		{whatsapptest.NumberHealth{Status: "BANNED", Quality: "RED"}, true, true},
		{whatsapptest.NumberHealth{Status: "DISCONNECTED"}, true, false},
	} {
		fake.SetHealth(phoneID, c.health)
		r, err := p.CheckHealth(ctx, account(), "")
		require.NoError(t, err)
		require.Equal(t, c.restricted, r.Restricted, c.health)
		require.Equal(t, c.low, r.QualityLow, c.health)
	}
}

func TestCheckHealth_TokenExpiryAndRevocation(t *testing.T) {
	fake, p := healthSetup(t)
	ctx := context.Background()
	exp := time.Now().Add(72 * time.Hour).Truncate(time.Second).UTC()
	fake.SetTokenExpiry(token, exp)
	r, err := p.CheckHealth(ctx, account(), "")
	require.NoError(t, err)
	require.NotNil(t, r.TokenExpiresAt)
	require.True(t, r.TokenExpiresAt.Equal(exp))

	fake.AcceptToken(token, false)
	_, err = p.CheckHealth(ctx, account(), "")
	require.ErrorIs(t, err, integrations.ErrRejected)

	down := whatsapp.Provider{Graph: whatsapp.NewClient("http://127.0.0.1:1", fakeVers)}
	_, err = down.CheckHealth(ctx, account(), "")
	require.ErrorIs(t, err, integrations.ErrUnavailable)
}
