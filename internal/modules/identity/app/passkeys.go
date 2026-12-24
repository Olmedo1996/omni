package app

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// Passkeys (spec 0046, second part): a person adds them from the profile with the
// password, signs in with one without email nor password, or uses one as the second step.

var passkeyTotal = counter("omni.auth.passkey", "Passkey ceremonies by action (added, login, second_step, removed) and result.")

// PasskeyOptions is what the browser needs to start a ceremony: Options for
// navigator.credentials, Token to send back with its answer.
type PasskeyOptions struct {
	Token   string
	Options []byte
}

// webAuthnUserTx reads the person and their passkeys, in the transaction of ctx.
func (s *Service) webAuthnUserTx(ctx context.Context, userID uuid.UUID) (WebAuthnUser, error) {
	u, err := s.d.Users.GetByID(ctx, userID)
	if err != nil {
		return WebAuthnUser{}, err
	}
	pks, err := s.d.Passkeys.List(ctx, userID)
	if err != nil {
		return WebAuthnUser{}, err
	}
	return WebAuthnUser{ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Passkeys: pks}, nil
}

// storeCeremonyTx keeps the session of a ceremony for WebAuthnChallengeTTL and returns its token.
func (s *Service) storeCeremonyTx(ctx context.Context, userID uuid.UUID, purpose domain.WebAuthnPurpose, session []byte) (string, error) {
	token, hash, err := s.d.Random.New()
	if err != nil {
		return "", err
	}
	now := s.now()
	return token, s.d.Passkeys.InsertChallenge(ctx, NewWebAuthnChallenge{
		ID: s.d.IDs.New(), TokenHash: hash, UserID: userID, Purpose: purpose, Session: session,
		ExpiresAt: now.Add(domain.WebAuthnChallengeTTL),
	}, now)
}

// takeCeremony consumes the ceremony of token in its own transaction, so a wrong answer
// still spends it.
func (s *Service) takeCeremony(ctx context.Context, token string, purpose domain.WebAuthnPurpose) (WebAuthnChallenge, error) {
	if token == "" {
		return WebAuthnChallenge{}, domain.ErrPasskeyInvalid
	}
	var ch WebAuthnChallenge
	err := s.global(ctx, "passkey.take", func(ctx context.Context) error {
		var err error
		ch, err = s.d.Passkeys.TakeChallenge(ctx, s.d.Random.Hash(token), purpose, s.now())
		return err
	})
	return ch, err
}

func (s *Service) passkeysReady() error {
	if s.d.WebAuthn == nil || s.d.Passkeys == nil {
		return domain.ErrPasskeysUnavailable
	}
	return nil
}

// ---- the profile ----

// StartPasskeyRegistration checks the password and returns the options to create a
// passkey, excluding the ones the person has.
func (s *Service) StartPasskeyRegistration(ctx context.Context, a Authenticated, password string) (PasskeyOptions, error) {
	if err := s.passkeysReady(); err != nil {
		return PasskeyOptions{}, err
	}
	if err := s.limit(ctx, [2]string{PolicyMFAProfileUser, a.UserID.String()}); err != nil {
		return PasskeyOptions{}, err
	}
	if err := s.checkPassword(ctx, a.UserID, password); err != nil {
		return PasskeyOptions{}, err
	}
	var out PasskeyOptions
	err := s.global(ctx, "passkey.register.begin", func(ctx context.Context) error {
		u, err := s.webAuthnUserTx(ctx, a.UserID)
		if err != nil {
			return err
		}
		options, session, err := s.d.WebAuthn.BeginRegistration(u)
		if err != nil {
			return err
		}
		out.Options = options
		out.Token, err = s.storeCeremonyTx(ctx, a.UserID, domain.PurposeRegister, session)
		return err
	})
	return out, err
}

