package app_test

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/integrations/app"
	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
)

type stubProvider struct {
	key    string
	fields []domain.Field
}

func (p stubProvider) Key() string            { return p.key }
func (p stubProvider) Fields() []domain.Field { return p.fields }
func (p stubProvider) Normalize(map[string]string, map[string]string) (domain.Account, error) {
	return domain.Account{}, nil
}
func (p stubProvider) Verify(context.Context, domain.Account) error { return nil }

func stub(key string) stubProvider {
	return stubProvider{key: key, fields: []domain.Field{{Key: "account", Kind: domain.KindConfig, Required: true}}}
}

func TestRegistry_RegisterAndLookup(t *testing.T) {
	r := app.NewRegistry()
	require.NoError(t, r.Register(stub("whatsapp")))
	require.NoError(t, r.Register(stub("telegram")))

	p, ok := r.Lookup("whatsapp")
	require.True(t, ok)
	require.Equal(t, "whatsapp", p.Key())
	_, ok = r.Lookup("nope")
	require.False(t, ok)

	infos := r.List()
	require.Len(t, infos, 2)
	require.Equal(t, "telegram", infos[0].Key, "sorted by key")
	require.Equal(t, "whatsapp", infos[1].Key)
	require.Equal(t, stub("x").fields, infos[0].Fields)
}

func TestRegistry_Rejects(t *testing.T) {
	r := app.NewRegistry()
	require.NoError(t, r.Register(stub("whatsapp")))
	require.ErrorIs(t, r.Register(stub("whatsapp")), domain.ErrDuplicateProvider)
	require.Error(t, r.Register(stub("Bad Key")))
	require.Error(t, r.Register(stubProvider{key: "nofields"}))
	require.Error(t, r.Register(nil))
	require.Len(t, r.List(), 1, "a rejected provider leaves no trace")
}

func TestRegistry_FreezeStopsRegistration(t *testing.T) {
	r := app.NewRegistry()
	require.NoError(t, r.Register(stub("whatsapp")))
	r.Freeze()
	require.ErrorIs(t, r.Register(stub("telegram")), domain.ErrRegistryFrozen)
	require.Len(t, r.List(), 1)
	r.Freeze() // idempotent
}

func TestRegistry_ListReturnsACopy(t *testing.T) {
	r := app.NewRegistry()
	require.NoError(t, r.Register(stub("whatsapp")))
	r.List()[0].Fields[0].Key = "hacked"
	require.Equal(t, "account", r.List()[0].Fields[0].Key)
}

// Reads after Freeze are lock-free in spirit but must stay safe under concurrency.
func TestRegistry_ConcurrentReads(t *testing.T) {
	r := app.NewRegistry()
	require.NoError(t, r.Register(stub("whatsapp")))
	r.Freeze()
	var wg sync.WaitGroup
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = r.Lookup("whatsapp")
			_ = r.List()
		}()
	}
	wg.Wait()
}
