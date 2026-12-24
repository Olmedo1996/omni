package app_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/integrations/app"
	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	"github.com/Olmedo1996/omni/internal/platform/id"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

var t0 = time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

type fixedClock struct{}

func (fixedClock) Now() time.Time { return t0 }

type txKey struct{}

// fakeTx runs fn directly and marks the context, so a fake provider can tell whether it
// was called inside a transaction.
type fakeTx struct{ opened int }

func (f *fakeTx) WithTenant(ctx context.Context, fn func(context.Context) error) error {
	f.opened++
	return fn(context.WithValue(ctx, txKey{}, true))
}

func (f *fakeTx) WithoutTenant(ctx context.Context, _ string, fn func(context.Context) error) error {
	f.opened++
	return fn(context.WithValue(ctx, txKey{}, true))
}

// row is a stored connection as the fake repository keeps it.
type row struct {
	app.NewConnection
	status       domain.Status
	disconnected bool
	invalid      bool
	version      int32
	webhook      domain.WebhookRegistration
}

// fakeRepo is an in-memory repository. taken holds accounts of OTHER companies: the
// unique index sees them, the company's own reads do not.
type fakeRepo struct {
	mu    sync.Mutex
	rows  map[uuid.UUID]*row
	taken map[[2]string]bool
}

func newRepo() *fakeRepo {
	return &fakeRepo{rows: map[uuid.UUID]*row{}, taken: map[[2]string]bool{}}
}

func (r *fakeRepo) Insert(_ context.Context, c app.NewConnection) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.taken[[2]string{c.Provider, c.ExternalID}] {
		return false, nil
	}
	for _, x := range r.rows {
		if x.status == domain.StatusActive && x.Provider == c.Provider && x.ExternalID == c.ExternalID {
			return false, nil
		}
	}
	r.rows[c.ID] = &row{NewConnection: c, status: domain.StatusActive, version: 1}
	return true, nil
}

func (r *fakeRepo) Get(_ context.Context, tenant, id uuid.UUID) (domain.Connection, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	x, ok := r.rows[id]
	if !ok || x.TenantID != tenant {
		return domain.Connection{}, domain.ErrNotFound
	}
	return domain.Connection{ID: x.ID, TenantID: x.TenantID, Provider: x.Provider, ExternalID: x.ExternalID,
		Status: x.status, Config: x.Config, CredentialsSet: x.CredentialsEnc != nil, CreatedAt: x.Now,
		CredentialsState: x.state(), CredentialsVersion: x.version, Webhook: x.webhookState()}, nil
}

func (x *row) webhookState() domain.WebhookRegistration {
	if x.webhook.State == "" {
		return domain.WebhookRegistration{State: domain.WebhookPending}
	}
	return x.webhook
}

func (r *fakeRepo) SetWebhookState(_ context.Context, tenant, id uuid.UUID, version int32, w domain.WebhookRegistration, _ time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	x, ok := r.rows[id]
	if !ok || x.TenantID != tenant || x.status != domain.StatusActive || x.version != version {
		return false, nil
	}
	x.webhook = w
	return true, nil
}

func (x *row) state() domain.CredentialsState {
	if x.invalid {
		return domain.CredentialsInvalid
	}
	return domain.CredentialsOK
}

func (r *fakeRepo) Sealed(_ context.Context, tenant, id uuid.UUID) (app.Sealed, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	x, ok := r.rows[id]
	if !ok || x.TenantID != tenant || x.status != domain.StatusActive {
		return app.Sealed{}, domain.ErrNotFound
	}
	return app.Sealed{CredentialsEnc: x.CredentialsEnc, WebhookTokenEnc: x.WebhookTokenEnc, KeyID: x.KeyID, State: x.state(), Version: x.version}, nil
}

func (r *fakeRepo) LockSealed(ctx context.Context, tenant, id uuid.UUID) (app.Sealed, error) {
	return r.Sealed(ctx, tenant, id)
}

func (r *fakeRepo) RenewCredentials(_ context.Context, tenant, id uuid.UUID, version int32, enc []byte, keyID int16, _ time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	x, ok := r.rows[id]
	if !ok || x.TenantID != tenant || x.status != domain.StatusActive || x.version != version {
		return false, nil
	}
	x.CredentialsEnc, x.KeyID = enc, keyID
	return true, nil
}

func (r *fakeRepo) ActiveByAccount(_ context.Context, tenant uuid.UUID, provider, ext string) (uuid.UUID, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, x := range r.rows {
		if x.TenantID == tenant && x.status == domain.StatusActive && x.Provider == provider && x.ExternalID == ext {
			return x.ID, nil
		}
	}
	return uuid.Nil, domain.ErrNotFound
}

// fakeProvider is a provider that records how it was called.
type fakeProvider struct {
	verifyErr     error
	verifyCtxInTx bool
	verified      int
}

