// Package app holds the tenancy use cases (spec 0004). It knows no infrastructure:
// repositories, the identity module, rate limits, jobs and email are ports implemented in
// adapters/ and wired in module.go.
package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
)

// TxRunner opens transactions (*tx.Runner).
type TxRunner interface {
	// WithTenant runs fn in a transaction of the tenant of ctx (RLS).
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	// WithoutTenant runs fn in a global transaction.
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
	// ForUser runs fn in a global transaction that may read the principal's own
	// memberships (ADR-0037).
	ForUser(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// Tenant is a company and its settings.
type Tenant struct {
	ID uuid.UUID
	domain.Settings
	Version int32
}

// Tenants is the companies repository. Every method runs in the transaction of ctx.
type Tenants interface {
	Insert(ctx context.Context, t Tenant, createdBy uuid.UUID, now time.Time) error
	// Get returns domain.ErrNotFound when there is no such company.
	Get(ctx context.Context, id uuid.UUID) (Tenant, error)
	// Lock takes the row lock of the company until the transaction ends (FOR UPDATE).
	Lock(ctx context.Context, id uuid.UUID) error
	// Update saves s if the version is still version; else domain.ErrVersionConflict.
	Update(ctx context.Context, id uuid.UUID, version int32, s domain.Settings, now time.Time) (Tenant, error)
	// UpsertDev creates the development company if absent.
	UpsertDev(ctx context.Context, id uuid.UUID, name string, createdBy uuid.UUID, now time.Time) error
	// GetAppearance returns the company's look (spec 0057); domain.ErrNotFound without it.
	GetAppearance(ctx context.Context, id uuid.UUID) (Appearance, error)
	// UpdateAppearance saves a if the look's version is still version; else
	// domain.ErrVersionConflict.
	UpdateAppearance(ctx context.Context, id uuid.UUID, version int32, a domain.Appearance, now time.Time) (Appearance, error)
	// Image returns one image of the look; empty data when the company has none.
	Image(ctx context.Context, id uuid.UUID, kind string) (data []byte, contentType string, err error)
	// SetImage puts one image, or removes it with nil data.
	SetImage(ctx context.Context, id uuid.UUID, kind string, data []byte, contentType string, now time.Time) error
}

// Appearance is the company's look with its version (spec 0057), and which images it has.
type Appearance struct {
	domain.Appearance
	Version int32
	// The images it has, and their version: it changes with each image (part 3).
	HasLogoLight, HasLogoDark, HasFavicon bool
	ImagesVersion                         int32
}

// Membership is the role of a user in a company.
type Membership struct {
	TenantID   uuid.UUID
	UserID     uuid.UUID
	Role       domain.Role
	CreatedAt  time.Time
	LastUsedAt *time.Time
	// Custom is the member's custom role (spec 0056); Role is then agent.
	Custom *CustomRoleRef
}

// Can reports whether the member's role, with its custom role, has p.
func (m Membership) Can(p domain.Permission) bool { return domain.CanWith(m.Role, m.Custom.extra(), p) }

// CustomRoleRef is the custom role of a member, as their permissions need it (spec 0056).
type CustomRoleRef struct {
	ID    uuid.UUID
	Name  string
	Scope domain.ConversationScope
	Extra []domain.Permission
}

func (c *CustomRoleRef) extra() []domain.Permission {
	if c == nil {
		return nil
	}
	return c.Extra
}

// CustomRole is a role the company made (spec 0056 §8), with how many members have it.
type CustomRole struct {
	ID       uuid.UUID
	TenantID uuid.UUID
	domain.CustomRole
	Version   int32
	Members   int
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CustomRoles is the custom roles repository. Every method runs in WithTenant.
type CustomRoles interface {
	// Insert fails with domain.ErrRoleNameTaken when the company has a role of that name.
	Insert(ctx context.Context, r CustomRole, now time.Time) (CustomRole, error)
	List(ctx context.Context, tenantID uuid.UUID) ([]CustomRole, error)
	// Get and Lock return domain.ErrNotFound when there is no such role in the company.
	Get(ctx context.Context, tenantID, id uuid.UUID) (CustomRole, error)
	// Lock takes the row lock of the role until the transaction ends.
	Lock(ctx context.Context, tenantID, id uuid.UUID) (CustomRole, error)
	Count(ctx context.Context, tenantID uuid.UUID) (int64, error)
	// Update saves r at version; domain.ErrVersionConflict when it changed, or
	// domain.ErrRoleNameTaken.
	Update(ctx context.Context, r CustomRole, version int32, now time.Time) (CustomRole, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
}

// MyMembership is one of the companies of the current user.
type MyMembership struct {
	TenantID   uuid.UUID
	Name       string
	Role       domain.Role
	LastUsedAt *time.Time
	// Custom is the user's custom role there (spec 0056).
	Custom *CustomRoleRef
}

// Memberships is the memberships repository. Every method runs in the transaction of
// ctx: the company ones in WithTenant, ListMine and GetMine in ForUser.
type Memberships interface {
	// Insert creates the membership; false when it existed (its role is kept).
	Insert(ctx context.Context, m Membership, now time.Time) (bool, error)
	// Get returns domain.ErrNotFound when the user is not a member.
	Get(ctx context.Context, tenantID, userID uuid.UUID) (Membership, error)
	List(ctx context.Context, tenantID uuid.UUID) ([]Membership, error)
	// UpdateRole and Delete return false when there was no membership.
	UpdateRole(ctx context.Context, tenantID, userID uuid.UUID, role domain.Role, now time.Time) (bool, error)
	// SetCustomRole gives the member a custom role (spec 0056); false when not a member.
	SetCustomRole(ctx context.Context, tenantID, userID, roleID uuid.UUID, now time.Time) (bool, error)
	// MoveRoleMembers moves every member of the custom role from to role, or to the custom
	// role toCustom when it is set; it returns how many moved.
	MoveRoleMembers(ctx context.Context, tenantID, from uuid.UUID, role domain.Role, toCustom *uuid.UUID, now time.Time) (int64, error)
	Delete(ctx context.Context, tenantID, userID uuid.UUID) (bool, error)
	CountAdmins(ctx context.Context, tenantID uuid.UUID) (int64, error)
	TouchLastUsed(ctx context.Context, tenantID, userID uuid.UUID, now time.Time) error
	ListMine(ctx context.Context, userID uuid.UUID) ([]MyMembership, error)
	// GetMine returns domain.ErrNotFound when the user is not a member of tenantID or it
	// does not exist.
	GetMine(ctx context.Context, userID, tenantID uuid.UUID) (MyMembership, error)
}

// Invitation is an invitation to a company.
type Invitation struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	Email      string
	Role       domain.Role
	InvitedBy  *uuid.UUID
	ExpiresAt  time.Time
	LastSentAt *time.Time
	AcceptedAt *time.Time
	RevokedAt  *time.Time
	CreatedAt  time.Time
}

// Status of the invitation at now.
func (i Invitation) Status(now time.Time) domain.InvitationStatus {
	return domain.InvitationStatusAt(i.AcceptedAt, i.RevokedAt, i.ExpiresAt, now)
}

// Invitations is the invitations repository. Every method runs in WithTenant.
type Invitations interface {
	// Insert creates an open invitation; false when the email already has one.
	Insert(ctx context.Context, inv Invitation, now time.Time) (bool, error)
	// RevokeExpiredOpen revokes the expired open invitation of email, if any.
	RevokeExpiredOpen(ctx context.Context, tenantID uuid.UUID, email string, now time.Time) error
	// Get returns domain.ErrNotFound when there is no such invitation in the company.
	Get(ctx context.Context, tenantID, id uuid.UUID) (Invitation, error)
	ListOpen(ctx context.Context, tenantID uuid.UUID) ([]Invitation, error)
	// GetPendingByTokenHash returns domain.ErrInvalidToken unless the invitation is open
	// and not expired.
	GetPendingByTokenHash(ctx context.Context, tenantID uuid.UUID, hash []byte, now time.Time) (Invitation, error)
	// SetToken stores the hash of the link about to be sent; false if no longer open.
	SetToken(ctx context.Context, tenantID, id uuid.UUID, hash []byte, now time.Time) (bool, error)
	// Extend sets a new expiry of an open invitation; false if not open.
	Extend(ctx context.Context, tenantID, id uuid.UUID, expiresAt time.Time) (bool, error)
	// Revoke revokes it unless accepted (idempotent); false if accepted or absent.
	Revoke(ctx context.Context, tenantID, id uuid.UUID, now time.Time) (bool, error)
	// Consume marks the invitation of hash accepted; domain.ErrInvalidToken if it is not
	// open and unexpired. acceptedBy may be uuid.Nil (SetAcceptedBy later).
	Consume(ctx context.Context, tenantID uuid.UUID, hash []byte, acceptedBy uuid.UUID, now time.Time) (Invitation, error)
	SetAcceptedBy(ctx context.Context, tenantID, id, userID uuid.UUID) error
	// ConsumeByEmail accepts the open, unexpired invitation of email (spec 0022: a login
	// through the company's provider); domain.ErrNotFound when there is none.
	ConsumeByEmail(ctx context.Context, tenantID uuid.UUID, email string, acceptedBy uuid.UUID, now time.Time) (Invitation, error)
}

// Installation is the one row of the first-admin setup (global).
type Installation interface {
	// Done reports whether the setup is complete.
	Done(ctx context.Context) (bool, error)
	// CompleteSetup marks it done; false if it already was.
	CompleteSetup(ctx context.Context, now time.Time) (bool, error)
	// MarkDone marks it done if it was not (no-op otherwise).
	MarkDone(ctx context.Context, now time.Time) error
}

// User is what tenancy knows of a user (from identity).
type User struct {
	ID            uuid.UUID
	Email         string
	DisplayName   string
	Locale        string
	TimeZone      string
	EmailVerified bool
}

// PreparedPassword is an opaque checked and hashed password from Identity.
type PreparedPassword any

// AccountState is none, unverified or verified.
type AccountState string

// NewUser is a user to create.
type NewUser struct {
	Email       string
	DisplayName string
	Locale      string
	TimeZone    string
}

// Identity is the identity module. The methods ending in Tx run in the transaction of
// ctx. Errors are translated to domain errors (*domain.ValidationError,
// domain.ErrAccountExists, domain.ErrBusy).
type Identity interface {
	PreparePassword(ctx context.Context, email, password string) (PreparedPassword, error)
	CreateUserTx(ctx context.Context, u NewUser, p PreparedPassword) (uuid.UUID, error)
	CreateOrClaimUserTx(ctx context.Context, u NewUser, p PreparedPassword) (uuid.UUID, error)
	AccountState(ctx context.Context, email string) (AccountState, error)
	UsersByIDsTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]User, error)
	UserIDByEmailTx(ctx context.Context, email string) (uuid.UUID, bool, error)
	SetActiveTenantTx(ctx context.Context, sessionID, userID, tenantID uuid.UUID) error
	ClearActiveTenantTx(ctx context.Context, userID, tenantID uuid.UUID) error
	// Spec 0036.
	MFAEnabledAmongTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error)
	// ResetMFA opens its own global transaction (its notice job is global).
	ResetMFA(ctx context.Context, userID uuid.UUID) (bool, error)
}

// RateLimiter spends one event of value under a policy (fails open).
type RateLimiter interface {
	Allow(ctx context.Context, policy, value string) (allowed bool, retryAfter time.Duration)
}

// Enqueuer enqueues the invitation email job in the transaction of ctx.
type Enqueuer interface {
	EnqueueInvitation(ctx context.Context, tenantID, invitationID uuid.UUID) error
}

// InvitationEmail is the content of an invitation email.
type InvitationEmail struct {
	To          string
	TenantName  string
	InviterName string
	Role        domain.Role
	Link        string
	ExpiresAt   time.Time
}

// Mailer renders and sends the invitation email in locale.
type Mailer interface {
	SendInvitation(ctx context.Context, locale string, e InvitationEmail) error
}

// Secrets makes the random part of invitation tokens.
type Secrets interface {
	// New returns 32 random bytes.
	New() ([]byte, error)
}