// AddPasskey verifies the browser's new credential and stores it with name (empty:
// DefaultPasskeyName). The person gets a notice by email.
func (s *Service) AddPasskey(ctx context.Context, a Authenticated, token string, response []byte, name string) (domain.Passkey, error) {
	if err := s.passkeysReady(); err != nil {
		return domain.Passkey{}, err
	}
	if err := s.limit(ctx, [2]string{PolicyMFAProfileUser, a.UserID.String()}); err != nil {
		return domain.Passkey{}, err
	}
	name, err := domain.PasskeyName(name)
	if err != nil {
		return domain.Passkey{}, err
	}
	ch, err := s.takeCeremony(ctx, token, domain.PurposeRegister)
	if err != nil {
		return domain.Passkey{}, err
	}
	if ch.UserID != a.UserID {
		return domain.Passkey{}, domain.ErrPasskeyInvalid
	}
	var out domain.Passkey
	err = s.global(ctx, "passkey.register.finish", func(ctx context.Context) error {
		u, err := s.webAuthnUserTx(ctx, a.UserID)
		if err != nil {
			return err
		}
		v, err := s.d.WebAuthn.FinishRegistration(u, ch.Session, response)
		if err != nil {
			return err
		}
		user, err := s.d.Users.GetByID(ctx, a.UserID)
		if err != nil {
			return err
		}
		now := s.now()
		p := NewPasskey{ID: s.d.IDs.New(), UserID: a.UserID, Name: name, VerifiedPasskey: v}
		if err := s.d.Passkeys.Insert(ctx, p, now); err != nil {
			return err
		}
		out = domain.Passkey{ID: p.ID, UserID: a.UserID, Name: name, CreatedAt: now, BackupEligible: v.BackupEligible, BackupState: v.BackupState}
		return s.d.Enqueuer.EnqueueEmail(ctx, EmailPasskeyAdded, user.ID, user.Locale)
	})
	s.passkeyResult(ctx, "added", err, a.UserID, a.SessionID, "")
	return out, err
}

// ListPasskeys lists the passkeys of the person, oldest first.
func (s *Service) ListPasskeys(ctx context.Context, a Authenticated) ([]domain.Passkey, error) {
	if s.d.Passkeys == nil {
		return nil, nil
	}
	var out []domain.Passkey
	err := s.global(ctx, "passkey.list", func(ctx context.Context) error {
		pks, err := s.d.Passkeys.List(ctx, a.UserID)
		for _, p := range pks {
			out = append(out, p.Passkey)
		}
		return err
	})
	return out, err
}

// RenamePasskey changes the name of one passkey of the person.
func (s *Service) RenamePasskey(ctx context.Context, a Authenticated, id uuid.UUID, name string) (domain.Passkey, error) {
	if err := s.passkeysReady(); err != nil {
		return domain.Passkey{}, err
	}
	name, err := domain.PasskeyName(name)
	if err != nil {
		return domain.Passkey{}, err
	}
	var out domain.Passkey
	err = s.global(ctx, "passkey.rename", func(ctx context.Context) error {
		out, err = s.d.Passkeys.Rename(ctx, a.UserID, id, name)
		return err
	})
	return out, err
}

// RemovePasskey deletes one passkey of the person after the password. A company that
// requires two steps keeps the last way to give them: domain.ErrLastFactor.
func (s *Service) RemovePasskey(ctx context.Context, a Authenticated, id uuid.UUID, password string) error {
	if err := s.passkeysReady(); err != nil {
		return err
	}
	if err := s.limit(ctx, [2]string{PolicyMFAProfileUser, a.UserID.String()}); err != nil {
		return err
	}
	if err := s.checkPassword(ctx, a.UserID, password); err != nil {
		return err
	}
	required, err := s.requiredBy(ctx, a.UserID)
	if err != nil {
		return err
	}
	err = s.global(ctx, "passkey.remove", func(ctx context.Context) error {
		// Two removals at once must not both see "another one is left".
		if err := s.d.Passkeys.LockUser(ctx, a.UserID); err != nil {
			return err
		}
		if len(required) > 0 {
			mfa, _, err := s.d.MFA.Get(ctx, a.UserID)
			if err != nil {
				return err
			}
			n, err := s.d.Passkeys.Count(ctx, a.UserID)
			if err != nil {
				return err
			}
			if !mfa.Enabled && n <= 1 {
				return domain.ErrLastFactor
			}
		}
		deleted, err := s.d.Passkeys.Delete(ctx, a.UserID, id)
		if err == nil && !deleted {
			err = domain.ErrPasskeyNotFound
		}
		return err
	})
	s.passkeyResult(ctx, "removed", err, a.UserID, a.SessionID, "")
	return err
}

// ---- signing in ----

