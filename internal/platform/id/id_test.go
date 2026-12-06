package id_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/id"
)

func TestNewV7(t *testing.T) {
	a, err := id.NewV7()
	require.NoError(t, err)
	b, err := id.NewV7()
	require.NoError(t, err)
	require.Equal(t, 7, int(a.Version()))
	require.NotEqual(t, a, b)
	require.Less(t, a.String(), b.String(), "UUIDv7 sorts by creation time")
}
