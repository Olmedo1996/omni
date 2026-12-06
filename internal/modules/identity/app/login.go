package app

import (
	"context"
	"errors"
	"net/netip"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// Client describes where a request comes from.
type Client struct {
	UserAgent string
	IP        netip.Addr
}

// LoginResult is a new session: give Token to the browser in the session cookie.
type LoginResult struct {
	User      domain.User
	SessionID uuid.UUID
	Token     string
}

// Login checks email and password and opens a new session (spec 0003 §4 "Login").
//
// Errors: *domain.ValidationError (422), *domain.RateLimitedError (429),
// domain.ErrInvalidCredentials (401, also for unknown emails, with the same timing),
// domain.ErrEmailNotVerified (403, only to someone who knows the password),
// domain.ErrBusy (503).
func (s *Service) Login(ctx context.Context, email, password string, c Client) (LoginResult, error) {
	res, err := s.login(ctx, email, password, c)
	result := "ok"
	switch {
	case errors.Is(err, domain.ErrInvalidCredentials):
		result = "invalid_credentials"
	case errors.Is(err, domain.ErrEmailNotVerified):
		result = "email_not_verified"
	case errors.As(err, new(*domain.RateLimitedError)):
		result = "rate_limited"
	case errors.As(err, new(*domain.ValidationError)):
		result = "invalid"
	case err != nil:
		result = "error"
	}
	count(ctx, loginTotal, attribute.String("result", result))
	s.securityEvent(ctx, "login", result, res.User.ID, res.SessionID, IPKey(s.d.LogKey, c.IP))
	return res, err
}

func (s *Service) login(ctx context.Context, rawEmail, password string, c Client) (LoginResult, error) {
	email, err := domain.NormalizeEmail(rawEmail)
	if err := domain.Collect(err, required("password", password)); err != nil {
		return LoginResult{}, err
	}
	if err := s.limit(ctx, [2]string{PolicyLoginEmail, email}, [2]string{PolicyLoginIP, ipValue(c.IP)}); err != nil {
		return LoginResult{}, err
	}

	var user domain.User
	var ident LocalIdentity
	err = s.global(ctx, "login.read", func(ctx context.Context) error {
		var err error
		if user, err = s.d.Users.GetByEmail(ctx, email); err != nil {
			return err
		}
		ident, err = s.d.Identities.GetLocal(ctx, user.ID)
		return err
	})
	if errors.Is(err, domain.ErrUserNotFound) {
		// Same work as a real check, so the answer time does not reveal the account.
		_, _, _ = s.d.Hasher.Verify(ctx, password, s.d.DummyHash)
		return LoginResult{}, domain.ErrInvalidCredentials
	}
	if err != nil {
		return LoginResult{}, err
	}

	ok, rehash, err := s.d.Hasher.Verify(ctx, password, ident.PasswordHash)
	switch {
	case err != nil:
		return LoginResult{}, err
	case !ok:
		return LoginResult{User: domain.User{ID: user.ID}}, domain.ErrInvalidCredentials
	case !user.EmailVerified:
		return LoginResult{User: domain.User{ID: user.ID}}, domain.ErrEmailNotVerified
	}

	newHash := ""
	if rehash {
		if newHash, err = s.d.Hasher.Hash(ctx, password); err != nil {
			newHash = "" // the login does not fail for a rehash: next login retries
		}
	}
	token, tokenHash, err := s.d.Random.New()
	if err != nil {
		return LoginResult{}, err
	}
	sessionID := s.d.IDs.New()
	err = s.global(ctx, "login.session", func(ctx context.Context) error {
		// Waits for a reset in progress and sees its commit: a password replaced since
		// it was checked never gets a session (spec 0003 §6).
		changed, err := s.d.Identities.LockLocal(ctx, user.ID)
		if err != nil {
			return err
		}
		if !changed.Equal(ident.PasswordChangedAt) {
			return domain.ErrInvalidCredentials
		}
		if newHash != "" {
			if _, err := s.d.Identities.Rehash(ctx, user.ID, ident.PasswordHash, newHash, s.now()); err != nil {
				return err
			}
		}
		return s.d.Sessions.Insert(ctx, NewSession{ID: sessionID, TokenHash: tokenHash, UserID: user.ID, UserAgent: c.UserAgent, IP: c.IP}, s.now())
	})
	if err != nil {
		return LoginResult{User: domain.User{ID: user.ID}}, err
	}
	return LoginResult{User: user, SessionID: sessionID, Token: token}, nil
}

func required(field, v string) error {
	if v == "" {
		return domain.FieldErr(field, domain.CodeRequired)
	}
	return nil
}

func ipValue(ip netip.Addr) string {
	if !ip.IsValid() {
		return ""
	}
	ip = ip.Unmap()
	if ip.Is6() {
		ip = netip.PrefixFrom(ip, 64).Masked().Addr() // one client per /64, like the general limit
	}
	return ip.String()
}
