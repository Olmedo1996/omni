package app

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// This file is the API that the sso module (spec 0022) uses. Like tenancy_support.go,
// the methods ending in Tx run in the transaction of ctx: identity tables are global, so
// they work inside the caller's tx.WithTenant, and a login through a company's provider
// creates the user, links the identity, adds the membership and opens the session in
// one transaction.

// SSOUser is a person a company's provider vouches for. Invalid Locale and TimeZone fall
// back to es and UTC; an empty DisplayName falls back to the part of the email before @.
type SSOUser struct {
	Email       string
	DisplayName string
	Locale      string
	TimeZone    string
}

// OIDCUserTx returns the user linked to subject at providerID; ok=false if none.
func (s *Service) OIDCUserTx(ctx context.Context, providerID uuid.UUID, subject string) (uuid.UUID, bool, error) {
	id, err := s.d.Identities.GetOIDCUser(ctx, providerID, subject)
	switch {
	case errors.Is(err, domain.ErrUserNotFound):
		return uuid.Nil, false, nil
	case err != nil:
		return uuid.Nil, false, err
	}
	return id, true, nil
}

// UserByEmailTx returns the user with email (any case); ok=false if none.
func (s *Service) UserByEmailTx(ctx context.Context, email string) (domain.User, bool, error) {
	u, err := s.d.Users.GetByEmail(ctx, email)
	switch {
	case errors.Is(err, domain.ErrUserNotFound):
		return domain.User{}, false, nil
	case err != nil:
		return domain.User{}, false, err
	}
	return u, true, nil
}

// CreateSSOUserTx creates a confirmed user without password. An email taken meanwhile
// (a concurrent login of the same person) returns domain.ErrAccountExists: the caller
// reads the user again.
//
// Errors: *domain.ValidationError, domain.ErrAccountExists.
func (s *Service) CreateSSOUserTx(ctx context.Context, in SSOUser) (uuid.UUID, error) {
	email, err := domain.NormalizeEmail(in.Email)
	if err != nil {
		return uuid.Nil, domain.Collect(err)
	}
	raw := in.DisplayName
	if raw == "" {
		raw, _, _ = strings.Cut(email, "@")
	}
	name, err := domain.NormalizeDisplayName(raw)
	if err != nil {
		if name, err = domain.NormalizeDisplayName(email); err != nil {
			return uuid.Nil, domain.Collect(err)
		}
	}
	locale := in.Locale
	if domain.ValidateLocale(locale) != nil {
		locale = domain.LocaleES
	}
	u, created, err := s.d.Users.InsertVerifiedIfAbsent(ctx, domain.User{
		ID: s.d.IDs.New(), Email: email, DisplayName: name, Locale: locale, TimeZone: domain.TimeZoneOrDefault(in.TimeZone),
	}, s.now())
	switch {
	case err != nil:
		return uuid.Nil, err
	case !created:
		return uuid.Nil, domain.ErrAccountExists
	}
	return u.ID, nil
}

// ClaimUnconfirmedForSSOTx gives an unconfirmed account to the person a company's
// provider vouches for (spec 0022 §5.3). Whoever registered the email first, maybe not
// its owner, loses the password they chose, their sessions and their reset links: the
// same steps CreateOrClaimUserTx takes for an invitation, without a new password.
func (s *Service) ClaimUnconfirmedForSSOTx(ctx context.Context, userID uuid.UUID) error {
	now := s.now()
	if err := s.d.Identities.DeleteLocal(ctx, userID); err != nil {
		return err
	}
	if err := s.d.Users.MarkEmailVerified(ctx, userID, now); err != nil {
		return err
	}
	if err := s.d.Sessions.RevokeAllExcept(ctx, userID, uuid.Nil, now); err != nil {
		return err
	}
	if _, err := s.d.MFA.DeleteDevices(ctx, userID, uuid.Nil); err != nil {
		return err
	}
	return s.d.Tokens.InvalidateUnused(ctx, userID, domain.PurposePasswordReset, now)
}

// LinkOIDCTx links subject at providerID to userID. domain.ErrIdentityTaken when the
// subject belongs to someone else or the user already has an account at that provider.
func (s *Service) LinkOIDCTx(ctx context.Context, userID, providerID uuid.UUID, subject string) error {
	ok, err := s.d.Identities.InsertOIDC(ctx, s.d.IDs.New(), userID, providerID, subject, s.now())
	if err != nil {
		return err
	}
	if !ok {
		// Linked already to this very user by a concurrent login: not an error.
		got, found, err := s.OIDCUserTx(ctx, providerID, subject)
		if err != nil {
			return err
		}
		if found && got == userID {
			return nil
		}
		return domain.ErrIdentityTaken
	}
	return nil
}

// SSOSession is a session opened by a company's provider: give Token to the browser in
// the session cookie.
type SSOSession struct {
	SessionID uuid.UUID
	Token     string
}

// OpenSSOSessionTx opens a session for userID with tenantID active, authenticated by
// providerID.
func (s *Service) OpenSSOSessionTx(ctx context.Context, userID, tenantID, providerID uuid.UUID, c Client) (SSOSession, error) {
	token, hash, err := s.d.Random.New()
	if err != nil {
		return SSOSession{}, err
	}
	id := s.d.IDs.New()
	err = s.d.Sessions.InsertSSO(ctx, NewSession{ID: id, TokenHash: hash, UserID: userID, UserAgent: c.UserAgent, IP: c.IP}, tenantID, providerID, s.now())
	if err != nil {
		return SSOSession{}, err
	}
	return SSOSession{SessionID: id, Token: token}, nil
}

// OIDCLinksTx returns the providers userID is linked to and whether it has a password.
func (s *Service) OIDCLinksTx(ctx context.Context, userID uuid.UUID) (providers []uuid.UUID, hasPassword bool, err error) {
	if providers, err = s.d.Identities.ListOIDCProviders(ctx, userID); err != nil {
		return nil, false, err
	}
	hasPassword, err = s.d.Identities.HasLocal(ctx, userID)
	return providers, hasPassword, err
}

// CountOIDCTx counts the people linked to providerID.
func (s *Service) CountOIDCTx(ctx context.Context, providerID uuid.UUID) (int64, error) {
	return s.d.Identities.CountOIDC(ctx, providerID)
}

// ServiceEmailDomain is the domain of the accounts that company API keys act as (spec 0043).
// It is reserved (RFC 2606): no mail reaches it and no company can verify it for its sign-in.
const ServiceEmailDomain = "api-keys.omni.invalid"

// CreateServiceUserTx creates the account a company API key acts as (spec 0043): no
// password and no way to sign in, named after the key, with an address of
// ServiceEmailDomain built from id.
func (s *Service) CreateServiceUserTx(ctx context.Context, id uuid.UUID, displayName string) (uuid.UUID, error) {
	name, err := domain.NormalizeDisplayName(displayName)
	if err != nil {
		return uuid.Nil, domain.Collect(err)
	}
	u, created, err := s.d.Users.InsertIfAbsent(ctx, domain.User{
		ID: s.d.IDs.New(), Email: "key-" + id.String() + "@" + ServiceEmailDomain, DisplayName: name,
		Locale: domain.LocaleES, TimeZone: domain.TimeZoneOrDefault(""),
	}, s.now())
	switch {
	case err != nil:
		return uuid.Nil, err
	case !created:
		return uuid.Nil, domain.ErrAccountExists
	}
	return u.ID, nil
}
