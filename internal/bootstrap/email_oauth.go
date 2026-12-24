package bootstrap

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/channels/email"
	"github.com/Olmedo1996/omni/internal/modules/channels/email/oauth"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/platform/config"
)

// emailOAuthProviders are the installation's Google and Microsoft apps for mailboxes
// (spec 0044): only the configured ones.
func emailOAuthProviders(cfg config.Config) map[string]oauth.Provider {
	o := cfg.Email.OAuth
	return oauth.Providers(oauth.Settings{
		GoogleClientID: o.GoogleClientID, GoogleClientSecret: o.GoogleClientSecret,
		MicrosoftClientID: o.MicrosoftClientID, MicrosoftClientSecret: o.MicrosoftClientSecret,
		MicrosoftTenant: o.MicrosoftTenant, DevURL: o.DevURL, DevIMAP: o.DevIMAP, DevSMTP: o.DevSMTP,
	})
}

// RenewBefore is how long before it expires an access token is renewed (spec 0044 §5).
const RenewBefore = 2 * time.Minute

// emailTokens renews the access token of an OAuth mailbox before it is used and stores the
// renewed tokens with the connection (spec 0044 §6).
type emailTokens struct {
	integrations *integrations.Module
	providers    map[string]oauth.Provider
	clock        func() time.Time
}

var _ email.Tokens = emailTokens{}

func newEmailTokens(cfg config.Config, integ *integrations.Module) emailTokens {
	return emailTokens{integrations: integ, providers: emailOAuthProviders(cfg), clock: time.Now}
}

// Fresh implements email.Tokens. The renewal at the provider happens outside any
// transaction; the store locks the connection and keeps what another renewal stored
// first.
func (t emailTokens) Fresh(ctx context.Context, connection uuid.UUID, config, creds map[string]string) (map[string]string, error) {
	m := email.FromAccount(config, creds)
	if !email.IsOAuth(m.Auth) {
		return creds, nil
	}
	now := time.Now()
	if t.clock != nil {
		now = t.clock()
	}
	if m.IMAP.Token != "" && m.Expiry.After(now.Add(RenewBefore)) {
		return creds, nil
	}
	p, ok := t.providers[m.Auth]
	if !ok {
		return nil, email.ErrLoginFailed // the installation removed the app: connect again
	}
	tok, err := p.Refresh(ctx, m.Refresh)
	switch {
	case errors.Is(err, oauth.ErrRevoked):
		return nil, email.ErrLoginFailed
	case err != nil:
		return nil, err
	}
	next := maps.Clone(creds)
	next[email.FieldOAuthAccess] = tok.Access
	next[email.FieldOAuthExpiry] = strconv.FormatInt(tok.Expiry.Unix(), 10)
	if tok.Refresh != "" {
		next[email.FieldOAuthRefresh] = tok.Refresh
	}
	return t.integrations.RenewCredentials(ctx, connection, func(stored map[string]string) bool {
		return stored[email.FieldOAuthRefresh] == m.Refresh
	}, next)
}

// emailOAuthApps adapts the OAuth apps to what inboxes needs to connect a mailbox.
type emailOAuthApps struct{ providers map[string]oauth.Provider }

var _ inboxes.EmailOAuth = emailOAuthApps{}

func (a emailOAuthApps) Providers() []string { return slices.Collect(maps.Keys(a.providers)) }

func (a emailOAuthApps) AuthURL(provider, state, verifier, redirect string) string {
	return a.providers[provider].AuthCodeURL(state, verifier, redirect, "")
}

func (a emailOAuthApps) Exchange(ctx context.Context, provider, code, verifier, redirect string) (inboxes.OAuthGrant, error) {
	p, ok := a.providers[provider]
	if !ok {
		return inboxes.OAuthGrant{}, errors.New("bootstrap: unknown email oauth provider")
	}
	g, err := p.Exchange(ctx, code, verifier, redirect)
	switch {
	case errors.Is(err, oauth.ErrNoRefresh):
		return inboxes.OAuthGrant{}, inboxes.ErrOAuthNoRefresh
	case errors.Is(err, oauth.ErrNoEmail):
		return inboxes.OAuthGrant{}, inboxes.ErrOAuthNoEmail
	case err != nil:
		return inboxes.OAuthGrant{}, err
	}
	return inboxes.OAuthGrant{Address: g.Address, Login: g.Login, Name: g.Name,
		Refresh: g.Token.Refresh, Access: g.Token.Access, Expiry: g.Token.Expiry}, nil
}
