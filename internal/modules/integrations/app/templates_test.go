package app_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
)

// tplProvider is fakeProvider with templates (spec 0020).
type tplProvider struct {
	*fakeProvider
	err      error
	calls    int
	inTx     bool
	gotToken string
}

func (p *tplProvider) Capabilities() domain.Capabilities { return domain.Capabilities{Templates: true} }

func (p *tplProvider) Templates(ctx context.Context, a domain.Account, cursor string) (domain.TemplatePage, error) {
	p.calls++
	p.inTx = ctx.Value(txKey{}) != nil
	p.gotToken = a.Credentials["token"]
	if p.err != nil {
		return domain.TemplatePage{}, p.err
	}
	return domain.TemplatePage{Templates: []domain.Template{{Name: "order_ready", Language: "es", Body: "Hola {{1}}", Variables: []string{"1"}}}, Next: cursor + "x"}, nil
}

func (p *tplProvider) Template(ctx context.Context, a domain.Account, name, language string) (domain.Template, error) {
	page, err := p.Templates(ctx, a, "")
	if err != nil {
		return domain.Template{}, err
	}
	for _, t := range page.Templates {
		if t.Name == name && t.Language == language {
			return t, nil
		}
	}
	return domain.Template{}, domain.ErrTemplateNotFound
}

type memCache struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (c *memCache) Get(_ context.Context, k string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, ok := c.m[k]
	return b, ok
}

func (c *memCache) Set(_ context.Context, k string, v []byte, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ttl <= 0 {
		panic("no ttl")
	}
	c.m[k] = v
}

func tplEnv(t *testing.T) (env, *tplProvider, *memCache) {
	t.Helper()
	p := &tplProvider{fakeProvider: &fakeProvider{}}
	c := &memCache{m: map[string][]byte{}}
	return newEnvWith(t, p, p.fakeProvider, c), p, c
}

func TestTemplates_ReadsFromTheProviderOutsideTheTransactionAndCaches(t *testing.T) {
	e, p, _ := tplEnv(t)
	c := e.connected(t, "acct-1")
	page, err := e.svc.Templates(e.ctx(), c.ID, "")
	require.NoError(t, err)
	require.Len(t, page.Templates, 1)
	require.False(t, p.inTx, "the provider must be called with no transaction open")
	require.Equal(t, secretToken, p.gotToken)

	again, err := e.svc.Templates(e.ctx(), c.ID, "")
	require.NoError(t, err)
	require.Equal(t, page, again)
	require.Equal(t, 1, p.calls, "the second read comes from the cache")

	_, err = e.svc.Templates(e.ctx(), c.ID, "abc")
	require.NoError(t, err)
	require.Equal(t, 2, p.calls, "another cursor is another entry")
}

// New credentials never read the catalogue cached for the old ones.
func TestTemplates_NewCredentialsDoNotReuseTheCache(t *testing.T) {
	e, p, _ := tplEnv(t)
	c := e.connected(t, "acct-1")
	_, err := e.svc.Templates(e.ctx(), c.ID, "")
	require.NoError(t, err)
	prep, err := e.svc.PrepareReplacement(e.ctx(), c.ID, cred("tok-2"))
	require.NoError(t, err)
	_, err = e.svc.ReplaceCredentialsTx(e.ctx(), c.ID, prep)
	require.NoError(t, err)
	_, err = e.svc.Templates(e.ctx(), c.ID, "")
	require.NoError(t, err)
	require.Equal(t, 2, p.calls)
	require.Equal(t, "tok-2", p.gotToken)
}

func TestTemplates_ARejectionMarksTheCredentialsInvalid(t *testing.T) {
	e, p, _ := tplEnv(t)
	c := e.connected(t, "acct-1")
	p.err = domain.ErrRejected
	_, err := e.svc.Templates(e.ctx(), c.ID, "")
	require.ErrorIs(t, err, domain.ErrCredentialsInvalid)
	s, err := e.svc.SendingCredentials(e.ctx(), c.ID)
	require.NoError(t, err)
	require.Equal(t, domain.CredentialsInvalid, s.Connection.CredentialsState)

	// From then on the provider is not asked again until the credentials are replaced.
	_, err = e.svc.Templates(e.ctx(), c.ID, "")
	require.ErrorIs(t, err, domain.ErrCredentialsInvalid)
	require.Equal(t, 1, p.calls)
}

func TestTemplates_Errors(t *testing.T) {
	e, p, _ := tplEnv(t)
	c := e.connected(t, "acct-1")

	p.err = context.DeadlineExceeded
	_, err := e.svc.Templates(e.ctx(), c.ID, "")
	require.ErrorIs(t, err, domain.ErrUnavailable)

	p.err = nil
	_, err = e.svc.Template(e.ctx(), c.ID, "missing", "es")
	require.ErrorIs(t, err, domain.ErrTemplateNotFound)
	tpl, err := e.svc.Template(e.ctx(), c.ID, "order_ready", "es")
	require.NoError(t, err)
	require.Equal(t, "Hola {{1}}", tpl.Body)

	require.NoError(t, e.svc.DisconnectTx(e.ctx(), c.ID))
	_, err = e.svc.Templates(e.ctx(), c.ID, "")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestTemplates_AProviderWithoutTemplatesIsUnsupported(t *testing.T) {
	e := newEnv(t)
	c := e.connected(t, "acct-1")
	_, err := e.svc.Templates(e.ctx(), c.ID, "")
	require.ErrorIs(t, err, domain.ErrUnsupported)
}
