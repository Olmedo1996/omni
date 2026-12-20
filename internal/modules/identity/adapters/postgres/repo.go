// Package postgres implements the identity persistence ports with sqlc. Every repository
// runs its queries in the transaction of the context (tx.From): use cases open it with
// tx.WithoutTenant, because identity tables are global.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast (spec 0001 §4).
const QueryTimeout = 2 * time.Second

func queries(ctx context.Context) (*sqlcgen.Queries, context.Context, context.CancelFunc, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	return sqlcgen.New(t), ctx, cancel, nil
}

// run executes fn with the queries of the transaction of ctx.
func run[T any](ctx context.Context, what string, fn func(ctx context.Context, q *sqlcgen.Queries) (T, error)) (T, error) {
	q, ctx, cancel, err := queries(ctx)
	if err != nil {
		var zero T
		return zero, err
	}
	defer cancel()
	v, err := fn(ctx, q)
	if err != nil && !isDomain(err) {
		return v, fmt.Errorf("identity: %s: %w", what, err)
	}
	return v, err
}

func isDomain(err error) bool {
	return errors.Is(err, domain.ErrUserNotFound) || errors.Is(err, domain.ErrSessionNotFound) || errors.Is(err, domain.ErrInvalidToken) ||
		errors.Is(err, domain.ErrMFAChallengeExpired)
}

func notFound(err, as error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return as
	}
	return err
}

// Users is the users repository.
type Users struct{}

var _ app.Users = Users{}

type userRow struct {
	ID              uuid.UUID
	Email           string
	DisplayName     string
	EmailVerifiedAt *time.Time
	Locale          string
	TimeZone        string
}

func toUser(r userRow) domain.User {
	return domain.User{ID: r.ID, Email: r.Email, DisplayName: r.DisplayName, Locale: r.Locale, TimeZone: r.TimeZone, EmailVerified: r.EmailVerifiedAt != nil}
}

// GetByID returns the user or domain.ErrUserNotFound.
func (Users) GetByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	return run(ctx, "get user", func(ctx context.Context, q *sqlcgen.Queries) (domain.User, error) {
		r, err := q.GetUserByID(ctx, id)
		return toUser(userRow(r)), notFound(err, domain.ErrUserNotFound)
	})
}

// GetByEmail returns the user or domain.ErrUserNotFound.
func (Users) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	return run(ctx, "get user by email", func(ctx context.Context, q *sqlcgen.Queries) (domain.User, error) {
		r, err := q.GetUserByEmail(ctx, email)
		return toUser(userRow(r)), notFound(err, domain.ErrUserNotFound)
	})
}

// InsertIfAbsent creates u or, if the email exists, returns the existing user.
func (Users) InsertIfAbsent(ctx context.Context, u domain.User, now time.Time) (domain.User, bool, error) {
	type out struct {
		u       domain.User
		created bool
	}
	o, err := run(ctx, "insert user", func(ctx context.Context, q *sqlcgen.Queries) (out, error) {
		r, err := q.InsertUserIfAbsent(ctx, sqlcgen.InsertUserIfAbsentParams{
			ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Locale: u.Locale, TimeZone: u.TimeZone, Now: now,
		})
		if err == nil {
			return out{toUser(userRow(r)), true}, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return out{}, err
		}
		// Same transaction (READ COMMITTED): the conflicting row is committed and visible.
		existing, err := q.GetUserByEmail(ctx, u.Email)
		return out{toUser(userRow(existing)), false}, err
	})
	return o.u, o.created, err
}

// InsertVerifiedIfAbsent is InsertIfAbsent for a person whose company's provider vouches
// for the email (spec 0022): the new user is confirmed from the start.
func (Users) InsertVerifiedIfAbsent(ctx context.Context, u domain.User, now time.Time) (domain.User, bool, error) {
	type out struct {
		u       domain.User
		created bool
	}
	o, err := run(ctx, "insert verified user", func(ctx context.Context, q *sqlcgen.Queries) (out, error) {
		r, err := q.InsertVerifiedUserIfAbsent(ctx, sqlcgen.InsertVerifiedUserIfAbsentParams{
			ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Locale: u.Locale, TimeZone: u.TimeZone, Now: now,
		})
		if err == nil {
			return out{toUser(userRow(r)), true}, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return out{}, err
		}
		existing, err := q.GetUserByEmail(ctx, u.Email)
		return out{toUser(userRow(existing)), false}, err
	})
	return o.u, o.created, err
}

