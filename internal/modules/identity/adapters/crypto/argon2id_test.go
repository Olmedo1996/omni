package crypto_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/crypto"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

func TestHasher_HashAndVerify(t *testing.T) {
	h := crypto.NewHasher(2, time.Second)
	ctx := context.Background()
	phc, err := h.Hash(ctx, "correct horse battery")
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(phc, "$argon2id$v=19$m=19456,t=2,p=1$"), phc)

	again, err := h.Hash(ctx, "correct horse battery")
	require.NoError(t, err)
	require.NotEqual(t, phc, again, "random salt")

	ok, rehash, err := h.Verify(ctx, "correct horse battery", phc)
	require.NoError(t, err)
	require.True(t, ok)
	require.False(t, rehash)

	ok, _, err = h.Verify(ctx, "wrong horse battery", phc)
	require.NoError(t, err)
	require.False(t, ok)
}

func TestHasher_NeedsRehashOnOldParameters(t *testing.T) {
	h := crypto.NewHasher(1, time.Second)
	old := crypto.HashWith("correct horse battery", crypto.Params{Memory: 8 * 1024, Time: 1, Threads: 1})
	ok, rehash, err := h.Verify(context.Background(), "correct horse battery", old)
	require.NoError(t, err)
	require.True(t, ok)
	require.True(t, rehash)
}

func TestHasher_RejectsMalformedHashes(t *testing.T) {
	h := crypto.NewHasher(1, time.Second)
	for _, bad := range []string{"", "plain", "$argon2i$v=19$m=19456,t=2,p=1$c2FsdA$aGFzaA", "$argon2id$v=19$m=x,t=2,p=1$c2FsdA$aGFzaA", "$argon2id$v=19$m=4294967295,t=2,p=1$c2FsdA$aGFzaA"} {
		_, _, err := h.Verify(context.Background(), "x", bad)
		require.Error(t, err, bad)
	}
}

// Spec 0003 §5: at most AUTH_HASH_CONCURRENCY hashes at once; a caller waits up to the
// maximum and then gets ErrBusy (503).
func TestHasher_SemaphoreBoundsConcurrency(t *testing.T) {
	h := crypto.NewHasher(1, 50*time.Millisecond)
	release := h.Hold() // a hash in progress
	_, err := h.Hash(context.Background(), "correct horse battery")
	require.ErrorIs(t, err, domain.ErrBusy)
	release()

	_, err = h.Hash(context.Background(), "correct horse battery")
	require.NoError(t, err)
}

func TestHasher_ContextCancelWhileWaiting(t *testing.T) {
	h := crypto.NewHasher(1, time.Minute)
	release := h.Hold()
	defer release()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := h.Hash(ctx, "correct horse battery")
	require.ErrorIs(t, err, context.Canceled)
}

func TestHasher_ConcurrentCallersAllFinish(t *testing.T) {
	h := crypto.NewHasher(2, 10*time.Second)
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			_, err := h.Hash(context.Background(), "correct horse battery")
			require.NoError(t, err)
		})
	}
	wg.Wait()
}

func TestTokens(t *testing.T) {
	tok, hash, err := crypto.NewToken()
	require.NoError(t, err)
	require.Regexp(t, `^[A-Za-z0-9_-]{43}$`, tok, "32 bytes in base64url")
	require.Len(t, hash, 32)
	require.Equal(t, hash, crypto.HashToken(tok))
	other, _, err := crypto.NewToken()
	require.NoError(t, err)
	require.NotEqual(t, tok, other)
}
