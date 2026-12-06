// Package crypto implements the identity crypto ports: Argon2id password hashes and
// random one-time tokens.
package crypto

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
	"golang.org/x/crypto/argon2"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// Params are the Argon2id cost parameters.
type Params struct {
	Memory  uint32 // KiB
	Time    uint32 // iterations
	Threads uint8
}

// DefaultParams are the OWASP minimum for Argon2id: 19 MiB, 2 iterations, 1 thread.
var DefaultParams = Params{Memory: 19 * 1024, Time: 2, Threads: 1}

const (
	saltLen = 16
	keyLen  = 32
	// maxMemory refuses stored hashes that would make one verification take more than
	// 256 MiB (a corrupted or hostile row must not exhaust memory).
	maxMemory = 256 * 1024
)

var errMalformed = errors.New("crypto: malformed password hash")

// Hasher computes and verifies Argon2id hashes in PHC format
// ($argon2id$v=19$m=…,t=…,p=…$salt$hash). Each one uses Params.Memory of RAM, so a
// semaphore caps how many run at once in the process; a caller waits at most maxWait
// for a slot and then gets domain.ErrBusy.
type Hasher struct {
	params  Params
	slots   chan struct{}
	maxWait time.Duration
	wait    metric.Float64Histogram
}

// NewHasher returns a hasher with DefaultParams allowing concurrency hashes at once.
func NewHasher(concurrency int, maxWait time.Duration) *Hasher {
	wait, _ := otel.Meter("github.com/Olmedo1996/omni/internal/modules/identity").Float64Histogram(
		"omni.auth.hash.wait", metric.WithUnit("s"),
		metric.WithDescription("Time waited for a free Argon2id slot."))
	return &Hasher{params: DefaultParams, slots: make(chan struct{}, concurrency), maxWait: maxWait, wait: wait}
}

// acquire waits for a slot. A semaphore is a channel with capacity N: sending takes a
// slot (blocks when N are taken), receiving gives it back.
func (h *Hasher) acquire(ctx context.Context) (func(), error) {
	start := time.Now()
	timer := time.NewTimer(h.maxWait)
	defer timer.Stop()
	defer func() { h.wait.Record(ctx, time.Since(start).Seconds()) }()
	select {
	case h.slots <- struct{}{}:
		return func() { <-h.slots }, nil
	case <-timer.C:
		return nil, domain.ErrBusy
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Hold takes a slot until the returned function is called (tests).
func (h *Hasher) Hold() func() {
	h.slots <- struct{}{}
	return func() { <-h.slots }
}

// Hash returns the PHC string of password with a random salt.
func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	release, err := h.acquire(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	return HashWith(password, h.params), nil
}

// Verify reports whether password matches phc, and whether phc was made with other
// parameters than the current ones (rehash it after a successful login).
func (h *Hasher) Verify(ctx context.Context, password, phc string) (ok, needsRehash bool, err error) {
	p, salt, key, err := decode(phc)
	if err != nil {
		return false, false, err
	}
	release, err := h.acquire(ctx)
	if err != nil {
		return false, false, err
	}
	defer release()
	got := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, keyLen)
	ok = subtle.ConstantTimeCompare(got, key) == 1
	return ok, ok && p != h.params, nil
}

// HashWith hashes with explicit parameters (tests and the dummy hash).
func HashWith(password string, p Params) string {
	salt := make([]byte, saltLen)
	_, _ = rand.Read(salt) // never fails since Go 1.24
	key := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, keyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.Memory, p.Time, p.Threads,
		b64.EncodeToString(salt), b64.EncodeToString(key))
}

func decode(phc string) (Params, []byte, []byte, error) {
	parts := strings.Split(phc, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return Params{}, nil, nil, errMalformed
	}
	var p Params
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.Memory, &p.Time, &p.Threads); err != nil {
		return Params{}, nil, nil, errMalformed
	}
	if p.Memory == 0 || p.Memory > maxMemory || p.Time == 0 || p.Time > 16 || p.Threads == 0 {
		return Params{}, nil, nil, errMalformed
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 {
		return Params{}, nil, nil, errMalformed
	}
	key, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(key) != keyLen {
		return Params{}, nil, nil, errMalformed
	}
	return p, salt, key, nil
}