// UpdateProfile changes name, locale and time zone.
func (Users) UpdateProfile(ctx context.Context, u domain.User, now time.Time) (domain.User, error) {
	return run(ctx, "update profile", func(ctx context.Context, q *sqlcgen.Queries) (domain.User, error) {
		r, err := q.UpdateProfile(ctx, sqlcgen.UpdateProfileParams{ID: u.ID, DisplayName: u.DisplayName, Locale: u.Locale, TimeZone: u.TimeZone, Now: now})
		return toUser(userRow(r)), notFound(err, domain.ErrUserNotFound)
	})
}

// MarkEmailVerified sets email_verified_at if it was not set.
func (Users) MarkEmailVerified(ctx context.Context, id uuid.UUID, now time.Time) error {
	_, err := run(ctx, "mark email verified", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.MarkEmailVerified(ctx, sqlcgen.MarkEmailVerifiedParams{ID: id, Now: now})
	})
	return err
}

// UpsertDevUser creates the verified development user or returns the existing one, in
// one statement, so concurrent callers always end with a single row.
//
// ONLY for the development user: sign-up must not reuse it, because it would silently
// link to an existing account.
func (Users) UpsertDevUser(ctx context.Context, u domain.User, now time.Time) (domain.User, error) {
	return run(ctx, "upsert dev user", func(ctx context.Context, q *sqlcgen.Queries) (domain.User, error) {
		r, err := q.UpsertDevUser(ctx, sqlcgen.UpsertDevUserParams{ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Now: now})
		return toUser(userRow(r)), err
	})
}

// Identities is the login methods repository.
type Identities struct{}

var _ app.Identities = Identities{}

// GetLocal returns the local identity or domain.ErrUserNotFound.
func (Identities) GetLocal(ctx context.Context, userID uuid.UUID) (app.LocalIdentity, error) {
	return run(ctx, "get local identity", func(ctx context.Context, q *sqlcgen.Queries) (app.LocalIdentity, error) {
		r, err := q.GetLocalIdentityByUserID(ctx, userID)
		if err != nil {
			return app.LocalIdentity{}, notFound(err, domain.ErrUserNotFound)
		}
		li := app.LocalIdentity{UserID: r.UserID}
		if r.PasswordHash != nil {
			li.PasswordHash = *r.PasswordHash
		}
		if r.PasswordChangedAt != nil {
			li.PasswordChangedAt = *r.PasswordChangedAt
		}
		return li, nil
	})
}

// InsertLocal creates the local identity (no-op if the user has one).
func (Identities) InsertLocal(ctx context.Context, id, userID uuid.UUID, hash string, now time.Time) error {
	_, err := run(ctx, "insert local identity", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.InsertLocalIdentity(ctx, sqlcgen.InsertLocalIdentityParams{ID: id, UserID: userID, Subject: userID.String(), PasswordHash: &hash, Now: now})
	})
	return err
}

// LockLocal locks the identity row (FOR SHARE) and returns the password hash.
func (Identities) LockLocal(ctx context.Context, userID uuid.UUID) (string, error) {
	return run(ctx, "lock local identity", func(ctx context.Context, q *sqlcgen.Queries) (string, error) {
		h, err := q.LockLocalIdentity(ctx, userID)
		if err != nil {
			return "", notFound(err, domain.ErrUserNotFound)
		}
		if h == nil {
			return "", nil
		}
		return *h, nil
	})
}

// Rehash replaces oldHash by newHash keeping password_changed_at.
func (Identities) Rehash(ctx context.Context, userID uuid.UUID, oldHash, newHash string, now time.Time) (bool, error) {
	return run(ctx, "rehash password", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.RehashPassword(ctx, sqlcgen.RehashPasswordParams{PasswordHash: &newHash, Now: now, UserID: userID, OldHash: &oldHash})
		return n == 1, err
	})
}

