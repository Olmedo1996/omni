//go:build integration

package identity_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/crypto"
	identityjobs "github.com/Olmedo1996/omni/internal/modules/identity/adapters/jobs"
	identitymail "github.com/Olmedo1996/omni/internal/modules/identity/adapters/mail"
	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/qr"
	identitywebauthn "github.com/Olmedo1996/omni/internal/modules/identity/adapters/webauthn"
	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/mail/mailtest"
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
	mail    *mailtest.Sender
	jobs    *jobs.Client
}

func newEnv(t *testing.T, mutate ...func(*app.Deps)) *env {
	t.Helper()
	d := testdb.NewMigrated(t)
	e := &env{t: t, db: d, clock: &movingClock{now: t0}, limiter: &limiter{}, logs: &bytes.Buffer{}, hasher: crypto.NewHasher(4, 5*time.Second), mail: mailtest.NewSender()}
	logger := slog.New(slog.NewJSONHandler(e.logs, nil))
	client, err := jobs.New(d.AppPool, jobs.Config{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	require.NoError(t, err)
	e.jobs = client
	e.deps = app.Deps{
		Tx:    tx.NewRunner(d.AppPool, slog.New(slog.NewTextHandler(io.Discard, nil))),
		Users: postgres.Users{}, Identities: postgres.Identities{}, Sessions: postgres.Sessions{}, Tokens: postgres.Tokens{},
		Hasher: e.hasher, Limiter: e.limiter, Random: randomTokens{}, Clock: e.clock, IDs: id.Random{}, Logger: logger,
		Enqueuer: identityjobs.Enqueuer{Jobs: client}, Mailer: identitymail.Mailer{Sender: e.mail},
		DummyHash: sync.OnceValue(func() string { return crypto.HashWith("dummy-password", crypto.DefaultParams) }), SignupEnabled: true,
		PublicURL: "https://app.example.com", DevUserPassword: "omni-dev-password", LogKey: []byte("log-key"),
		MFA: postgres.MFA{}, Keyring: testKeyring(t), QR: qr.SVG,
		Passkeys: postgres.Passkeys{}, WebAuthn: testCeremonies(t),
	}
	for _, m := range mutate {
		m(&e.deps)
	}
	e.svc = app.NewService(e.deps)
	return e
}

// dashboard is the address the passkeys of the tests are bound to.
const dashboard = "https://app.example.com"

func testCeremonies(t *testing.T) app.WebAuthn {
	t.Helper()
	c, err := identitywebauthn.New(&url.URL{Scheme: "https", Host: "app.example.com"})
	require.NoError(t, err)
	return c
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

// jobsOf lists the pending jobs of kind as (user_id, locale).
func (e *env) jobsOf(kind string) [][2]string {
	e.t.Helper()
	rows, err := e.db.Pool.Query(context.Background(),
		`SELECT args->>'user_id', args->>'locale' FROM river_job WHERE kind = $1 AND state IN ('available','scheduled','retryable') ORDER BY id`, kind)
	require.NoError(e.t, err)
	defer rows.Close()
	var out [][2]string
	for rows.Next() {
		var u, l string
		require.NoError(e.t, rows.Scan(&u, &l))
		out = append(out, [2]string{u, l})
	}
	require.NoError(e.t, rows.Err())
	return out
}

// tokenFrom extracts the token of the link in an email.
func tokenFrom(t *testing.T, text, path string) string {
	t.Helper()
	i := strings.Index(text, path+"?token=")
	require.GreaterOrEqual(t, i, 0, "no %s link in %q", path, text)
	rest := text[i+len(path+"?token="):]
	if j := strings.IndexAny(rest, " \n\""); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

func (e *env) userByEmail(email string) (domain.User, error) {
	var u domain.User
	err := e.deps.Tx.WithoutTenant(context.Background(), "test", func(ctx context.Context) error {
		var err error
		u, err = e.deps.Users.GetByEmail(ctx, email)
		return err
	})
	return u, err
}

// testKeyring seals the two-step secrets with a fixed test key.
func testKeyring(t *testing.T) *credcrypt.Keyring {
	t.Helper()
	k, err := credcrypt.NewKeyring("1:" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	require.NoError(t, err)
	return k
}

// credcryptWithTwoKeys has the test key as 1 and a new current key 2.
func credcryptWithTwoKeys() (*credcrypt.Keyring, error) {
	return credcrypt.NewKeyring("2:" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32)) +
		",1:" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
}
