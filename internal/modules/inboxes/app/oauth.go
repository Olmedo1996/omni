package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Spec 0044: mailboxes connected with Google and Microsoft.

// OAuthAttemptTTL is how long a started sign-in at the provider can come back.
const OAuthAttemptTTL = 10 * time.Minute

// OAuthCallbackPath is the path the provider sends the browser back to, after the
// provider's name: APP_PUBLIC_URL + OAuthCallbackPath + provider + "/callback".
const OAuthCallbackPath = "/api/v1/email-oauth/"

// The values of the email provider's fields this flow writes (channels/email).
const (
	emailProvider     = "email"
	fieldAddress      = "address"
	fieldAuth         = "auth"
	fieldIMAPUsername = "imap_username"
	fieldSMTPUsername = "smtp_username"
	fieldImportDays   = "import_days"
	fieldRefresh      = "oauth_refresh_token"
	fieldAccess       = "oauth_access_token"
	fieldExpiry       = "oauth_expires_at"
)

// EmailOAuth are the installation's OAuth apps for mailboxes (adapted by bootstrap from
// channels/email/oauth). Exchange uses the network: it is never called inside a
// transaction.
type EmailOAuth interface {
	// Providers are the configured providers ("google", "microsoft").
	Providers() []string
	AuthURL(provider, state, verifier, redirect string) string
	// Exchange returns ErrOAuthNoRefresh, ErrOAuthNoEmail or another error.
	Exchange(ctx context.Context, provider, code, verifier, redirect string) (OAuthGrant, error)
}

// OAuthGrant is what the person allowed at the provider.
type OAuthGrant struct {
	Address, Login, Name string
	Refresh, Access      string
	Expiry               time.Time
}

// Errors of EmailOAuth.Exchange.
var (
	ErrOAuthNoRefresh = errors.New("inboxes: the provider gave no refresh token")
	ErrOAuthNoEmail   = errors.New("inboxes: the provider gave no verified address")
)

// OAuthAttempt is a started sign-in (table email_oauth_attempts).
type OAuthAttempt struct {
	StateHash            []byte
	TenantID, UserID     uuid.UUID
	Provider             string
	InboxID              *uuid.UUID
	Verifier             string
	ExpiresAt, CreatedAt time.Time
}

// UseEmailOAuth sets the OAuth apps and the public origin of the app. Bootstrap calls it
// once; without it no provider is offered.
func (s *Service) UseEmailOAuth(o EmailOAuth, publicOrigin string) {
	s.oauth, s.oauthOrigin = o, publicOrigin
}

func (s *Service) oauthRedirect(provider string) string {
	return s.oauthOrigin + OAuthCallbackPath + provider + "/callback"
}

func (s *Service) oauthOffers(provider string) bool {
	return s.oauth != nil && slices.Contains(s.oauth.Providers(), provider)
}

// OAuthProviders are the providers a person with inboxes.manage can connect a mailbox
// with.
func (s *Service) OAuthProviders(ctx context.Context) ([]string, error) {
	if _, err := s.d.Auth.Authorize(ctx, PermManage); err != nil {
		return nil, err
	}
	if s.oauth == nil {
		return []string{}, nil
	}
	out := slices.Clone(s.oauth.Providers())
	slices.Sort(out)
	return out, nil
}

func randomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func stateHash(state string) []byte {
	h := sha256.Sum256([]byte(state))
	return h[:]
}