// ChangePassword replaces oldHash by newHash.
func (Identities) ChangePassword(ctx context.Context, userID uuid.UUID, oldHash, newHash string, now time.Time) (bool, error) {
	return run(ctx, "change password", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.ChangePasswordHash(ctx, sqlcgen.ChangePasswordHashParams{PasswordHash: &newHash, Now: now, UserID: userID, OldHash: &oldHash})
		return n == 1, err
	})
}

// SetPassword sets newHash whatever the current hash.
func (Identities) SetPassword(ctx context.Context, userID uuid.UUID, newHash string, now time.Time) error {
	_, err := run(ctx, "set password", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		n, err := q.UpdatePasswordHash(ctx, sqlcgen.UpdatePasswordHashParams{PasswordHash: &newHash, Now: now, UserID: userID})
		if err == nil && n == 0 {
			err = domain.ErrUserNotFound
		}
		return struct{}{}, err
	})
	return err
}

// GetOIDCUser returns the user of a provider's subject, or domain.ErrUserNotFound.
func (Identities) GetOIDCUser(ctx context.Context, providerID uuid.UUID, subject string) (uuid.UUID, error) {
	return run(ctx, "get oidc identity", func(ctx context.Context, q *sqlcgen.Queries) (uuid.UUID, error) {
		id, err := q.GetOIDCIdentityUser(ctx, sqlcgen.GetOIDCIdentityUserParams{ProviderID: &providerID, Subject: subject})
		return id, notFound(err, domain.ErrUserNotFound)
	})
}

// InsertOIDC links a provider's subject to a user. false when a concurrent login or an
// earlier link already holds the subject, or the user is linked to that provider.
func (Identities) InsertOIDC(ctx context.Context, id, userID, providerID uuid.UUID, subject string, now time.Time) (bool, error) {
	return run(ctx, "insert oidc identity", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.InsertOIDCIdentity(ctx, sqlcgen.InsertOIDCIdentityParams{ID: id, UserID: userID, Subject: subject, ProviderID: &providerID, Now: now})
		return n == 1, err
	})
}

// OIDCSubject returns the subject a user has at a provider; ok=false if not linked.
func (Identities) OIDCSubject(ctx context.Context, userID, providerID uuid.UUID) (string, bool, error) {
	type out struct {
		sub string
		ok  bool
	}
	o, err := run(ctx, "get oidc subject", func(ctx context.Context, q *sqlcgen.Queries) (out, error) {
		sub, err := q.GetUserOIDCSubject(ctx, sqlcgen.GetUserOIDCSubjectParams{UserID: userID, ProviderID: &providerID})
		if errors.Is(err, pgx.ErrNoRows) {
			return out{}, nil
		}
		return out{sub, err == nil}, err
	})
	return o.sub, o.ok, err
}

// CountOIDC counts the identities linked to a provider.
func (Identities) CountOIDC(ctx context.Context, providerID uuid.UUID) (int64, error) {
	return run(ctx, "count oidc identities", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.CountOIDCIdentitiesByProvider(ctx, &providerID)
	})
}

// ListOIDCProviders returns the providers a user is linked to.
func (Identities) ListOIDCProviders(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	return run(ctx, "list oidc identities", func(ctx context.Context, q *sqlcgen.Queries) ([]uuid.UUID, error) {
		rows, err := q.ListUserOIDCProviders(ctx, userID)
		out := make([]uuid.UUID, len(rows))
		for i, r := range rows {
			out[i] = r.ProviderID
		}
		return out, err
	})
}

// HasLocal reports whether the user has a password.
func (Identities) HasLocal(ctx context.Context, userID uuid.UUID) (bool, error) {
	return run(ctx, "has local identity", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		return q.HasLocalIdentity(ctx, userID)
	})
}

// DeleteLocal removes the password of userID.
func (Identities) DeleteLocal(ctx context.Context, userID uuid.UUID) error {
	_, err := run(ctx, "delete local identity", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.DeleteLocalIdentity(ctx, userID)
	})
	return err
}

// Sessions is the sessions repository.
type Sessions struct{}

var _ app.Sessions = Sessions{}