// StartPasskeyLogin returns the options to ask the browser for a passkey: of anyone
// (sign-in without email) when mfaChallenge is empty, or of the person of a second step.
func (s *Service) StartPasskeyLogin(ctx context.Context, mfaChallenge string, c Client) (PasskeyOptions, error) {
	if err := s.passkeysReady(); err != nil {
		return PasskeyOptions{}, err
	}
	if err := s.limit(ctx, [2]string{PolicyMFAVerifyIP, ipValue(c.IP)}); err != nil {
		return PasskeyOptions{}, err
	}
	var out PasskeyOptions
	err := s.global(ctx, "passkey.login.begin", func(ctx context.Context) error {
		if mfaChallenge == "" {
			options, session, err := s.d.WebAuthn.BeginLogin(nil)
			if err != nil {
				return err
			}
			out.Options = options
			out.Token, err = s.storeCeremonyTx(ctx, uuid.Nil, domain.PurposeLogin, session)
			return err
		}
		ch, err := s.d.MFA.GetChallenge(ctx, s.d.Random.Hash(mfaChallenge), s.now())
		if err != nil {
			return err
		}
		if ch.Mode != domain.ChallengeVerify {
			return domain.ErrMFAChallengeExpired
		}
		u, err := s.webAuthnUserTx(ctx, ch.UserID)
		if err != nil {
			return err
		}
		if len(u.Passkeys) == 0 {
			return domain.ErrPasskeyNotFound
		}
		options, session, err := s.d.WebAuthn.BeginLogin(&u)
		if err != nil {
			return err
		}
		out.Options = options
		out.Token, err = s.storeCeremonyTx(ctx, ch.UserID, domain.PurposeSecondStep, session)
		return err
	})
	return out, err
}

// verifiedLogin is a passkey answer checked against its stored record.
type verifiedLogin struct {
	userID uuid.UUID
	record PasskeyRecord
	got    VerifiedPasskey
}

// verifyPasskeyLogin takes the ceremony of token and checks the answer. For a second step
// userID is the person of the login; uuid.Nil lets the passkey say who it is.
func (s *Service) verifyPasskeyLogin(ctx context.Context, token string, response []byte, purpose domain.WebAuthnPurpose, userID uuid.UUID) (verifiedLogin, error) {
	ch, err := s.takeCeremony(ctx, token, purpose)
	if err != nil {
		return verifiedLogin{}, err
	}
	if ch.UserID != userID {
		return verifiedLogin{}, domain.ErrPasskeyInvalid
	}
	var out verifiedLogin
	err = s.global(ctx, "passkey.login.verify", func(ctx context.Context) error {
		var who *WebAuthnUser
		if userID != uuid.Nil {
			u, err := s.webAuthnUserTx(ctx, userID)
			if err != nil {
				return err
			}
			who = &u
		}
		find := func(credentialID, userHandle []byte) (WebAuthnUser, error) {
			p, err := s.d.Passkeys.ByCredential(ctx, credentialID)
			if errors.Is(err, domain.ErrPasskeyNotFound) {
				return WebAuthnUser{}, domain.ErrPasskeyInvalid
			}
			if err != nil {
				return WebAuthnUser{}, err
			}
			owner, err := uuid.FromBytes(userHandle)
			if err != nil || owner != p.UserID {
				return WebAuthnUser{}, domain.ErrPasskeyInvalid
			}
			u, err := s.d.Users.GetByID(ctx, p.UserID)
			if err != nil {
				return WebAuthnUser{}, err
			}
			return WebAuthnUser{ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Passkeys: []PasskeyRecord{p}}, nil
		}
		id, got, err := s.d.WebAuthn.FinishLogin(who, ch.Session, response, find)
		if err != nil {
			return err
		}
		p, err := s.d.Passkeys.ByCredential(ctx, got.CredentialID)
		if err != nil {
			return err
		}
		if p.UserID != id {
			return domain.ErrPasskeyInvalid
		}
		out = verifiedLogin{userID: id, record: p, got: got}
		return nil
	})
	if errors.Is(err, domain.ErrPasskeyNotFound) || errors.Is(err, domain.ErrUserNotFound) {
		err = domain.ErrPasskeyInvalid
	}
	if err != nil {
		return verifiedLogin{}, err
	}
	if !domain.SignCountOK(out.record.SignCount, out.got.SignCount) {
		// Possibly a copy of the passkey: refused, recorded and the owner warned.
		s.warnClone(ctx, out.userID)
		return out, domain.ErrPasskeyCloned
	}
	return out, nil
}

