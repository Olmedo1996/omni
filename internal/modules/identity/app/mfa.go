package app

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// Counters of spec 0036 §10.
var (
	mfaChallengeTotal  = counter("omni.auth.mfa_challenge", "Second steps of a login by result.")
	mfaBackupUsedTotal = counter("omni.auth.mfa_backup_code_used", "Backup codes used.")
	mfaEnrollTotal     = counter("omni.auth.mfa_enrollment", "Two-step sign-in enabled, by source.")
)

// ErrMFAUnavailable means there is no keyring to seal secrets (a process built without one).
var ErrMFAUnavailable = errors.New("identity: two-step sign-in unavailable")

// SetKeyring installs the keyring that seals the secrets (a nil interface stays nil).
func (s *Service) SetKeyring(k Keyring) { s.d.Keyring = k }

// SetMFAPolicy installs the companies' requirement (the sso module). Call it at boot.
func (s *Service) SetMFAPolicy(p MFAPolicy) { s.d.MFAPolicy = p }

// requiredBy returns the companies of userID that require two-step sign-in. Outside any
// transaction (the policy opens its own).
func (s *Service) requiredBy(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	if s.d.MFAPolicy == nil {
		return nil, nil
	}
	return s.d.MFAPolicy(ctx, userID)
}

func mfaAAD(userID uuid.UUID) []byte { return []byte("identity.mfa_totp:" + userID.String()) }

func (s *Service) openSecret(r MFARecord) ([]byte, error) {
	if s.d.Keyring == nil {
		return nil, ErrMFAUnavailable
	}
	secret, err := s.d.Keyring.Open(r.SecretCiphertext, mfaAAD(r.UserID), r.SecretKeyID)
	if err != nil {
		return nil, fmt.Errorf("identity: open mfa secret: %w", err)
	}
	return secret, nil
}

// MFAStatus returns whether the person has it on, how many backup codes are left and
// which of their companies require it.
func (s *Service) MFAStatus(ctx context.Context, a Authenticated) (domain.MFAStatus, error) {
	var st domain.MFAStatus
	err := s.global(ctx, "mfa.status", func(ctx context.Context) error {
		r, ok, err := s.d.MFA.Get(ctx, a.UserID)
		if err != nil || !ok {
			return err
		}
		st.Enabled, st.Pending = r.Enabled, !r.Enabled
		if r.Enabled {
			st.BackupCodesLeft, err = s.d.MFA.CountBackupCodes(ctx, a.UserID)
		}
		return err
	})
	if err == nil && s.d.Passkeys != nil {
		err = s.global(ctx, "mfa.status.passkeys", func(ctx context.Context) (err error) {
			st.Passkeys, err = s.d.Passkeys.Count(ctx, a.UserID)
			return err
		})
	}
	if err != nil {
		return st, err
	}
	req, err := s.requiredBy(ctx, a.UserID)
	for _, id := range req {
		st.RequiredBy = append(st.RequiredBy, id.String())
	}
	return st, err
}

// checkPassword verifies the person's password; domain.ErrInvalidCredentials when it is
// wrong or the person has none (signs in through a provider).
func (s *Service) checkPassword(ctx context.Context, userID uuid.UUID, password string) error {
	if password == "" {
		return domain.FieldErr("password", domain.CodeRequired)
	}
	var ident LocalIdentity
	err := s.global(ctx, "mfa.password", func(ctx context.Context) error {
		var err error
		ident, err = s.d.Identities.GetLocal(ctx, userID)
		return err
	})
	if errors.Is(err, domain.ErrUserNotFound) {
		return domain.ErrInvalidCredentials
	}
	if err != nil {
		return err
	}
	ok, _, err := s.d.Hasher.Verify(ctx, password, ident.PasswordHash)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrInvalidCredentials
	}
	return nil
}