// Insert stores a new session.
func (Sessions) Insert(ctx context.Context, s app.NewSession, now time.Time) error {
	_, err := run(ctx, "insert session", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		p := sqlcgen.InsertSessionParams{ID: s.ID, TokenHash: s.TokenHash, UserID: s.UserID, Now: now}
		if s.UserAgent != "" {
			ua := domain.CutUserAgent(s.UserAgent)
			p.UserAgent = &ua
		}
		if s.IP.IsValid() {
			ip := s.IP.Unmap()
			p.Ip = &ip
		}
		return struct{}{}, q.InsertSession(ctx, p)
	})
	return err
}

// InsertSSO stores a session opened by a company's provider, with that company active.
func (Sessions) InsertSSO(ctx context.Context, s app.NewSession, tenantID, providerID uuid.UUID, now time.Time) error {
	_, err := run(ctx, "insert sso session", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		p := sqlcgen.InsertSSOSessionParams{ID: s.ID, TokenHash: s.TokenHash, UserID: s.UserID, TenantID: &tenantID, ProviderID: &providerID, Now: now}
		if s.UserAgent != "" {
			ua := domain.CutUserAgent(s.UserAgent)
			p.UserAgent = &ua
		}
		if s.IP.IsValid() {
			ip := s.IP.Unmap()
			p.Ip = &ip
		}
		return struct{}{}, q.InsertSSOSession(ctx, p)
	})
	return err
}

// GetActiveByTokenHash returns the active session or domain.ErrSessionNotFound.
func (Sessions) GetActiveByTokenHash(ctx context.Context, hash []byte, now time.Time) (app.ActiveSession, error) {
	return run(ctx, "get session", func(ctx context.Context, q *sqlcgen.Queries) (app.ActiveSession, error) {
		idle, created := domain.ActiveSince(now)
		r, err := q.GetActiveSessionByTokenHash(ctx, sqlcgen.GetActiveSessionByTokenHashParams{TokenHash: hash, IdleSince: idle, CreatedSince: created})
		s := app.ActiveSession{ID: r.ID, UserID: r.UserID, LastSeenAt: r.LastSeenAt, AuthMethod: r.AuthMethod, CreatedAt: r.CreatedAt, MFAEnabled: r.MfaEnabled}
		if r.ActiveTenantID != nil {
			s.ActiveTenantID = *r.ActiveTenantID
		}
		if r.AuthTenantID != nil {
			s.AuthTenantID = *r.AuthTenantID
		}
		return s, notFound(err, domain.ErrSessionNotFound)
	})
}

// Touch updates last_seen_at at most once per domain.SessionTouchEvery.
func (Sessions) Touch(ctx context.Context, id uuid.UUID, now time.Time) error {
	_, err := run(ctx, "touch session", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.TouchSession(ctx, sqlcgen.TouchSessionParams{ID: id, Now: now, TouchBefore: now.Add(-domain.SessionTouchEvery)})
	})
	return err
}

// Revoke revokes an active session of userID.
func (Sessions) Revoke(ctx context.Context, id, userID uuid.UUID, now time.Time) (bool, error) {
	return run(ctx, "revoke session", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.RevokeSession(ctx, sqlcgen.RevokeSessionParams{ID: id, UserID: userID, Now: now})
		return n == 1, err
	})
}

// RevokeAllExcept revokes every active session of userID but keep.
func (Sessions) RevokeAllExcept(ctx context.Context, userID, keep uuid.UUID, now time.Time) error {
	_, err := run(ctx, "revoke sessions", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.RevokeUserSessions(ctx, sqlcgen.RevokeUserSessionsParams{UserID: userID, Keep: keep, Now: now})
	})
	return err
}

// ListActive lists the active sessions of userID, most recent activity first.
func (Sessions) ListActive(ctx context.Context, userID uuid.UUID, now time.Time) ([]domain.Session, error) {
	return run(ctx, "list sessions", func(ctx context.Context, q *sqlcgen.Queries) ([]domain.Session, error) {
		idle, created := domain.ActiveSince(now)
		rows, err := q.ListActiveSessions(ctx, sqlcgen.ListActiveSessionsParams{UserID: userID, IdleSince: idle, CreatedSince: created})
		if err != nil {
			return nil, err
		}
		out := make([]domain.Session, len(rows))
		for i, r := range rows {
			s := domain.Session{ID: r.ID, UserID: userID, CreatedAt: r.CreatedAt, LastSeenAt: r.LastSeenAt}
			if r.UserAgent != nil {
				s.UserAgent = *r.UserAgent
			}
			if r.Ip != nil {
				s.IP = *r.Ip
			}
			out[i] = s
		}
		return out, nil
	})
}

