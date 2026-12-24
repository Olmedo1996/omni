package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// This file is the API that the tenancy module (spec 0004) uses. The methods ending in
// Tx run in the transaction of ctx and never open their own: identity tables are global,
// so they work inside tx.WithTenant of the caller, which can then change users and
// memberships atomically.

// PreparedPassword is a password that passed the policy of spec 0003 and its Argon2id
// hash, computed outside any transaction.
type PreparedPassword struct {
	password string
	hash     string
}

// PreparePassword checks password against the policy (email may be empty when it is not
// known yet: the "equals email" rule is checked again in CreateUserTx and
// CreateOrClaimUserTx) and hashes it. Call it outside any transaction: the hash takes
// 19 MiB and ~50 ms.
//
// Errors: *domain.ValidationError, domain.ErrBusy.
func (s *Service) PreparePassword(ctx context.Context, email, password string) (PreparedPassword, error) {
	if err := domain.ValidatePassword("password", password, email); err != nil {
		return PreparedPassword{}, err
	}
	hash, err := s.d.Hasher.Hash(ctx, password)
	if err != nil {
		return PreparedPassword{}, err
	}
	return PreparedPassword{password: password, hash: hash}, nil
}

// NewUser is a user created by the tenancy module. Invalid Locale and TimeZone fall back
// to es and UTC.
type NewUser struct {
	Email       string
	DisplayName string
	Locale      string
	TimeZone    string
}

func (s *Service) normalizeNewUser(u NewUser, p PreparedPassword) (domain.User, error) {
	if p.hash == "" {
		return domain.User{}, errors.New("identity: password not prepared")
	}
	email, emailErr := domain.NormalizeEmail(u.Email)
	name, nameErr := domain.NormalizeDisplayName(u.DisplayName)
	if err := domain.Collect(emailErr, nameErr, domain.ValidatePassword("password", p.password, email)); err != nil {
		return domain.User{}, err
	}
	locale := u.Locale
	if domain.ValidateLocale(locale) != nil {
		locale = domain.LocaleES
	}
	return domain.User{ID: s.d.IDs.New(), Email: email, DisplayName: name, Locale: locale, TimeZone: domain.TimeZoneOrDefault(u.TimeZone)}, nil
}

// CreateUserTx creates a user with a confirmed email and a local identity with the
// prepared password, in the transaction of ctx. An existing email, confirmed or not,
// returns domain.ErrAccountExists (/setup never claims an account).
//
// Errors: *domain.ValidationError, domain.ErrAccountExists.
func (s *Service) CreateUserTx(ctx context.Context, nu NewUser, p PreparedPassword) (uuid.UUID, error) {
	u, err := s.normalizeNewUser(nu, p)
	if err != nil {
		return uuid.Nil, err
	}
	now := s.now()
	got, created, err := s.d.Users.InsertIfAbsent(ctx, u, now)
	switch {
	case err != nil:
		return uuid.Nil, err
	case !created:
		return uuid.Nil, domain.ErrAccountExists
	}
	if err := s.d.Users.MarkEmailVerified(ctx, got.ID, now); err != nil {
		return uuid.Nil, err
	}
	return got.ID, s.d.Identities.InsertLocal(ctx, s.d.IDs.New(), got.ID, p.hash, now)
}