// newSetup makes a pending secret for userID and returns what the app needs. The secret
// replaces a pending one; domain.ErrMFAAlreadyEnabled if the person has it on.
func (s *Service) newSetup(ctx context.Context, userID uuid.UUID) (domain.MFASetup, error) {
	if s.d.Keyring == nil {
		return domain.MFASetup{}, ErrMFAUnavailable
	}
	secret, err := domain.NewTOTPSecret()
	if err != nil {
		return domain.MFASetup{}, err
	}
	blob, keyID, err := s.d.Keyring.Seal(secret, mfaAAD(userID))
	if err != nil {
		return domain.MFASetup{}, fmt.Errorf("identity: seal mfa secret: %w", err)
	}
	var user domain.User
	err = s.global(ctx, "mfa.setup", func(ctx context.Context) error {
		var err error
		if user, err = s.d.Users.GetByID(ctx, userID); err != nil {
			return err
		}
		stored, err := s.d.MFA.UpsertPending(ctx, userID, blob, keyID, s.now())
		if err == nil && !stored {
			return domain.ErrMFAAlreadyEnabled
		}
		return err
	})
	if err != nil {
		return domain.MFASetup{}, err
	}
	link := domain.OTPAuthURL(secret, user.Email)
	setup := domain.MFASetup{OTPAuthURL: link, Secret: domain.SecretText(secret)}
	if s.d.QR != nil {
		if setup.QRSVG, err = s.d.QR(link); err != nil {
			return domain.MFASetup{}, err
		}
	}
	return setup, nil
}

// StartMFA checks the password and makes a pending secret (spec 0036 §4 "activar").
func (s *Service) StartMFA(ctx context.Context, a Authenticated, password string) (domain.MFASetup, error) {
	if err := s.limit(ctx, [2]string{PolicyMFAProfileUser, a.UserID.String()}); err != nil {
		return domain.MFASetup{}, err
	}
	if err := s.checkPassword(ctx, a.UserID, password); err != nil {
		return domain.MFASetup{}, err
	}
	return s.newSetup(ctx, a.UserID)
}