func (p *fakeProvider) Key() string { return "fake_one" }
func (p *fakeProvider) Fields() []domain.Field {
	return []domain.Field{
		{Key: "account", Kind: domain.KindConfig, Required: true},
		{Key: "token", Kind: domain.KindSecret, Required: true},
	}
}
func (p *fakeProvider) Normalize(cfg, cred map[string]string) (domain.Account, error) {
	return domain.Account{ExternalID: cfg["account"], Config: map[string]string{"account": cfg["account"]}, Credentials: map[string]string{"token": cred["token"]}}, nil
}
func (p *fakeProvider) Verify(ctx context.Context, _ domain.Account) error {
	p.verified++
	p.verifyCtxInTx = ctx.Value(txKey{}) != nil
	return p.verifyErr
}

type env struct {
	svc    *app.Service
	repo   *fakeRepo
	prov   *fakeProvider
	tx     *fakeTx
	keys   *credcrypt.Keyring
	logs   *bytes.Buffer
	tenant uuid.UUID
}

func newEnv(t *testing.T) env {
	t.Helper()
	prov := &fakeProvider{}
	return newEnvWith(t, prov, prov, nil)
}

// newEnvWith registers p (built on prov) and uses cache, which may be nil.
func newEnvWith(t *testing.T, p domain.Provider, prov *fakeProvider, cache app.Cache) env {
	t.Helper()
	k, err := credcrypt.NewKeyring("1:" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32)))
	require.NoError(t, err)
	reg := app.NewRegistry()
	require.NoError(t, reg.Register(p))
	logs := &bytes.Buffer{}
	e := env{repo: newRepo(), prov: prov, tx: &fakeTx{}, keys: k, logs: logs, tenant: id.New()}
	e.svc = app.NewService(app.Deps{
		Tx: e.tx, Repo: e.repo, Registry: reg, Keyring: k, Clock: fixedClock{}, IDs: id.Random{}, Random: rand.Reader,
		Logger:    slog.New(slog.NewTextHandler(io.MultiWriter(logs), &slog.HandlerOptions{Level: slog.LevelDebug})),
		PublicURL: "https://app.example.com", Cache: cache,
	})
	return e
}

func (e env) ctx() context.Context { return ptenancy.WithTenantID(context.Background(), e.tenant) }

func (r *fakeRepo) ActiveByWebhookHash(_ context.Context, tenant uuid.UUID, hash []byte, _ time.Time) (domain.Connection, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, x := range r.rows {
		if x.TenantID == tenant && x.status == domain.StatusActive && bytes.Equal(x.WebhookTokenHash, hash) {
			return domain.Connection{ID: x.ID, TenantID: x.TenantID, Provider: x.Provider, ExternalID: x.ExternalID, Status: x.status}, nil
		}
	}
	return domain.Connection{}, domain.ErrNotFound
}

func (r *fakeRepo) Disconnect(_ context.Context, tenant, id uuid.UUID, _ time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	x, ok := r.rows[id]
	if !ok || x.TenantID != tenant || x.status != domain.StatusActive {
		return false, nil
	}
	x.status, x.disconnected = domain.StatusDisconnected, true
	x.CredentialsEnc, x.WebhookTokenEnc, x.WebhookTokenHash = nil, nil, nil
	x.webhook = domain.WebhookRegistration{}
	return true, nil
}

func (r *fakeRepo) Reactivate(_ context.Context, a app.Reactivation) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	x, ok := r.rows[a.ID]
	if !ok || x.status != domain.StatusDisconnected {
		return false, nil
	}
	if r.taken[[2]string{x.Provider, x.ExternalID}] {
		return false, domain.ErrAccountInUse
	}
	for _, y := range r.rows {
		if y.status == domain.StatusActive && y.Provider == x.Provider && y.ExternalID == x.ExternalID {
			return false, domain.ErrAccountInUse
		}
	}
	x.status, x.invalid = domain.StatusActive, false
	x.webhook = domain.WebhookRegistration{}
	x.version++
	x.CredentialsEnc, x.WebhookTokenEnc, x.WebhookTokenHash, x.KeyID = a.CredentialsEnc, a.WebhookTokenEnc, a.WebhookTokenHash, a.KeyID
	return true, nil
}

func (r *fakeRepo) ListByIDs(_ context.Context, tenant uuid.UUID, ids []uuid.UUID) ([]domain.Connection, error) {
	var out []domain.Connection
	for _, id := range ids {
		if c, err := r.Get(context.Background(), tenant, id); err == nil {
			out = append(out, c)
		}
	}
	return out, nil
}

func (r *fakeRepo) MarkCredentialsInvalid(_ context.Context, tenant, id uuid.UUID, version int32, _ time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	x, ok := r.rows[id]
	if !ok || x.TenantID != tenant || x.status != domain.StatusActive || x.invalid || x.version != version {
		return false, nil
	}
	x.invalid = true
	return true, nil
}

func (r *fakeRepo) ReplaceCredentials(_ context.Context, a app.Replacement) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	x, ok := r.rows[a.ID]
	if !ok || x.TenantID != a.TenantID || x.status != domain.StatusActive || x.ExternalID != a.ExternalID {
		return false, nil
	}
	x.CredentialsEnc, x.KeyID, x.invalid = a.CredentialsEnc, a.KeyID, false
	x.webhook = domain.WebhookRegistration{}
	x.version++
	return true, nil
}
