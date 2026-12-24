package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
)

// TxRunner opens the transaction of a company (*tx.Runner).
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	// WithoutTenant opens a global transaction (listing companies for the jobs).
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// NewConnection is a row to insert. The blobs are already encrypted.
type NewConnection struct {
	ID, TenantID, CreatedBy uuid.UUID
	Provider, ExternalID    string
	Config                  map[string]string
	CredentialsEnc          []byte
	WebhookTokenEnc         []byte
	WebhookTokenHash        []byte
	KeyID                   int16
	Now                     time.Time
}

// Sealed are the encrypted columns of an active connection.
type Sealed struct {
	CredentialsEnc  []byte
	WebhookTokenEnc []byte
	KeyID           int16
	// State and Version of the credentials (spec 0020).
	State   domain.CredentialsState
	Version int32
}

// Repository is the persistence of connections. Every method runs in the transaction of
// the context, which belongs to one company.
type Repository interface {
	// Insert adds an active connection. It returns false, and changes nothing, when an
	// active connection of the same provider and account exists in ANY company (the
	// unique index sees what row level security hides).
	Insert(ctx context.Context, c NewConnection) (bool, error)
	// Get returns domain.ErrNotFound for a connection of another company or none.
	Get(ctx context.Context, tenant, id uuid.UUID) (domain.Connection, error)
	// ListByIDs returns the connections of ids that exist for the company, with their
	// configuration.
	ListByIDs(ctx context.Context, tenant uuid.UUID, ids []uuid.UUID) ([]domain.Connection, error)
	// Sealed returns the encrypted columns of an active connection (domain.ErrNotFound
	// when it is not active).
	Sealed(ctx context.Context, tenant, id uuid.UUID) (Sealed, error)
	// LockSealed is Sealed with the row locked until the transaction ends (spec 0044).
	LockSealed(ctx context.Context, tenant, id uuid.UUID) (Sealed, error)
	// RenewCredentials stores renewed credentials of the same version without changing
	// their version or state; false when they were replaced or the connection is not
	// active (spec 0044 §6).
	RenewCredentials(ctx context.Context, tenant, id uuid.UUID, version int32, enc []byte, keyID int16, now time.Time) (bool, error)
	// ActiveByAccount returns the company's own active connection of the account, or
	// domain.ErrNotFound.
	ActiveByAccount(ctx context.Context, tenant uuid.UUID, provider, externalID string) (uuid.UUID, error)
	// ActiveByWebhookHash returns the active connection of the company whose token has
	// that hash, or whose previous token has it until its grace ends at now (spec 0023:
	// ViaPreviousToken and HasPreviousToken are set), or domain.ErrNotFound.
	ActiveByWebhookHash(ctx context.Context, tenant uuid.UUID, hash []byte, now time.Time) (domain.Connection, error)
	// Disconnect turns an active connection into a disconnected one and erases its
	// secrets. It returns false when it was not active (idempotent).
	Disconnect(ctx context.Context, tenant, id uuid.UUID, now time.Time) (bool, error)
	// Reactivate makes a disconnected connection active again with new secrets. It
	// returns false when it was not disconnected, and domain.ErrAccountInUse when
	// another active connection took the account meanwhile. In that case the
	// transaction is still usable.
	Reactivate(ctx context.Context, r Reactivation) (bool, error)
	// MarkCredentialsInvalid marks the credentials of version invalid. It returns false
	// when they were already invalid or have been replaced since (spec 0020 §6).
	MarkCredentialsInvalid(ctx context.Context, tenant, id uuid.UUID, version int32, now time.Time) (bool, error)
	// ReplaceCredentials stores new credentials of the same account for an active
	// connection and makes them valid. It returns false when the connection is not active
	// or is another account.
	ReplaceCredentials(ctx context.Context, r Replacement) (bool, error)
	// SetWebhookState records the result of registering the webhook with the credentials
	// of version. It returns false when they were replaced since or the connection is not
	// active (spec 0021 §6).
	SetWebhookState(ctx context.Context, tenant, id uuid.UUID, version int32, w domain.WebhookRegistration, now time.Time) (bool, error)
}

// Replacement is new credentials of an active connection. The blob is already encrypted.
type Replacement struct {
	ID, TenantID   uuid.UUID
	ExternalID     string
	Config         map[string]string
	CredentialsEnc []byte
	KeyID          int16
	Now            time.Time
}

// Reactivation is the data of a reconnection. The blobs are already encrypted.
type Reactivation struct {
	ID, TenantID     uuid.UUID
	Config           map[string]string
	CredentialsEnc   []byte
	WebhookTokenEnc  []byte
	WebhookTokenHash []byte
	KeyID            int16
	Now              time.Time
}