// warnClone enqueues the notice of a passkey whose counter went back.
func (s *Service) warnClone(ctx context.Context, userID uuid.UUID) {
	err := s.global(ctx, "passkey.clone_notice", func(ctx context.Context) error {
		u, err := s.d.Users.GetByID(ctx, userID)
		if err != nil {
			return err
		}
		return s.d.Enqueuer.EnqueueEmail(ctx, EmailPasskeyRejected, u.ID, u.Locale)
	})
	if err != nil {
		s.d.Logger.WarnContext(ctx, "passkey clone notice not enqueued", "err", err)
	}
}

// usePasskeyTx stores the counter of a verified answer, in the transaction of ctx: of two
// answers with the same signature only one passes.
func (s *Service) usePasskeyTx(ctx context.Context, v verifiedLogin) error {
	ok, err := s.d.Passkeys.Use(ctx, v.record.ID, v.record.SignCount, v.got.SignCount, v.got.BackupState, s.now())
	if err == nil && !ok {
		err = domain.ErrPasskeyInvalid
	}
	return err
}

// LoginPasskey opens a session with a passkey, without email nor password (spec 0046 §4
// "Entrar con una passkey"). It counts as two steps.
//
// Errors: domain.ErrPasskeyInvalid (401, also for a counter that went back),
// domain.ErrUserVerificationRequired (422), domain.ErrEmailNotVerified (403),
// *domain.RateLimitedError (429).
func (s *Service) LoginPasskey(ctx context.Context, token string, response []byte, c Client) (LoginResult, error) {
	res, err := s.loginPasskey(ctx, token, response, c)
	s.passkeyResult(ctx, "login", err, res.User.ID, res.SessionID, IPKey(s.d.LogKey, c.IP))
	if errors.Is(err, domain.ErrPasskeyCloned) {
		err = domain.ErrPasskeyInvalid
	}
	return res, err
}

func (s *Service) loginPasskey(ctx context.Context, token string, response []byte, c Client) (LoginResult, error) {
	if err := s.passkeysReady(); err != nil {
		return LoginResult{}, err
	}
	if err := s.limit(ctx, [2]string{PolicyLoginIP, ipValue(c.IP)}); err != nil {
		return LoginResult{}, err
	}
	v, err := s.verifyPasskeyLogin(ctx, token, response, domain.PurposeLogin, uuid.Nil)
	if err != nil {
		return LoginResult{User: domain.User{ID: v.userID}}, err
	}
	sessionToken, tokenHash, err := s.d.Random.New()
	if err != nil {
		return LoginResult{}, err
	}
	sessionID := s.d.IDs.New()
	var user domain.User
	err = s.global(ctx, "passkey.login.session", func(ctx context.Context) error {
		var err error
		if user, err = s.d.Users.GetByID(ctx, v.userID); err != nil {
			return err
		}
		if !user.EmailVerified {
			return domain.ErrEmailNotVerified
		}
		if err := s.usePasskeyTx(ctx, v); err != nil {
			return err
		}
		return s.d.Sessions.Insert(ctx, NewSession{ID: sessionID, TokenHash: tokenHash, UserID: user.ID, UserAgent: c.UserAgent, IP: c.IP}, s.now())
	})
	if errors.Is(err, domain.ErrUserNotFound) {
		err = domain.ErrPasskeyInvalid
	}
	if err != nil {
		return LoginResult{User: domain.User{ID: v.userID}}, err
	}
	return LoginResult{User: user, SessionID: sessionID, Token: sessionToken}, nil
}

// passkeyResult counts a ceremony and writes it to the security log.
func (s *Service) passkeyResult(ctx context.Context, action string, err error, userID, sessionID uuid.UUID, ip string) {
	result := "ok"
	switch {
	case errors.Is(err, domain.ErrPasskeyCloned):
		result = "counter_went_back"
	case errors.Is(err, domain.ErrPasskeyInvalid):
		result = "invalid"
	case errors.Is(err, domain.ErrUserVerificationRequired):
		result = "no_user_verification"
	case errors.Is(err, domain.ErrLastFactor):
		result = "last_factor"
	case errors.Is(err, domain.ErrInvalidCredentials):
		result = "invalid_credentials"
	case errors.Is(err, domain.ErrEmailNotVerified):
		result = "email_not_verified"
	case errors.As(err, new(*domain.RateLimitedError)):
		result = "rate_limited"
	case err != nil:
		result = "error"
	}
	count(ctx, passkeyTotal, attribute.String("action", action), attribute.String("result", result))
	s.securityEvent(ctx, "passkey_"+action, result, userID, sessionID, ip)
}
