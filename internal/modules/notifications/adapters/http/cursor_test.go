package http

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/notifications/app"
)

func TestCursorRoundTrip(t *testing.T) {
	c := &app.Cursor{At: time.Date(2026, 12, 19, 3, 4, 5, 123456000, time.UTC), ID: uuid.New()}
	s := encodeCursor(c)
	require.NotNil(t, s)
	back, err := decodeCursor(*s)
	require.NoError(t, err)
	assert.Equal(t, c, back)
	assert.Nil(t, encodeCursor(nil))
	for _, bad := range []string{"!!", "bm8tZG90", "MTIzLm5vdC1hLXV1aWQ"} {
		_, err := decodeCursor(bad)
		assert.Error(t, err, bad)
	}
}