// matchPending returns the step a code matches for the pending secret of userID.
func (s *Service) matchCode(ctx context.Context, userID uuid.UUID, code string, wantEnabled bool) (int64, error) {
	var r MFARecord
	err := s.global(ctx, "mfa.read", func(ctx context.Context) error {
		var ok bool
		var err error
		r, ok, err = s.d.MFA.Get(ctx, userID)
		switch {
		case err != nil:
			return err
		case !ok && wantEnabled:
			return domain.ErrMFANotEnabled
		case !ok:
			return domain.ErrMFANotPending
		case r.Enabled && !wantEnabled:
			return domain.ErrMFAAlreadyEnabled
		case !r.Enabled && wantEnabled:
			return domain.ErrMFANotEnabled
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	secret, err := s.openSecret(r)
	if err != nil {
		return 0, err
	}
	step, ok := domain.MatchTOTP(secret, code, s.now())
	if !ok {
		return 0, domain.ErrInvalidMFACode
	}
	return step, nil
}

// newBackupCodes makes the codes to show and stores their hashes for userID.
func (s *Service) storeBackupCodes(ctx context.Context, userID uuid.UUID) ([]string, error) {
	codes, err := domain.NewBackupCodes()
	if err != nil {
		return nil, err
	}
	hashes := make([][]byte, len(codes))
	ids := make([]uuid.UUID, len(codes))
	for i, c := range codes {
		n, _ := domain.NormalizeBackupCode(c)
		hashes[i] = domain.HashBackupCode(userID, n)
		ids[i] = s.d.IDs.New()
	}
	return codes, s.d.MFA.ReplaceBackupCodes(ctx, userID, hashes, ids, s.now())
}

// enable confirms the pending secret with the code of step, stores new backup codes and
// enqueues the notice, in the transaction of ctx.
func (s *Service) enableTx(ctx context.Context, user domain.User, step int64) ([]string, error) {
	now := s.now()
	used, err := s.d.MFA.UseStep(ctx, user.ID, step, false, now)
	if err != nil {
		return nil, err
	}
	if !used {
		return nil, domain.ErrInvalidMFACode
	}
	enabled, err := s.d.MFA.Enable(ctx, user.ID, now)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, domain.ErrMFANotPending
	}
	codes, err := s.storeBackupCodes(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if err := s.d.MFA.DeleteUserChallenges(ctx, user.ID); err != nil {
		return nil, err
	}
	return codes, s.d.Enqueuer.EnqueueEmail(ctx, EmailMFAEnabled, user.ID, user.Locale)
}

// VerifyMFA confirms the pending setup with a code of the app: two-step sign-in is on, the
// other sessions are closed and the backup codes are returned, once.
func (s *Service) VerifyMFA(ctx context.Context, a Authenticated, code string) ([]string, error) {
	if err := s.limit(ctx, [2]string{PolicyMFAProfileUser, a.UserID.String()}); err != nil {
		return nil, err
	}
	step, err := s.matchCode(ctx, a.UserID, code, false)
	if err != nil {
		return nil, err
	}
	var codes []string
	err = s.global(ctx, "mfa.verify", func(ctx context.Context) error {
		user, err := s.d.Users.GetByID(ctx, a.UserID)
		if err != nil {
			return err
		}
		if codes, err = s.enableTx(ctx, user, step); err != nil {
			return err
		}
		return s.d.Sessions.RevokeAllExcept(ctx, a.UserID, a.SessionID, s.now())
	})
	if err != nil {
		return nil, err
	}
	count(ctx, mfaEnrollTotal, attribute.String("source", "profile"))
	s.securityEvent(ctx, "mfa_enabled", "ok", a.UserID, a.SessionID, "")
	return codes, nil
}

// useFactorTx spends an app code (its step) or a backup code of an enabled person, in the
// transaction of ctx. backup reports whether a backup code was used.
func (s *Service) useFactorTx(ctx context.Context, userID uuid.UUID, step int64, backupHash []byte) (backup bool, err error) {
	now := s.now()
	if backupHash != nil {
		ok, err := s.d.MFA.UseBackupCode(ctx, userID, backupHash, now)
		if err == nil && !ok {
			err = domain.ErrInvalidMFACode
		}
		return true, err
	}
	ok, err := s.d.MFA.UseStep(ctx, userID, step, true, now)
	if err == nil && !ok {
		err = domain.ErrInvalidMFACode
	}
	return false, err
}

// checkFactor turns what the person typed into what useFactorTx spends: the step of an app
// code or the hash of a backup code.
func (s *Service) checkFactor(ctx context.Context, userID uuid.UUID, code, backupCode string) (int64, []byte, error) {
	if backupCode != "" {
		n, ok := domain.NormalizeBackupCode(backupCode)
		if !ok {
			return 0, nil, domain.ErrInvalidMFACode
		}
		// The record must be enabled for a backup code to count.
		var r MFARecord
		err := s.global(ctx, "mfa.read", func(ctx context.Context) error {
			var found bool
			var err error
			r, found, err = s.d.MFA.Get(ctx, userID)
			if err == nil && (!found || !r.Enabled) {
				err = domain.ErrMFANotEnabled
			}
			return err
		})
		return 0, domain.HashBackupCode(userID, n), err
	}
	if code == "" {
		return 0, nil, domain.FieldErr("code", domain.CodeRequired)
	}
	step, err := s.matchCode(ctx, userID, code, true)
	return step, nil, err
}

// DisableMFA turns two-step sign-in off with the password and a code (of the app or a
// backup one). domain.ErrMFARequiredByTenant when a company of the person requires it.
func (s *Service) DisableMFA(ctx context.Context, a Authenticated, password, code, backupCode string) error {
	if err := s.limit(ctx, [2]string{PolicyMFAProfileUser, a.UserID.String()}); err != nil {
		return err
	}
	if err := s.checkPassword(ctx, a.UserID, password); err != nil {
		return err
	}
	req, err := s.requiredBy(ctx, a.UserID)
	if err != nil {
		return err
	}
	if len(req) > 0 {
		// Spec 0046: a passkey also gives the two steps a company requires.
		n := 0
		if s.d.Passkeys != nil {
			err = s.global(ctx, "mfa.disable.passkeys", func(ctx context.Context) (err error) {
				n, err = s.d.Passkeys.Count(ctx, a.UserID)
				return err
			})
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrMFARequiredByTenant
		}
	}
	step, backupHash, err := s.checkFactor(ctx, a.UserID, code, backupCode)
	if err != nil {
		return err
	}
	err = s.global(ctx, "mfa.disable", func(ctx context.Context) error {
		if _, err := s.useFactorTx(ctx, a.UserID, step, backupHash); err != nil {
			return err
		}
		user, err := s.d.Users.GetByID(ctx, a.UserID)
		if err != nil {
			return err
		}
		if _, err := s.d.MFA.Delete(ctx, a.UserID); err != nil {
			return err
		}
		if err := s.d.Sessions.RevokeAllExcept(ctx, a.UserID, a.SessionID, s.now()); err != nil {
			return err
		}
		return s.d.Enqueuer.EnqueueEmail(ctx, EmailMFADisabled, user.ID, user.Locale)
	})
	if err == nil {
		s.securityEvent(ctx, "mfa_disabled", "ok", a.UserID, a.SessionID, "")
	}
	return err
}

// RegenerateBackupCodes replaces the backup codes after a code of the app.
func (s *Service) RegenerateBackupCodes(ctx context.Context, a Authenticated, code string) ([]string, error) {
	if err := s.limit(ctx, [2]string{PolicyMFAProfileUser, a.UserID.String()}); err != nil {
		return nil, err
	}
	step, err := s.matchCode(ctx, a.UserID, code, true)
	if err != nil {
		return nil, err
	}
	var codes []string
	err = s.global(ctx, "mfa.backup_codes", func(ctx context.Context) error {
		if _, err := s.useFactorTx(ctx, a.UserID, step, nil); err != nil {
			return err
		}
		var err error
		codes, err = s.storeBackupCodes(ctx, a.UserID)
		return err
	})
	if err == nil {
		s.securityEvent(ctx, "mfa_backup_codes", "ok", a.UserID, a.SessionID, "")
	}
	return codes, err
}

// ---- the second step of a login ----

// startChallenge stores a challenge for user, bound to the password hash it was checked
// against, in the transaction of ctx. Returns the token to give the browser.
func (s *Service) startChallengeTx(ctx context.Context, userID uuid.UUID, passwordHash string, mode domain.ChallengeMode, c Client) (string, error) {
	token, hash, err := s.d.Random.New()
	if err != nil {
		return "", err
	}
	now := s.now()
	return token, s.d.MFA.InsertChallenge(ctx, NewMFAChallenge{
		TokenHash: hash, UserID: userID, Mode: mode, PasswordFingerprint: domain.PasswordFingerprint(passwordHash),
		UserAgent: domain.CutUserAgent(c.UserAgent), IP: c.IP, ExpiresAt: now.Add(domain.ChallengeTTL),
	}, now)
}

// StartMFAEnrollment returns the QR of a login that a company requires two-step sign-in
// for (mode enroll), without spending a try.
func (s *Service) StartMFAEnrollment(ctx context.Context, challenge string, c Client) (domain.MFASetup, error) {
	if err := s.limit(ctx, [2]string{PolicyMFAVerifyIP, ipValue(c.IP)}); err != nil {
		return domain.MFASetup{}, err
	}
	if challenge == "" {
		return domain.MFASetup{}, domain.ErrMFAChallengeExpired
	}
	var ch MFAChallenge
	err := s.global(ctx, "mfa.enroll.read", func(ctx context.Context) error {
		var err error
		ch, err = s.d.MFA.GetChallenge(ctx, s.d.Random.Hash(challenge), s.now())
		if err == nil && ch.Mode != domain.ChallengeEnroll {
			err = domain.ErrMFAChallengeExpired
		}
		return err
	})
	if err != nil {
		return domain.MFASetup{}, err
	}
	return s.newSetup(ctx, ch.UserID)
}

// LoginMFAResult is a session opened by the second step; BackupCodes are set when the
// step was a setup a company required (shown once).
type LoginMFAResult struct {
	LoginResult
	BackupCodes []string
}

// LoginMFA finishes a login with the code of the app or a backup code (spec 0036 §4).
//
// Errors: domain.ErrMFAChallengeExpired (401: sign in again), domain.ErrInvalidMFACode
// (401), *domain.RateLimitedError (429).
func (s *Service) LoginMFA(ctx context.Context, challenge, code, backupCode string, c Client) (LoginMFAResult, error) {
	return s.finishLoginMFA(ctx, challenge, mfaAnswer{code: code, backupCode: backupCode}, c)
}

// LoginMFAPasskey finishes a login with a passkey of the person (spec 0046): token and
// response are the ceremony StartPasskeyLogin began for this challenge and the browser's
// answer. Errors as LoginMFA, plus domain.ErrPasskeyInvalid (401) and
// domain.ErrUserVerificationRequired (422).
func (s *Service) LoginMFAPasskey(ctx context.Context, challenge, token string, response []byte, c Client) (LoginMFAResult, error) {
	res, err := s.finishLoginMFA(ctx, challenge, mfaAnswer{passkeyToken: token, passkeyResponse: response}, c)
	if errors.Is(err, domain.ErrPasskeyCloned) {
		err = domain.ErrPasskeyInvalid
	}
	return res, err
}

// mfaAnswer is what the person gave at the second step: a code of the app, a backup code
// or a passkey.
type mfaAnswer struct {
	code, backupCode string
	passkeyToken     string
	passkeyResponse  []byte
}

func (a mfaAnswer) passkey() bool { return a.passkeyToken != "" || a.passkeyResponse != nil }

func (s *Service) finishLoginMFA(ctx context.Context, challenge string, ans mfaAnswer, c Client) (LoginMFAResult, error) {
	res, err := s.loginMFA(ctx, challenge, ans, c)
	result := "ok"
	switch {
	case errors.Is(err, domain.ErrPasskeyCloned):
		result = "passkey_counter_went_back"
	case errors.Is(err, domain.ErrPasskeyInvalid), errors.Is(err, domain.ErrUserVerificationRequired):
		result = "passkey_invalid"
	case errors.Is(err, domain.ErrMFAChallengeExpired):
		result = "expired"
	case errors.Is(err, domain.ErrInvalidMFACode):
		result = "wrong_code"
	case errors.As(err, new(*domain.RateLimitedError)):
		result = "rate_limited"
	case err != nil:
		result = "error"
	}
	count(ctx, mfaChallengeTotal, attribute.String("result", result))
	s.securityEvent(ctx, "login_mfa", result, res.User.ID, res.SessionID, IPKey(s.d.LogKey, c.IP))
	return res, err
}

func (s *Service) loginMFA(ctx context.Context, challenge string, ans mfaAnswer, c Client) (LoginMFAResult, error) {
	if err := s.limit(ctx, [2]string{PolicyMFAVerifyIP, ipValue(c.IP)}); err != nil {
		return LoginMFAResult{}, err
	}
	if challenge == "" {
		return LoginMFAResult{}, domain.ErrMFAChallengeExpired
	}
	hash := s.d.Random.Hash(challenge)
	// The try is counted in its own transaction, so a wrong code still spends it.
	var ch MFAChallenge
	err := s.global(ctx, "login.mfa.try", func(ctx context.Context) error {
		var err error
		ch, err = s.d.MFA.SpendChallenge(ctx, hash, s.now())
		return err
	})
	if err != nil {
		return LoginMFAResult{}, err
	}
	enroll := ch.Mode == domain.ChallengeEnroll
	var step int64
	var backupHash []byte
	var pk verifiedLogin
	switch {
	case ans.passkey() && enroll:
		// Nothing to check a passkey against: the person has no second step yet.
		err = domain.ErrPasskeyInvalid
	case ans.passkey():
		if err = s.passkeysReady(); err == nil {
			pk, err = s.verifyPasskeyLogin(ctx, ans.passkeyToken, ans.passkeyResponse, domain.PurposeSecondStep, ch.UserID)
		}
	case enroll:
		if ans.code == "" {
			return LoginMFAResult{}, domain.FieldErr("code", domain.CodeRequired)
		}
		step, err = s.matchCode(ctx, ch.UserID, ans.code, false)
	default:
		step, backupHash, err = s.checkFactor(ctx, ch.UserID, ans.code, ans.backupCode)
	}
	if errors.Is(err, domain.ErrMFANotPending) || errors.Is(err, domain.ErrMFANotEnabled) || errors.Is(err, domain.ErrMFAAlreadyEnabled) {
		err = domain.ErrMFAChallengeExpired // the state changed since the password: start over
	}
	if err != nil {
		return LoginMFAResult{User: domain.User{ID: ch.UserID}}, err
	}

	token, tokenHash, err := s.d.Random.New()
	if err != nil {
		return LoginMFAResult{}, err
	}
	sessionID := s.d.IDs.New()
	var out LoginMFAResult
	var user domain.User
	usedBackup := false
	err = s.global(ctx, "login.mfa.session", func(ctx context.Context) error {
		// Waits for a reset in progress, like the password step: a password replaced since
		// the challenge was made never gets a session.
		current, err := s.d.Identities.LockLocal(ctx, ch.UserID)
		if errors.Is(err, domain.ErrUserNotFound) {
			return domain.ErrMFAChallengeExpired
		}
		if err != nil {
			return err
		}
		if !slices.Equal(domain.PasswordFingerprint(current), ch.PasswordFingerprint) {
			return domain.ErrMFAChallengeExpired
		}
		// Consumed first: of two right codes at once only one deletes it (and enabling deletes
		// the person's other challenges).
		deleted, err := s.d.MFA.DeleteChallenge(ctx, hash)
		if err != nil {
			return err
		}
		if !deleted {
			return domain.ErrMFAChallengeExpired
		}
		if user, err = s.d.Users.GetByID(ctx, ch.UserID); err != nil {
			return err
		}
		switch {
		case enroll:
			if out.BackupCodes, err = s.enableTx(ctx, user, step); err != nil {
				return err
			}
		case ans.passkey():
			if err := s.usePasskeyTx(ctx, pk); err != nil {
				return err
			}
		default:
			if usedBackup, err = s.useFactorTx(ctx, ch.UserID, step, backupHash); err != nil {
				return err
			}
			if usedBackup {
				if err := s.d.Enqueuer.EnqueueEmail(ctx, EmailMFABackupCodeUsed, user.ID, user.Locale); err != nil {
					return err
				}
			}
		}
		if c.Remember {
			if out.DeviceToken, err = s.rememberDeviceTx(ctx, user.ID, c.UserAgent); err != nil {
				return err
			}
		}
		return s.d.Sessions.Insert(ctx, NewSession{ID: sessionID, TokenHash: tokenHash, UserID: user.ID, UserAgent: c.UserAgent, IP: c.IP}, s.now())
	})
	if err != nil {
		return LoginMFAResult{User: domain.User{ID: ch.UserID}}, err
	}
	if out.DeviceToken != "" {
		count(ctx, trustedDeviceTotal, attribute.String("result", "remembered"))
		s.securityEvent(ctx, "trusted_device", "remembered", user.ID, sessionID, IPKey(s.d.LogKey, c.IP))
	}
	if usedBackup {
		count(ctx, mfaBackupUsedTotal)
	}
	if enroll {
		count(ctx, mfaEnrollTotal, attribute.String("source", "enforced"))
	}
	out.LoginResult = LoginResult{User: user, SessionID: sessionID, Token: token, DeviceToken: out.DeviceToken}
	return out, nil
}

// ---- for admins, the operator and other modules ----

// ResetMFATx turns two-step sign-in off for userID and closes every session of theirs, in
// the transaction of ctx (an admin, spec 0036 §15 P6). false if they had none.
func (s *Service) ResetMFATx(ctx context.Context, userID uuid.UUID) (bool, error) {
	user, err := s.d.Users.GetByID(ctx, userID)
	if err != nil {
		return false, err
	}
	had, err := s.d.MFA.Delete(ctx, userID)
	if err != nil {
		return false, err
	}
	if s.d.Passkeys != nil {
		// Spec 0046 §5: a reset also removes the passkeys.
		n, err := s.d.Passkeys.DeleteAll(ctx, userID)
		if err != nil {
			return false, err
		}
		had = had || n > 0
	}
	if !had {
		return false, nil
	}
	if err := s.d.Sessions.RevokeAllExcept(ctx, userID, uuid.Nil, s.now()); err != nil {
		return false, err
	}
	if err := s.d.Enqueuer.EnqueueEmail(ctx, EmailMFAReset, user.ID, user.Locale); err != nil {
		return false, err
	}
	s.securityEvent(ctx, "mfa_reset", "ok", userID, uuid.Nil, "")
	return true, nil
}

// ResetMFA is ResetMFATx in its own global transaction: the notice job is global, so it
// cannot be enqueued inside a company's transaction.
func (s *Service) ResetMFA(ctx context.Context, userID uuid.UUID) (bool, error) {
	var had bool
	err := s.global(ctx, "mfa.reset", func(ctx context.Context) (err error) {
		had, err = s.ResetMFATx(ctx, userID)
		return err
	})
	return had, err
}

// ResetMFAByEmail is ResetMFATx for the operator's command line, in its own transaction.
// domain.ErrUserNotFound when there is no such account.
func (s *Service) ResetMFAByEmail(ctx context.Context, rawEmail string) (bool, error) {
	email, err := domain.NormalizeEmail(rawEmail)
	if err != nil {
		return false, err
	}
	var had bool
	err = s.global(ctx, "mfa.reset_cli", func(ctx context.Context) error {
		u, err := s.d.Users.GetByEmail(ctx, email)
		if err != nil {
			return err
		}
		had, err = s.ResetMFATx(ctx, u.ID)
		return err
	})
	return had, err
}

// MFAEnabledAmongTx returns which of ids have two-step sign-in on.
func (s *Service) MFAEnabledAmongTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	if len(ids) == 0 {
		return map[uuid.UUID]bool{}, nil
	}
	return s.d.MFA.EnabledAmong(ctx, ids)
}

// ReencryptMFASecrets re-seals up to limit secrets sealed with an old key (spec 0023 §4).
func (s *Service) ReencryptMFASecrets(ctx context.Context, limit int32) (int, error) {
	if s.d.Keyring == nil {
		return 0, nil
	}
	cur := s.d.Keyring.CurrentID()
	done := 0
	err := s.global(ctx, "mfa.reencrypt", func(ctx context.Context) error {
		rows, err := s.d.MFA.ListToReencrypt(ctx, cur, limit)
		if err != nil {
			return err
		}
		for _, r := range rows {
			secret, err := s.openSecret(r)
			if err != nil {
				return err
			}
			blob, keyID, err := s.d.Keyring.Seal(secret, mfaAAD(r.UserID))
			if err != nil {
				return err
			}
			ok, err := s.d.MFA.ReplaceSecret(ctx, r.UserID, blob, keyID, r.SecretKeyID)
			if err != nil {
				return err
			}
			if ok {
				done++
			}
		}
		return nil
	})
	return done, err
}