// DeleteExpired deletes sessions revoked or expired more than domain.SessionRetention ago.
func (Sessions) DeleteExpired(ctx context.Context, now time.Time) (int64, error) {
	return run(ctx, "delete sessions", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		before := now.Add(-domain.SessionRetention)
		return q.DeleteExpiredSessions(ctx, sqlcgen.DeleteExpiredSessionsParams{
			Before: before, IdleBefore: before.Add(-domain.SessionIdleTTL), CreatedBefore: before.Add(-domain.SessionMaxTTL),
		})
	})
}

// Tokens is the one-time tokens repository.
type Tokens struct{}

var _ app.Tokens = Tokens{}

// Replace spends the unused tokens of purpose and stores a new one.
func (Tokens) Replace(ctx context.Context, id, userID uuid.UUID, purpose domain.TokenPurpose, hash []byte, now time.Time) error {
	_, err := run(ctx, "replace token", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		if err := q.InvalidateUnusedTokens(ctx, sqlcgen.InvalidateUnusedTokensParams{UserID: userID, Purpose: string(purpose), Now: now}); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, q.InsertToken(ctx, sqlcgen.InsertTokenParams{ID: id, UserID: userID, Purpose: string(purpose), TokenHash: hash, ExpiresAt: now.Add(purpose.TTL()), Now: now})
	})
	return err
}

// Consume marks a valid token used and returns its user, or domain.ErrInvalidToken.
func (Tokens) Consume(ctx context.Context, hash []byte, purpose domain.TokenPurpose, now time.Time) (uuid.UUID, error) {
	return run(ctx, "consume token", func(ctx context.Context, q *sqlcgen.Queries) (uuid.UUID, error) {
		u, err := q.ConsumeToken(ctx, sqlcgen.ConsumeTokenParams{TokenHash: hash, Purpose: string(purpose), Now: now})
		return u, notFound(err, domain.ErrInvalidToken)
	})
}

// InvalidateUnused spends the unused tokens of purpose.
func (Tokens) InvalidateUnused(ctx context.Context, userID uuid.UUID, purpose domain.TokenPurpose, now time.Time) error {
	_, err := run(ctx, "invalidate tokens", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.InvalidateUnusedTokens(ctx, sqlcgen.InvalidateUnusedTokensParams{UserID: userID, Purpose: string(purpose), Now: now})
	})
	return err
}

// DeleteOld deletes tokens expired or used more than domain.TokenRetention ago.
func (Tokens) DeleteOld(ctx context.Context, now time.Time) (int64, error) {
	return run(ctx, "delete tokens", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteOldTokens(ctx, now.Add(-domain.TokenRetention))
	})
}

// SetActiveTenant stores the active company of an active session of userID.
func (Sessions) SetActiveTenant(ctx context.Context, sessionID, userID, tenantID uuid.UUID) (bool, error) {
	return run(ctx, "set active tenant", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.SetActiveTenant(ctx, sqlcgen.SetActiveTenantParams{ID: sessionID, UserID: userID, TenantID: &tenantID})
		return n == 1, err
	})
}

// ClearActiveTenant removes tenantID from every session of userID.
func (Sessions) ClearActiveTenant(ctx context.Context, userID, tenantID uuid.UUID) error {
	_, err := run(ctx, "clear active tenant", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.ClearActiveTenant(ctx, sqlcgen.ClearActiveTenantParams{UserID: userID, TenantID: &tenantID})
	})
	return err
}

// ListByIDs returns the existing users of ids.
func (Users) ListByIDs(ctx context.Context, ids []uuid.UUID) ([]domain.User, error) {
	return run(ctx, "list users", func(ctx context.Context, q *sqlcgen.Queries) ([]domain.User, error) {
		rows, err := q.ListUsersByIDs(ctx, ids)
		if err != nil {
			return nil, err
		}
		out := make([]domain.User, len(rows))
		for i, r := range rows {
			out[i] = toUser(userRow(r))
		}
		return out, nil
	})
}
