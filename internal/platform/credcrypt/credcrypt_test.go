package credcrypt_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
)

func key(b byte) string { return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, 32)) }

func ring(t *testing.T, spec string) *credcrypt.Keyring {
	t.Helper()
	k, err := credcrypt.NewKeyring(spec)
	require.NoError(t, err)
	return k
}

var (
	tenant = uuid.MustParse("11111111-1111-7111-8111-111111111111")
	row    = uuid.MustParse("22222222-2222-7222-8222-222222222222")
)

func TestSealOpen_RoundTrip(t *testing.T) {
	k := ring(t, "1:"+key(1))
	aad := credcrypt.AAD(tenant, row, "credentials")
	blob, id, err := k.Seal([]byte("super secret token"), aad)
	require.NoError(t, err)
	require.EqualValues(t, 1, id)
	require.EqualValues(t, 1, blob[0], "format version")
	require.NotContains(t, string(blob), "super secret")

	got, err := k.Open(blob, aad, id)
	require.NoError(t, err)
	require.Equal(t, "super secret token", string(got))
}

func TestSeal_UsesAFreshNonce(t *testing.T) {
	k := ring(t, "1:"+key(1))
	aad := credcrypt.AAD(tenant, row, "credentials")
	a, _, _ := k.Seal([]byte("x"), aad)
	b, _, _ := k.Seal([]byte("x"), aad)
	require.NotEqual(t, a, b)
}

func TestOpen_FailsClosed(t *testing.T) {
	k := ring(t, "1:"+key(1))
	aad := credcrypt.AAD(tenant, row, "credentials")
	blob, id, _ := k.Seal([]byte("secret-value"), aad)

	t.Run("another row", func(t *testing.T) {
		_, err := k.Open(blob, credcrypt.AAD(tenant, uuid.New(), "credentials"), id)
		require.ErrorIs(t, err, credcrypt.ErrDecrypt)
	})
	t.Run("another company", func(t *testing.T) {
		_, err := k.Open(blob, credcrypt.AAD(uuid.New(), row, "credentials"), id)
		require.ErrorIs(t, err, credcrypt.ErrDecrypt)
	})
	t.Run("another purpose", func(t *testing.T) {
		_, err := k.Open(blob, credcrypt.AAD(tenant, row, "webhook_token"), id)
		require.ErrorIs(t, err, credcrypt.ErrDecrypt)
	})
	t.Run("every flipped byte", func(t *testing.T) {
		for i := range blob {
			bad := bytes.Clone(blob)
			bad[i] ^= 0x01
			_, err := k.Open(bad, aad, id)
			require.ErrorIs(t, err, credcrypt.ErrDecrypt, "byte %d", i)
		}
	})
	t.Run("truncated and empty", func(t *testing.T) {
		for _, bad := range [][]byte{nil, {}, {1}, blob[:12], blob[:len(blob)-1]} {
			_, err := k.Open(bad, aad, id)
			require.ErrorIs(t, err, credcrypt.ErrDecrypt)
		}
	})
	t.Run("unknown key", func(t *testing.T) {
		_, err := k.Open(blob, aad, 9)
		require.ErrorIs(t, err, credcrypt.ErrUnknownKey)
	})
	t.Run("another key with the same id", func(t *testing.T) {
		_, err := ring(t, "1:"+key(2)).Open(blob, aad, id)
		require.ErrorIs(t, err, credcrypt.ErrDecrypt)
	})
}

func TestErrors_NeverContainThePlaintext(t *testing.T) {
	k := ring(t, "1:"+key(1))
	aad := credcrypt.AAD(tenant, row, "credentials")
	blob, id, _ := k.Seal([]byte("PLAINTEXT-MARK"), aad)
	blob[len(blob)-1] ^= 1
	_, err := k.Open(blob, aad, id)
	require.Error(t, err)
	require.NotContains(t, err.Error(), "PLAINTEXT-MARK")
	require.NotContains(t, err.Error(), key(1))
}

func TestKeyRotation(t *testing.T) {
	old := ring(t, "1:"+key(1))
	aad := credcrypt.AAD(tenant, row, "credentials")
	blob, oldID, _ := old.Seal([]byte("v"), aad)

	// The first key encrypts, every key decrypts.
	rotated := ring(t, "2:"+key(2)+",1:"+key(1))
	require.EqualValues(t, 2, rotated.CurrentID())
	got, err := rotated.Open(blob, aad, oldID)
	require.NoError(t, err)
	require.Equal(t, "v", string(got))
	_, newID, _ := rotated.Seal([]byte("v"), aad)
	require.EqualValues(t, 2, newID)
}

func TestAAD_HasAFixedLayout(t *testing.T) {
	aad := credcrypt.AAD(tenant, row, "credentials")
	require.Len(t, aad, 32+len("credentials"))
	require.Equal(t, tenant[:], aad[:16])
	require.Equal(t, row[:], aad[16:32])
	require.Equal(t, "credentials", string(aad[32:]))
	// Fixed-length fields: moving a byte between fields changes the result.
	require.NotEqual(t, credcrypt.AAD(tenant, row, "ab"), credcrypt.AAD(tenant, row, "a"))
}

func TestNewKeyring_Validates(t *testing.T) {
	bad := map[string]string{
		"empty":          "",
		"no id":          key(1),
		"id zero":        "0:" + key(1),
		"id too big":     "32768:" + key(1),
		"id not number":  "a:" + key(1),
		"dup id":         "1:" + key(1) + ",1:" + key(2),
		"short key":      "1:" + base64.StdEncoding.EncodeToString([]byte("short")),
		"not base64":     "1:!!!!",
		"trailing comma": "1:" + key(1) + ",",
	}
	for name, spec := range bad {
		t.Run(name, func(t *testing.T) {
			_, err := credcrypt.NewKeyring(spec)
			require.Error(t, err)
			require.NotContains(t, err.Error(), key(1), "the error must not print keys")
			require.NotContains(t, err.Error(), key(2))
		})
	}
	// Whitespace around the pieces is tolerated (a value pasted into an env file).
	ring(t, " 1:"+key(1)+" , 2:"+key(2)+" ")
}

func TestKeyring_NeverPrintsItsKeys(t *testing.T) {
	k := ring(t, "1:"+key(7))
	for _, s := range []string{fmt.Sprint(k), fmt.Sprintf("%v", k), fmt.Sprintf("%+v", k), fmt.Sprintf("%#v", k), fmt.Sprintf("%s", k)} {
		require.NotContains(t, s, key(7))
		require.False(t, strings.Contains(s, "\a\a\a"), "raw key bytes")
	}
	var nilRing *credcrypt.Keyring
	require.NotPanics(t, func() { _ = fmt.Sprint(nilRing) })
	_, _, err := nilRing.Seal([]byte("x"), nil)
	require.Error(t, err)
	require.False(t, errors.Is(err, credcrypt.ErrDecrypt))
}