// CreateOrClaimUserTx is CreateUserTx for accepting an invitation as a new account: the
// invitation link proved access to the inbox, so an existing unconfirmed account is
// claimed like a password reset does (spec 0003 §4): the prepared password replaces
// its own, the email is confirmed, its sessions are revoked and its reset links spent.
// A confirmed account returns domain.ErrAccountExists (log in and accept instead).
//
// Errors: *domain.ValidationError, domain.ErrAccountExists.
func (s *Service) CreateOrClaimUserTx(ctx context.Context, nu NewUser, p PreparedPassword) (uuid.UUID, error) {
	u, err := s.normalizeNewUser(nu, p)
	if err != nil {
		return uuid.Nil, err
	}
	now := s.now()
	got, created, err := s.d.Users.InsertIfAbsent(ctx, u, now)
	switch {
	case err != nil:
		return uuid.Nil, err
	case created:
		if err := s.d.Users.MarkEmailVerified(ctx, got.ID, now); err != nil {
			return uuid.Nil, err
		}
		return got.ID, s.d.Identities.InsertLocal(ctx, s.d.IDs.New(), got.ID, p.hash, now)
	case got.EmailVerified:
		return uuid.Nil, domain.ErrAccountExists
	}
	// Unconfirmed: someone (maybe not the inbox owner) registered it. Same steps as
	// resetPassword; the identity first, so a concurrent login waits and then fails.
	_, err = s.d.Identities.GetLocal(ctx, got.ID)
	switch {
	case errors.Is(err, domain.ErrUserNotFound):
		err = s.d.Identities.InsertLocal(ctx, s.d.IDs.New(), got.ID, p.hash, now)
	case err == nil:
		err = s.d.Identities.SetPassword(ctx, got.ID, p.hash, now)
	}
	if err != nil {
		return uuid.Nil, err
	}
	if err := s.d.Users.MarkEmailVerified(ctx, got.ID, now); err != nil {
		return uuid.Nil, err
	}
	if err := s.d.Sessions.RevokeAllExcept(ctx, got.ID, uuid.Nil, now); err != nil {
		return uuid.Nil, err
	}
	if _, err := s.d.MFA.DeleteDevices(ctx, got.ID, uuid.Nil); err != nil {
		return uuid.Nil, err
	}
	return got.ID, s.d.Tokens.InvalidateUnused(ctx, got.ID, domain.PurposePasswordReset, now)
}

// AccountState says whether an account exists for an email and is confirmed.
type AccountState string

// Account states of an invitation preview.
const (
	AccountNone       AccountState = "none"
	AccountUnverified AccountState = "unverified"
	AccountVerified   AccountState = "verified"
)

// AccountState runs in its own global transaction.
func (s *Service) AccountState(ctx context.Context, email string) (AccountState, error) {
	state := AccountNone
	err := s.global(ctx, "account_state", func(ctx context.Context) error {
		u, err := s.d.Users.GetByEmail(ctx, email)
		switch {
		case errors.Is(err, domain.ErrUserNotFound):
			return nil
		case err != nil:
			return err
		case u.EmailVerified:
			state = AccountVerified
		default:
			state = AccountUnverified
		}
		return nil
	})
	return state, err
}

// UsersByIDsTx returns the existing users of ids by id, in the transaction of ctx.
func (s *Service) UsersByIDsTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.User, error) {
	out := make(map[uuid.UUID]domain.User, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	users, err := s.d.Users.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, u := range users {
		out[u.ID] = u
	}
	return out, nil
}

// UserIDByEmailTx returns the id of the user with email (any case), in the transaction
// of ctx.
func (s *Service) UserIDByEmailTx(ctx context.Context, email string) (uuid.UUID, bool, error) {
	u, err := s.d.Users.GetByEmail(ctx, email)
	switch {
	case errors.Is(err, domain.ErrUserNotFound):
		return uuid.Nil, false, nil
	case err != nil:
		return uuid.Nil, false, err
	}
	return u.ID, true, nil
}

// SetActiveTenantTx makes tenantID the active company of the session, in the transaction
// of ctx. The caller checked the membership. A session no longer active returns
// domain.ErrSessionNotFound.
func (s *Service) SetActiveTenantTx(ctx context.Context, sessionID, userID, tenantID uuid.UUID) error {
	ok, err := s.d.Sessions.SetActiveTenant(ctx, sessionID, userID, tenantID)
	if err == nil && !ok {
		return domain.ErrSessionNotFound
	}
	return err
}

// ClearActiveTenantTx removes tenantID as active company of every session of userID, in
// the transaction of ctx.
func (s *Service) ClearActiveTenantTx(ctx context.Context, userID, tenantID uuid.UUID) error {
	return s.d.Sessions.ClearActiveTenant(ctx, userID, tenantID)
}
