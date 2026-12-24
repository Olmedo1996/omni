// Package app holds the inbox use cases (spec 0008). It knows no infrastructure:
// repositories, the other modules, rate limits and transactions are ports implemented in
// adapters/ and wired in module.go.
package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

// Perm is a permission of this module. The adapter maps it to the one of tenancy.
type Perm int

// The permissions of spec 0008 §3.
const (
	PermRead   Perm = iota // inboxes.read
	PermManage             // inboxes.manage
)

// Actor is the person of the request in their active company.
type Actor struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
	// Admin is true when the role has inboxes.manage: they see every inbox and the admin
	// fields of connections.
	Admin bool
}

// Authorizer checks the permission of the request. Its errors are returned as they come.
type Authorizer interface {
	Authorize(ctx context.Context, p Perm) (Actor, error)
}

// TxRunner opens the transaction of the company of ctx (*tx.Runner).
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	// WithoutTenant runs a global read (the companies a job visits).
	WithoutTenant(ctx context.Context, op string, fn func(ctx context.Context) error) error
}

// Tenants is what the module needs from tenancy.
type Tenants interface {
	// LockTenantTx takes the company row lock until the transaction ends.
	LockTenantTx(ctx context.Context) error
	// RolesByUsersTx returns the company role of each person that is a member.
	RolesByUsersTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

// User is a person as shown in a member list.
type User struct{ DisplayName, Email string }

// Users is what the module needs from identity.
type Users interface {
	UsersByIDsTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]User, error)
}

// Connections is the integrations module.
type Connections interface {
	Providers() []integrations.ProviderInfo
	Prepare(ctx context.Context, provider string, config, credentials map[string]string) (integrations.Prepared, error)
	Verify(ctx context.Context, p integrations.Prepared) (integrations.Prepared, error)
	ConnectTx(ctx context.Context, p integrations.Prepared, createdBy uuid.UUID) (integrations.Connection, error)
	ReconnectTx(ctx context.Context, id uuid.UUID, p integrations.Prepared) (integrations.Connection, error)
	DisconnectTx(ctx context.Context, id uuid.UUID) error
	Get(ctx context.Context, id uuid.UUID) (integrations.Connection, error)
	List(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]integrations.Connection, error)
	Details(ctx context.Context, id uuid.UUID) (integrations.Details, error)
	Record(ctx context.Context, provider, action, result string)
	// Spec 0020.
	PrepareReplacement(ctx context.Context, id uuid.UUID, credentials map[string]string) (integrations.Prepared, error)
	ReplaceCredentialsTx(ctx context.Context, id uuid.UUID, p integrations.Prepared) (integrations.Connection, error)
	Templates(ctx context.Context, id uuid.UUID, cursor string) (integrations.TemplatePage, error)
	// Capabilities of a registered provider (the zero value if unknown).
	Capabilities(provider string) integrations.Capabilities
	// RegisterWebhook registers the connection's webhook URL with the provider (spec
	// 0021 §5.1). It uses the network: call it with no transaction open.
	RegisterWebhook(ctx context.Context, id uuid.UUID) (integrations.WebhookRegistration, error)
	// Spec 0023: the health of a connection, in the transaction of ctx.
	Health(ctx context.Context, id uuid.UUID) (integrations.HealthView, error)
	HealthStates(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]integrations.HealthState, error)
	RequestCheckTx(ctx context.Context, id uuid.UUID) error
	RotateWebhookTokenTx(ctx context.Context, id uuid.UUID) (integrations.Rotated, error)
	PreviousTokenUntil(ctx context.Context, id uuid.UUID) (*time.Time, error)
}

// NewInbox is an inbox to insert.
type NewInbox struct {
	ID, ConnectionID, CreatedBy uuid.UUID
	domain.Settings
	Now time.Time
}

// MemberRow is a row of inbox_members.
type MemberRow struct {
	UserID   uuid.UUID
	JoinedAt time.Time
	// AutoAssign: the person receives conversations automatically (spec 0027).
	AutoAssign bool
}

