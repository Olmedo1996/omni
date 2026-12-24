package domain

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSignCountOK(t *testing.T) {
	require.True(t, SignCountOK(0, 0), "synced passkeys never count")
	require.True(t, SignCountOK(0, 1))
	require.True(t, SignCountOK(4, 5))
	require.False(t, SignCountOK(5, 5), "the same signature twice")
	require.False(t, SignCountOK(5, 4), "the counter went back")
	require.False(t, SignCountOK(5, 0), "a counting authenticator stopped counting")
}

func TestPasskeyName(t *testing.T) {
	n, err := PasskeyName("  ")
	require.NoError(t, err)
	require.Equal(t, DefaultPasskeyName, n)
	n, err = PasskeyName(" Llave del trabajo ")
	require.NoError(t, err)
	require.Equal(t, "Llave del trabajo", n)
	_, err = PasskeyName(strings.Repeat("á", MaxPasskeyNameLen+1))
	require.Error(t, err)
}
