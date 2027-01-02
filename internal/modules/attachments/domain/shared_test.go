package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/attachments/domain"
)

func TestSharedToken(t *testing.T) {
	key := domain.SharedKey([]byte("server secret"))
	tenant, id := uuid.New(), uuid.New()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	tok := domain.SharedToken(key, tenant, id, now.Add(domain.SharedFor))

	gotT, gotID, err := domain.ParseShared(key, tok, now.Add(time.Minute))
	require.NoError(t, err)
	assert.Equal(t, tenant, gotT)
	assert.Equal(t, id, gotID)

	_, _, err = domain.ParseShared(key, tok, now.Add(domain.SharedFor))
	assert.ErrorIs(t, err, domain.ErrNotFound, "expired")
	_, _, err = domain.ParseShared(domain.SharedKey([]byte("other")), tok, now)
	assert.ErrorIs(t, err, domain.ErrNotFound, "another key")
	other := domain.SharedToken(key, tenant, uuid.New(), now.Add(time.Hour))
	forged := tok[:len(tok)-43] + other[len(other)-43:]
	_, _, err = domain.ParseShared(key, forged, now)
	assert.ErrorIs(t, err, domain.ErrNotFound, "a signature of another file")
	for _, bad := range []string{"", ".", "abc", tok + "x", "a.b"} {
		_, _, err = domain.ParseShared(key, bad, now)
		assert.ErrorIs(t, err, domain.ErrNotFound, bad)
	}
	assert.NotEqual(t, key, domain.SharedKey([]byte("server secret2")))
}
