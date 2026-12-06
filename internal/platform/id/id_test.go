package id_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/id"
)

func TestNewReturnsIncreasingV7(t *testing.T) {
	a := id.New()
	b := id.New()
	require.Equal(t, 7, int(a.Version()))
	require.NotEqual(t, a, b)
	require.Less(t, a.String(), b.String(), "UUIDv7 sorts by creation time")
}

func TestParse(t *testing.T) {
	want := id.New()
	got, err := id.Parse(want.String())
	require.NoError(t, err)
	require.Equal(t, want, got)

	for _, bad := range []string{"", "nope", "0190c8a2-xxxx-7000-8000-000000000000", want.String() + "0"} {
		_, err := id.Parse(bad)
		require.Error(t, err, "input %q", bad)
	}
}

func TestRandomGenerator(t *testing.T) {
	var g id.Generator = id.Random{}
	require.Equal(t, 7, int(g.New().Version()))
}

func TestFixedGenerator(t *testing.T) {
	a, b := uuid.MustParse("0190c8a2-0000-7000-8000-000000000001"), uuid.MustParse("0190c8a2-0000-7000-8000-000000000002")
	g := id.Fixed(a, b)
	require.Equal(t, a, g.New())
	require.Equal(t, b, g.New())
	require.Equal(t, b, g.New(), "repeats the last id when exhausted")
}
