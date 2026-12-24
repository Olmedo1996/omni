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
	// Device is the secret of the remembered-device cookie, if the browser has one, and
	// Remember says that the person asked at the second step to remember this browser
	// (spec 0046).
	Device   string
	Remember bool
}

// LoginResult is a new session: give Token to the browser in the session cookie. When
// Challenge is set there is no session yet: the person has two-step sign-in on, or a
// company of theirs requires it, and the second step (LoginMFA) opens it (spec 0036).
type LoginResult struct {
	User      domain.User
	SessionID uuid.UUID
	Token     string
	Challenge string
	Mode      domain.ChallengeMode
	// TrustedDevice says that a remembered device skipped the second step (spec 0046).
	TrustedDevice bool
	// DeviceToken is a new remembered-device secret to give the browser in its cookie;
	// ForgetDevice says to delete the cookie the browser sent, which no longer counts.
	DeviceToken  string
	ForgetDevice bool
	// HasApp and HasPasskey say which second steps a challenge in mode verify accepts
	// (spec 0046): a person with only passkeys has no code to type.
	HasApp     bool
	HasPasskey bool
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
	case res.Challenge != "":
		result = "mfa_required"
	}
	count(ctx, loginTotal, attribute.String("result", result))
	s.securityEvent(ctx, "login", result, res.User.ID, res.SessionID, IPKey(s.d.LogKey, c.IP))
	if res.TrustedDevice {
		count(ctx, trustedDeviceTotal, attribute.String("result", "used"))
		s.securityEvent(ctx, "trusted_device", "used", res.User.ID, res.SessionID, IPKey(s.d.LogKey, c.IP))
	}
	return res, err
}

// errHashChanged: the password hash changed between the check and the session insert.
var errHashChanged = errors.New("identity: password hash changed during login")

func (s *Service) login(ctx context.Context, rawEmail, password string, c Client) (LoginResult, error) {
	email, err := domain.NormalizeEmail(rawEmail)
	if err := domain.Collect(err, required("password", password)); err != nil {
		return LoginResult{}, err
	}
	if err := s.limit(ctx, [2]string{PolicyLoginEmail, email}, [2]string{PolicyLoginIP, ipValue(c.IP)}); err != nil {
		return LoginResult{}, err
	}
	res, err := s.attemptLogin(ctx, email, password, c)
	if errors.Is(err, errHashChanged) {
		// Usually a simultaneous login rehashed the same password: check once more against
		// the new hash. After a reset the old password fails this second check.
		res, err = s.attemptLogin(ctx, email, password, c)
	}
	if errors.Is(err, errHashChanged) {
		err = domain.ErrInvalidCredentials
	}
	return res, err
}

func (s *Service) attemptLogin(ctx context.Context, email, password string, c Client) (LoginResult, error) {
	var user domain.User
	var ident LocalIdentity
	var mfa MFARecord
	passkeys := 0
	err := s.global(ctx, "login.read", func(ctx context.Context) error {
		var err error
		if user, err = s.d.Users.GetByEmail(ctx, email); err != nil {
			return err
		}
		if ident, err = s.d.Identities.GetLocal(ctx, user.ID); err != nil {
			return err
		}
		if mfa, _, err = s.d.MFA.Get(ctx, user.ID); err != nil {
			return err
		}
		if s.d.Passkeys != nil {
			passkeys, err = s.d.Passkeys.Count(ctx, user.ID)
		}
		return err
	})
	if errors.Is(err, domain.ErrUserNotFound) {
		// Same work as a real check, so the answer time does not reveal the account.
		_, _, _ = s.d.Hasher.Verify(ctx, password, s.d.DummyHash())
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

	// Spec 0036: with two-step sign-in on, or a company that requires it, the password only
	// opens the second step.
	var mode domain.ChallengeMode
	if mfa.Enabled || passkeys > 0 {
		mode = domain.ChallengeVerify
	} else {
		required, err := s.requiredBy(ctx, user.ID)
		if err != nil {
			return LoginResult{User: domain.User{ID: user.ID}}, err
		}
		if len(required) > 0 {
			mode = domain.ChallengeEnroll
		}
	}
	// Spec 0046: a remembered device of this person skips the second step, never the
	// enrolment a company requires.
	var device domain.TrustedDevice
	forget := false
	if mode == domain.ChallengeVerify && c.Device != "" {
		d, err := s.findDevice(ctx, c.Device)
		switch {
		case err == nil && d.UserID == user.ID:
			device, mode = d, ""
		case err == nil || errors.Is(err, domain.ErrDeviceNotFound):
			forget = true
		default:
			return LoginResult{User: domain.User{ID: user.ID}}, err
		}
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
	challenge := ""
	err = s.global(ctx, "login.session", func(ctx context.Context) error {
		// Waits for a reset in progress and sees its commit: a password replaced since
		// it was checked never gets a session (spec 0003 §6).
		current, err := s.d.Identities.LockLocal(ctx, user.ID)
		if err != nil {
			return err
		}
		if current != ident.PasswordHash {
			return errHashChanged
		}
		if mode != "" {
			// The rehash below keeps the same password, so the challenge is bound to the hash
			// that will be stored: the new one when there is a rehash.
			bound := ident.PasswordHash
			if newHash != "" {
				bound = newHash
			}
			challenge, err = s.startChallengeTx(ctx, user.ID, bound, mode, c)
			return err
		}
		if device.ID != uuid.Nil {
			if err := s.d.MFA.TouchDevice(ctx, device.ID, s.now()); err != nil {
				return err
			}
		}
		return s.d.Sessions.Insert(ctx, NewSession{ID: sessionID, TokenHash: tokenHash, UserID: user.ID, UserAgent: c.UserAgent, IP: c.IP}, s.now())
	})
	if err != nil {
		return LoginResult{User: domain.User{ID: user.ID}}, err
	}
	if newHash != "" {
		// Own transaction, after the session: updating inside the one that holds FOR SHARE
		// deadlocks two simultaneous logins (both share-lock, then both want the row).
		// Conditional on the old hash, so it never undoes a reset; the loser changes 0 rows.
		if err := s.global(ctx, "login.rehash", func(ctx context.Context) error {
			_, err := s.d.Identities.Rehash(ctx, user.ID, ident.PasswordHash, newHash, s.now())
			return err
		}); err != nil {
			s.d.Logger.WarnContext(ctx, "password rehash failed; the next login retries", "err", err)
		}
	}
	if mode != "" {
		return LoginResult{User: user, Challenge: challenge, Mode: mode, ForgetDevice: forget, HasApp: mfa.Enabled, HasPasskey: passkeys > 0}, nil
	}
	return LoginResult{User: user, SessionID: sessionID, Token: token, TrustedDevice: device.ID != uuid.Nil}, nil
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