// Repository is the persistence of inboxes and members. Every method runs in the
// transaction of ctx, which belongs to one company.
type Repository interface {
	// InsertOAuthAttempt, TakeOAuthAttempt (domain.ErrNotFound) and PurgeOAuthAttempts
	// keep the sign-ins of spec 0044.
	InsertOAuthAttempt(ctx context.Context, a OAuthAttempt) error
	TakeOAuthAttempt(ctx context.Context, tenant uuid.UUID, stateHash []byte) (OAuthAttempt, error)
	PurgeOAuthAttempts(ctx context.Context, tenant uuid.UUID, now time.Time) (int64, error)
	// TenantIDs are every company (global).
	TenantIDs(ctx context.Context) ([]uuid.UUID, error)
	// Insert returns domain.ErrNameTaken for a repeated name among non archived inboxes.
	Insert(ctx context.Context, tenant uuid.UUID, n NewInbox) error
	// Get returns domain.ErrNotFound. GetForUpdate, GetForShare and GetForAssignment also
	// take the row lock (GetForAssignment the one automatic assignments take turns on).
	Get(ctx context.Context, tenant, id uuid.UUID) (domain.Inbox, error)
	GetForUpdate(ctx context.Context, tenant, id uuid.UUID) (domain.Inbox, error)
	GetForShare(ctx context.Context, tenant, id uuid.UUID) (domain.Inbox, error)
	GetForAssignment(ctx context.Context, tenant, id uuid.UUID) (domain.Inbox, error)
	ByConnection(ctx context.Context, tenant, connectionID uuid.UUID) (domain.Inbox, error)
	// ListAll returns every inbox (non archived unless includeArchived); ListForUser only
	// the non archived inboxes the person is a member of.
	ListAll(ctx context.Context, tenant uuid.UUID, includeArchived bool) ([]domain.Inbox, error)
	ListForUser(ctx context.Context, tenant, user uuid.UUID) ([]domain.Inbox, error)
	// Update saves s when the version is still version and the inbox is not archived. It
	// returns false when no row matched, and domain.ErrNameTaken for a repeated name.
	Update(ctx context.Context, tenant, id uuid.UUID, version int32, s domain.Settings, now time.Time) (domain.Inbox, bool, error)
	// Archive returns false when it was already archived.
	Archive(ctx context.Context, tenant, id uuid.UUID, now time.Time) (bool, error)
	CountActive(ctx context.Context, tenant uuid.UUID) (int, error)

	// AddMembers adds the people; the ones already there are skipped. A person who is not
	// a member of the company is domain.ErrInvalidMember and nobody is added.
	AddMembers(ctx context.Context, tenant, inbox uuid.UUID, users []uuid.UUID, now time.Time) (int, error)
	RemoveMember(ctx context.Context, tenant, inbox, user uuid.UUID) (bool, error)
	ListMembers(ctx context.Context, tenant, inbox uuid.UUID) ([]MemberRow, error)
	IsMember(ctx context.Context, tenant, inbox, user uuid.UUID) (bool, error)

	// Spec 0027. SetMemberAutoAssign returns false when the person is not a member.
	SetMemberAutoAssign(ctx context.Context, tenant, inbox, user uuid.UUID, on bool) (bool, error)
	AutoAssignMemberIDs(ctx context.Context, tenant, inbox uuid.UUID) ([]uuid.UUID, error)
	AutoAssignInboxesOf(ctx context.Context, tenant, user uuid.UUID) ([]uuid.UUID, error)
	AutoAssignInboxIDs(ctx context.Context, tenant uuid.UUID) ([]uuid.UUID, error)
}

// Assignment is told about changes that matter to automatic assignment (spec 0027;
// bootstrap implements it over assignments and conversations). Both run in the transaction
// of ctx. Optional: nil means nobody listens.
type Assignment interface {
	// AutoAssignEnabled: the inbox assigns automatically and something that widens who can
	// receive changed (switched on, a higher limit, a member included again).
	AutoAssignEnabled(ctx context.Context, inbox uuid.UUID) error
	// MemberRemoved: the person left the inbox; their active conversations there go back
	// to the queue.
	MemberRemoved(ctx context.Context, inbox, user uuid.UUID) error
}
