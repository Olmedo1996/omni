package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// PasskeyRecord is a stored passkey with what a ceremony needs (spec 0046).
type PasskeyRecord struct {
	domain.Passkey
	CredentialID []byte
	// Record is the credential as the WebAuthn adapter stores it (opaque here).
	Record []byte
	// SignCount is the counter of the column, the one that counts (ADR-0050).
	SignCount uint32
}

// NewPasskey is a verified credential to store.
type NewPasskey struct {
	ID     uuid.UUID
	UserID uuid.UUID
	Name   string
	VerifiedPasskey
}

// VerifiedPasskey is what a verified answer of the browser says of its credential.
type VerifiedPasskey struct {
	CredentialID   []byte
	Record         []byte
	SignCount      uint32
	AAGUID         *uuid.UUID
	BackupEligible bool
	BackupState    bool
}

// NewWebAuthnChallenge is a ceremony to store; only the hash of its token.
type NewWebAuthnChallenge struct {
	ID        uuid.UUID
	TokenHash []byte
	// UserID is uuid.Nil for a sign-in without a known person.
	UserID    uuid.UUID
	Purpose   domain.WebAuthnPurpose
	Session   []byte
	ExpiresAt time.Time
}

// WebAuthnChallenge is a stored ceremony, taken once.
type WebAuthnChallenge struct {
	UserID  uuid.UUID
	Session []byte
}

// PasskeyStore is the passkey repository. Every method runs in the transaction of ctx.
type PasskeyStore interface {
	// Insert stores a passkey; domain.ErrPasskeyInvalid when its credential is stored already.
	Insert(ctx context.Context, p NewPasskey, now time.Time) error
	List(ctx context.Context, userID uuid.UUID) ([]PasskeyRecord, error)
	// ByCredential returns the passkey of a credential id, or domain.ErrPasskeyNotFound.
	ByCredential(ctx context.Context, credentialID []byte) (PasskeyRecord, error)
	Count(ctx context.Context, userID uuid.UUID) (int, error)
	// Use stores the new counter if the stored one is still oldCount. false otherwise.
	Use(ctx context.Context, id uuid.UUID, oldCount, newCount uint32, backupState bool, now time.Time) (bool, error)
	// Rename returns domain.ErrPasskeyNotFound when userID has no such passkey.
	Rename(ctx context.Context, userID, id uuid.UUID, name string) (domain.Passkey, error)
	// Delete removes one passkey of userID. false if there is none.
	Delete(ctx context.Context, userID, id uuid.UUID) (bool, error)
	DeleteAll(ctx context.Context, userID uuid.UUID) (int64, error)
	// LockUser serializes the changes of one person's second factors.
	LockUser(ctx context.Context, userID uuid.UUID) error
	InsertChallenge(ctx context.Context, c NewWebAuthnChallenge, now time.Time) error
	// TakeChallenge deletes and returns an unexpired ceremony of purpose, or
	// domain.ErrPasskeyInvalid.
	TakeChallenge(ctx context.Context, tokenHash []byte, purpose domain.WebAuthnPurpose, now time.Time) (WebAuthnChallenge, error)
	DeleteExpiredChallenges(ctx context.Context, now time.Time) (int64, error)
}

// WebAuthnUser is a person as a ceremony sees them.
type WebAuthnUser struct {
	ID          uuid.UUID
	Email       string
	DisplayName string
	Passkeys    []PasskeyRecord
}

// FindPasskey returns the owner of a credential id with that passkey, for a sign-in
// without a known person. userHandle is what the authenticator says the owner is.
type FindPasskey func(credentialID, userHandle []byte) (WebAuthnUser, error)

// WebAuthn runs the ceremonies (adapters/webauthn, ADR-0050). Options and session are JSON;
// response is the JSON the browser returned. Every error of a Finish method is
// domain.ErrPasskeyInvalid or domain.ErrUserVerificationRequired.
type WebAuthn interface {
	BeginRegistration(u WebAuthnUser) (options, session []byte, err error)
	FinishRegistration(u WebAuthnUser, session, response []byte) (VerifiedPasskey, error)
	// BeginLogin asks for a passkey of u, or of anyone when u is nil.
	BeginLogin(u *WebAuthnUser) (options, session []byte, err error)
	// FinishLogin verifies an answer for u, or with u nil for the owner find returns.
	FinishLogin(u *WebAuthnUser, session, response []byte, find FindPasskey) (uuid.UUID, VerifiedPasskey, error)
}

// Emails of spec 0046: notices without a link token.
const (
	EmailPasskeyAdded    EmailKind = "passkey_added"
	EmailPasskeyRejected EmailKind = "passkey_rejected"
)
