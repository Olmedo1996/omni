// Package devprovider is a fake channel for development and tests (spec 0008 decision 5).
// bootstrap registers it only when the environment is not production, so production
// cannot connect a fake account. Its token "invalid" is rejected and "down" simulates
// an unavailable provider.
package devprovider

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

// Key is the provider key.
const Key = "dev_fake"

var account = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// Provider is the fake provider.
type Provider struct{}

var _ integrations.Provider = Provider{}

// New returns the fake provider.
func New() Provider { return Provider{} }

// Register adds the fake provider to m.
func Register(m *integrations.Module) error { return m.Register(New()) }

// Key implements integrations.Provider.
func (Provider) Key() string { return Key }

// Fields implements integrations.Provider.
func (Provider) Fields() []integrations.Field {
	return []integrations.Field{
		{Key: "account", Kind: integrations.KindConfig, Required: true},
		{Key: "token", Kind: integrations.KindSecret, Required: true},
	}
}

// Normalize implements integrations.Provider.
func (Provider) Normalize(config, credentials map[string]string) (integrations.Account, error) {
	id := strings.ToLower(strings.TrimSpace(config["account"]))
	if !account.MatchString(id) {
		return integrations.Account{}, &integrations.ValidationError{
			Fields: []integrations.FieldError{{Field: "config.account", Code: "invalid"}},
		}
	}
	return integrations.Account{
		ExternalID:  id,
		Config:      map[string]string{"account": id},
		Credentials: map[string]string{"token": credentials["token"]},
	}, nil
}

// Verify implements integrations.Provider.
func (Provider) Verify(ctx context.Context, a integrations.Account) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("devprovider: %w", err)
	}
	switch a.Credentials["token"] {
	case "invalid":
		return integrations.ErrRejected
	case "down":
		return integrations.ErrUnavailable
	}
	return nil
}
