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

var _ integrations.TemplateSource = Provider{}

// Capabilities implements integrations.Capable: the fake channel has templates, so the
// template picker can be tried without a Meta account (spec 0020), and registers its
// webhook, so the registration state and its retry can be tried locally (spec 0021). It
// has no reply window.
func (Provider) Capabilities() integrations.Capabilities {
	return integrations.Capabilities{Templates: true, WebhookRegistration: true}
}

var _ integrations.WebhookRegistrar = Provider{}

// RegisterWebhook implements integrations.WebhookRegistrar. Nothing is called: the
// tokens "invalid" and "down" fail as in Verify, any other token registers.
func (p Provider) RegisterWebhook(ctx context.Context, a integrations.Account, _ string) error {
	return p.Verify(ctx, a)
}

// templates is the fixed catalogue of every fake account.
var templates = []integrations.Template{
	{Name: "order_ready", Language: "es", Category: "utility", Body: "Hola {{1}}, tu pedido {{2}} está listo.",
		Variables: []string{"1", "2"}},
	{Name: "welcome", Language: "es", Category: "marketing", Body: "Hola {{first_name}}, gracias por escribirnos.",
		Named: true, Variables: []string{"first_name"}},
}

// Templates implements integrations.TemplateSource: the fixed catalogue is the first and
// only page, any cursor reads an empty one. The tokens "invalid" and "down" fail as in
// Verify.
func (p Provider) Templates(ctx context.Context, a integrations.Account, cursor string) (integrations.TemplatePage, error) {
	if err := p.Verify(ctx, a); err != nil {
		return integrations.TemplatePage{}, err
	}
	if cursor != "" {
		return integrations.TemplatePage{}, nil
	}
	return integrations.TemplatePage{Templates: templates}, nil
}

// Template implements integrations.TemplateSource.
func (p Provider) Template(ctx context.Context, a integrations.Account, name, language string) (integrations.Template, error) {
	if err := p.Verify(ctx, a); err != nil {
		return integrations.Template{}, err
	}
	for _, t := range templates {
		if t.Name == name && t.Language == language {
			return t, nil
		}
	}
	return integrations.Template{}, integrations.ErrTemplateNotFound
}
