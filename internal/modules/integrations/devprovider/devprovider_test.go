package devprovider_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/modules/integrations/devprovider"
)

func TestKeyAndFields(t *testing.T) {
	p := devprovider.New()
	require.Equal(t, "dev_fake", p.Key())
	require.Equal(t, []integrations.Field{
		{Key: "account", Kind: integrations.KindConfig, Required: true},
		{Key: "token", Kind: integrations.KindSecret, Required: true},
	}, p.Fields())
}

func TestNormalize(t *testing.T) {
	p := devprovider.New()
	got, err := p.Normalize(map[string]string{"account": "  Demo-1 "}, map[string]string{"token": "t"})
	require.NoError(t, err)
	require.Equal(t, "demo-1", got.ExternalID, "trimmed and lower case")
	require.Equal(t, map[string]string{"account": "demo-1"}, got.Config)
	require.Equal(t, map[string]string{"token": "t"}, got.Credentials)

	for _, bad := range []string{"", "has space", "-lead", "a/b", "x@y"} {
		_, err := p.Normalize(map[string]string{"account": bad}, map[string]string{"token": "t"})
		require.Error(t, err, bad)
	}
}

func TestVerify(t *testing.T) {
	p := devprovider.New()
	ctx := context.Background()
	acct := func(token string) integrations.Account {
		return integrations.Account{ExternalID: "demo", Credentials: map[string]string{"token": token}}
	}
	require.NoError(t, p.Verify(ctx, acct("anything")))
	require.ErrorIs(t, p.Verify(ctx, acct("invalid")), integrations.ErrRejected)
	require.ErrorIs(t, p.Verify(ctx, acct("down")), integrations.ErrUnavailable)

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	require.Error(t, p.Verify(cancelled, acct("anything")), "honours the context")
}

func TestRegister(t *testing.T) {
	m := integrations.New(integrations.Deps{})
	require.NoError(t, devprovider.Register(m))
	infos := m.Providers()
	require.Len(t, infos, 1)
	require.Equal(t, "dev_fake", infos[0].Key)
	m.Freeze()
}