// StartOAuth starts connecting a mailbox at provider (spec 0044 §4): a new inbox, or the
// inbox to reconnect, which must be an OAuth mailbox of the same provider. It returns the
// provider's URL. Errors: domain.ErrUnknownProvider (provider not configured),
// domain.ErrNotFound, domain.ErrArchived, domain.ErrNotOAuthInbox.
func (s *Service) StartOAuth(ctx context.Context, provider string, inbox *uuid.UUID) (string, error) {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return "", err
	}
	if !s.oauthOffers(provider) {
		return "", domain.ErrUnknownProvider
	}
	if inbox != nil {
		if err := s.checkOAuthInbox(ctx, a, *inbox, provider); err != nil {
			return "", err
		}
	}
	state, verifier := randomToken(32), randomToken(48)
	now := s.now()
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		return s.d.Repo.InsertOAuthAttempt(ctx, OAuthAttempt{
			StateHash: stateHash(state), TenantID: a.TenantID, UserID: a.UserID, Provider: provider, InboxID: inbox,
			Verifier: verifier, ExpiresAt: now.Add(OAuthAttemptTTL), CreatedAt: now,
		})
	})
	if err != nil {
		return "", err
	}
	return s.oauth.AuthURL(provider, state, verifier, s.oauthRedirect(provider)), nil
}

// checkOAuthInbox: the inbox is active, of the company, an email mailbox connected with
// provider.
func (s *Service) checkOAuthInbox(ctx context.Context, a Actor, id uuid.UUID, provider string) error {
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		in, err := s.d.Repo.Get(ctx, a.TenantID, id)
		if err != nil {
			return err
		}
		if in.Archived() {
			return domain.ErrArchived
		}
		cs, err := s.d.Connections.List(ctx, []uuid.UUID{in.ConnectionID})
		if err != nil {
			return translate(err)
		}
		c, ok := cs[in.ConnectionID]
		if !ok {
			return domain.ErrNotFound
		}
		if c.Provider != emailProvider || c.Config[fieldAuth] != provider {
			return domain.ErrNotOAuthInbox
		}
		if c.Status != integrations.StatusActive {
			return domain.ErrNotConnected
		}
		return nil
	})
}

// OAuthCallback is what the provider sent back.
type OAuthCallback struct {
	State, Code, Error string
}

// OAuthOutcome is where the browser goes after the callback: the inbox (connected or
// reconnected), or the screen it started from with Code (§4). ReconnectInbox is set for
// a failed reconnection, InboxID for already_connected.
type OAuthOutcome struct {
	InboxID        uuid.UUID
	ReconnectInbox *uuid.UUID
	Reconnected    bool
	Code           string
}

// FinishOAuth ends a sign-in (spec 0044 §4): it takes the attempt (once), trades the code
// outside any transaction and creates or reconnects the inbox. A failure is an outcome
// with a code, never an error, except a failure of the database or the authorization.
func (s *Service) FinishOAuth(ctx context.Context, provider string, in OAuthCallback) (OAuthOutcome, error) {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return OAuthOutcome{}, err
	}
	if in.State == "" || len(in.State) > 512 {
		return OAuthOutcome{Code: "expired"}, nil
	}
	var att OAuthAttempt
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		att, err = s.d.Repo.TakeOAuthAttempt(ctx, a.TenantID, stateHash(in.State))
		return err
	})
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return s.oauthFailed(ctx, provider, OAuthOutcome{Code: "expired"}), nil
	case err != nil:
		return OAuthOutcome{}, err
	}
	out := OAuthOutcome{ReconnectInbox: att.InboxID}
	switch {
	case att.ExpiresAt.Before(s.now()):
		out.Code = "expired"
	case att.UserID != a.UserID || att.Provider != provider:
		out.Code = "wrong_session"
	case in.Error != "":
		out.Code = "denied"
	case in.Code == "" || !s.oauthOffers(provider):
		out.Code = "exchange_failed"
	}
	if out.Code != "" {
		return s.oauthFailed(ctx, provider, out), nil
	}
	g, err := s.oauth.Exchange(ctx, provider, in.Code, att.Verifier, s.oauthRedirect(provider))
	switch {
	case errors.Is(err, ErrOAuthNoRefresh):
		out.Code = "no_refresh_token"
	case errors.Is(err, ErrOAuthNoEmail):
		out.Code = "no_email"
	case err != nil:
		out.Code = "exchange_failed"
	}
	if out.Code != "" {
		return s.oauthFailed(ctx, provider, out), nil
	}
	creds := map[string]string{fieldRefresh: g.Refresh, fieldAccess: g.Access, fieldExpiry: strconv.FormatInt(g.Expiry.Unix(), 10)}
	if att.InboxID != nil {
		_, err := s.ReplaceCredentials(ctx, *att.InboxID, creds)
		if code := oauthCode(err); code != "" {
			out.Code = code
			return s.oauthFailed(ctx, provider, out), nil
		}
		s.d.Connections.Record(ctx, emailProvider, "oauth_reconnected", "ok")
		return OAuthOutcome{InboxID: *att.InboxID, Reconnected: true}, nil
	}
	config := map[string]string{fieldAddress: g.Address, fieldAuth: provider, fieldIMAPUsername: g.Login,
		fieldSMTPUsername: g.Login, fieldImportDays: "0"}
	create := CreateInput{Provider: emailProvider, Config: config, Credentials: creds, Name: inboxName(g.Address, ""),
		MemberIDs: []uuid.UUID{a.UserID}}
	view, err := s.Create(ctx, create)
	if errors.Is(err, domain.ErrNameTaken) {
		create.Name = inboxName(g.Address, provider)
		view, err = s.Create(ctx, create)
	}
	var already *domain.AlreadyConnectedError
	if errors.As(err, &already) {
		return s.oauthFailed(ctx, provider, OAuthOutcome{InboxID: already.InboxID, Code: "already_connected"}), nil
	}
	if code := oauthCode(err); code != "" {
		if code == "connect_failed" {
			s.d.Logger.WarnContext(ctx, "inboxes: connecting a mailbox with oauth failed", slog.String("provider", provider), slog.Any("err", err))
		}
		return s.oauthFailed(ctx, provider, OAuthOutcome{Code: code}), nil
	}
	s.d.Connections.Record(ctx, emailProvider, "oauth_connected", "ok")
	return OAuthOutcome{InboxID: view.ID}, nil
}

