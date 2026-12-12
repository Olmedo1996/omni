package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
)

func TestCursor_RoundTrip(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	tenant := uuid.New()
	c := domain.Cursor{
		Sort:       domain.SortName,
		NameIsNull: true,
		Key:        "ana garcía",
		CreatedAt:  time.Date(2026, 12, 12, 10, 0, 0, 123456000, time.UTC),
		ID:         uuid.New(),
	}
	s := domain.EncodeCursor(secret, tenant, c)

	got, err := domain.DecodeCursor(secret, tenant, domain.SortName, s)
	require.NoError(t, err)
	require.Equal(t, c.NameIsNull, got.NameIsNull)
	require.Equal(t, c.Key, got.Key)
	require.Equal(t, c.ID, got.ID)
	require.True(t, c.CreatedAt.Equal(got.CreatedAt))
}

func TestCursor_Rejected(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	tenant := uuid.New()
	s := domain.EncodeCursor(secret, tenant, domain.Cursor{Sort: domain.SortName, Key: "a", ID: uuid.New()})
	payload, sig, _ := strings.Cut(s, ".")

	tests := []struct {
		name   string
		cursor string
		secret []byte
		tenant uuid.UUID
		sort   string
	}{
		{"another company", s, secret, uuid.New(), domain.SortName},
		{"another order", s, secret, tenant, domain.SortRecent},
		{"another secret", s, []byte("ffffffffffffffffffffffffffffffff"), tenant, domain.SortName},
		{"tampered payload", payload + "A." + sig, secret, tenant, domain.SortName},
		{"tampered signature", payload + "." + sig + "A", secret, tenant, domain.SortName},
		{"no signature", payload, secret, tenant, domain.SortName},
		{"empty", "", secret, tenant, domain.SortName},
		{"garbage", "%%%.%%%", secret, tenant, domain.SortName},
		{"too long", strings.Repeat("a", 5000), secret, tenant, domain.SortName},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := domain.DecodeCursor(tt.secret, tt.tenant, tt.sort, tt.cursor)
			require.ErrorIs(t, err, domain.ErrInvalidCursor)
		})
	}
}
