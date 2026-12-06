//go:build integration

package identity_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/crypto"
	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

var t0 = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

// movingClock is a clock tests can advance.
type movingClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *movingClock) Now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *movingClock) Add(d time.Duration) { c.mu.Lock(); defer c.mu.Unlock(); c.now = c.now.Add(d) }

// limiter allows everything unless a policy is listed in reject.
type limiter struct {
	mu     sync.Mutex
	reject map[string]time.Duration
	seen   map[string][]string
}

func (l *limiter) Allow(_ context.Context, policy, value string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.seen == nil {
		l.seen = map[string][]string{}
	}
	l.seen[policy] = append(l.seen[policy], value)
	if d, ok := l.reject[policy]; ok {
		return false, d
	}
	return true, 0
}

type randomTokens struct{}

func (randomTokens) New() (string, []byte, error) { return crypto.NewToken() }
func (randomTokens) Hash(t string) []byte         { return crypto.HashToken(t) }

type env struct {
	t       *testing.T
	db      *testdb.DB
	svc     *app.Service
	deps    app.Deps
	clock   *movingClock
	limiter *limiter
	logs    *bytes.Buffer
	hasher  *crypto.Hasher
}

func newEnv(t *testing.T, mutate ...func(*app.Deps)) *env {
	t.Helper()
	d := testdb.NewMigrated(t)
	e := &env{t: t, db: d, clock: &movingClock{now: t0}, limiter: &limiter{}, logs: &bytes.Buffer{}, hasher: crypto.NewHasher(4, 5*time.Second)}
	logger := slog.New(slog.NewJSONHandler(e.logs, nil))
	e.deps = app.Deps{
		Tx:    tx.NewRunner(d.AppPool, slog.New(slog.NewTextHandler(io.Discard, nil))),
		Users: postgres.Users{}, Identities: postgres.Identities{}, Sessions: postgres.Sessions{}, Tokens: postgres.Tokens{},
		Hasher: e.hasher, Limiter: e.limiter, Random: randomTokens{}, Clock: e.clock, IDs: id.Random{}, Logger: logger,
		DummyHash: crypto.HashWith("dummy-password", crypto.DefaultParams), SignupEnabled: true,
		PublicURL: "https://app.example.com", DevUserPassword: "omni-dev-password", LogKey: []byte("log-key"),
	}
	for _, m := range mutate {
		m(&e.deps)
	}
	e.svc = app.NewService(e.deps)
	return e
}

// user creates a user with a local identity directly in the database.
func (e *env) user(email, password string, verified bool) domain.User {
	e.t.Helper()
	return e.userWithHash(email, crypto.HashWith(password, crypto.DefaultParams), verified)
}

func (e *env) userWithHash(email, hash string, verified bool) domain.User {
	e.t.Helper()
	u := domain.User{ID: id.New(), Email: email, DisplayName: "Ana", Locale: "es", TimeZone: "UTC"}
	err := e.deps.Tx.WithoutTenant(context.Background(), "test", func(ctx context.Context) error {
		got, _, err := e.deps.Users.InsertIfAbsent(ctx, u, t0)
		if err != nil {
			return err
		}
		u = got
		if verified {
			if err := e.deps.Users.MarkEmailVerified(ctx, u.ID, t0); err != nil {
				return err
			}
			u.EmailVerified = true
		}
		return e.deps.Identities.InsertLocal(ctx, id.New(), u.ID, hash, t0)
	})
	require.NoError(e.t, err)
	return u
}

func (e *env) count(query string, args ...any) int {
	e.t.Helper()
	var n int
	require.NoError(e.t, e.db.Pool.QueryRow(context.Background(), query, args...).Scan(&n))
	return n
}

func (e *env) activeSessions(userID uuid.UUID) int {
	return e.count(`SELECT count(*) FROM sessions WHERE user_id = $1 AND revoked_at IS NULL`, userID)
}