// inboxName is the address, cut to the longest name, with the provider after it when the
// address alone is taken.
func inboxName(address, provider string) string {
	name := address
	if provider != "" {
		name += " · " + map[string]string{"google": "Google", "microsoft": "Microsoft"}[provider]
	}
	for utf8.RuneCountInString(name) > domain.MaxNameLen {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	return name
}

// oauthCode is the outcome code of a failed create or reconnect; "" for no error.
func oauthCode(err error) string {
	var rl *domain.RateLimitedError
	switch {
	case err == nil:
		return ""
	case errors.Is(err, domain.ErrExternalIDInUse):
		return "already_connected"
	case errors.Is(err, domain.ErrExternalIDMismatch):
		return "other_account"
	case errors.Is(err, domain.ErrLimitReached):
		return "limit_reached"
	case errors.As(err, &rl):
		return "rate_limited"
	case errors.Is(err, domain.ErrEmailIMAPLogin):
		return "imap_login_failed"
	case errors.Is(err, domain.ErrEmailSMTPLogin):
		return "smtp_login_failed"
	case errors.Is(err, domain.ErrNotFound), errors.Is(err, domain.ErrArchived), errors.Is(err, domain.ErrNotConnected):
		return "inbox_gone"
	}
	return "connect_failed"
}

func (s *Service) oauthFailed(ctx context.Context, provider string, o OAuthOutcome) OAuthOutcome {
	if s.oauthOffers(provider) {
		s.d.Connections.Record(ctx, emailProvider, "oauth", o.Code)
	}
	return o
}

// PurgeOAuthAttempts removes the expired sign-in attempts of every company (daily job).
func (s *Service) PurgeOAuthAttempts(ctx context.Context) (int64, error) {
	var tenants []uuid.UUID
	if err := s.d.Tx.WithoutTenant(ctx, "inboxes.purge_oauth_attempts.tenants", func(ctx context.Context) (err error) {
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	}); err != nil {
		return 0, err
	}
	now := s.now()
	var total int64
	for _, t := range tenants {
		err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
			n, err := s.d.Repo.PurgeOAuthAttempts(ctx, t, now)
			total += n
			return err
		})
		if err != nil {
			return total, err
		}
	}
	return total, nil
}
