package domain

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRedactText(t *testing.T) {
	out, changed, err := RedactText("mi clave es Hola 123", []TextRange{{Start: 12, End: 20}}, false)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "mi clave es **** ***", out)

	out, changed, err = RedactText("¿Dónde? 4509", []TextRange{{Start: 8, End: 12}, {Start: 9, End: 10}}, false)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "¿Dónde? ****", out, "characters, not bytes; overlaps are fine")

	out, changed, err = RedactText("todo", nil, true)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, RedactedText, out)

	_, changed, err = RedactText(RedactedText, nil, true)
	require.NoError(t, err)
	require.False(t, changed, "hiding twice changes nothing")

	_, changed, err = RedactText("****", []TextRange{{Start: 0, End: 4}}, false)
	require.NoError(t, err)
	require.False(t, changed)

	for _, r := range []TextRange{{Start: -1, End: 2}, {Start: 2, End: 2}, {Start: 0, End: 5}} {
		_, _, err = RedactText("hola", []TextRange{r}, false)
		require.ErrorIs(t, err, ErrInvalidRange, "%+v", r)
	}
}
