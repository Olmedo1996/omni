// Package webauthn runs the passkey ceremonies of spec 0046 with go-webauthn (ADR-0050).
// It is the only package of omni that imports the library.
package webauthn

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"
	gowebauthn "github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// Ceremonies implements app.WebAuthn for one dashboard address.
type Ceremonies struct {
	w *gowebauthn.WebAuthn
}

var _ app.WebAuthn = (*Ceremonies)(nil)

// New binds the passkeys to the dashboard at publicURL: its host is the relying party id
// and its origin the only one accepted. nil, nil without an address.
func New(publicURL *url.URL) (*Ceremonies, error) {
	if publicURL == nil || publicURL.Hostname() == "" {
		return nil, nil
	}
	w, err := gowebauthn.New(&gowebauthn.Config{
		RPID:          publicURL.Hostname(),
		RPDisplayName: "omni",
		RPOrigins:     []string{publicURL.Scheme + "://" + publicURL.Host},
	})
	if err != nil {
		return nil, fmt.Errorf("identity: webauthn config: %w", err)
	}
	return &Ceremonies{w: w}, nil
}

// user is a person as the library sees them.
type user struct {
	u     app.WebAuthnUser
	creds []gowebauthn.Credential
}

func (u user) WebAuthnID() []byte                           { return u.u.ID[:] }
func (u user) WebAuthnName() string                         { return u.u.Email }
func (u user) WebAuthnDisplayName() string                  { return displayName(u.u) }
func (u user) WebAuthnCredentials() []gowebauthn.Credential { return u.creds }

func displayName(u app.WebAuthnUser) string {
	if u.DisplayName != "" {
		return u.DisplayName
	}
	return u.Email
}

// toUser decodes the stored credentials; the counter of the column is the one that counts.
func toUser(u app.WebAuthnUser) (user, error) {
	out := user{u: u, creds: make([]gowebauthn.Credential, 0, len(u.Passkeys))}
	for _, p := range u.Passkeys {
		var c gowebauthn.Credential
		if err := json.Unmarshal(p.Record, &c); err != nil {
			return user{}, fmt.Errorf("identity: decode passkey %s: %w", p.ID, err)
		}
		c.Authenticator.SignCount = p.SignCount
		out.creds = append(out.creds, c)
	}
	return out, nil
}

var credentialParams = []protocol.CredentialParameter{
	{Type: protocol.PublicKeyCredentialType, Algorithm: webauthncose.AlgES256},
	{Type: protocol.PublicKeyCredentialType, Algorithm: webauthncose.AlgEdDSA},
	{Type: protocol.PublicKeyCredentialType, Algorithm: webauthncose.AlgRS256},
}

// BeginRegistration asks for a discoverable passkey verified by the person, without
// attestation, excluding the ones they have.
func (c *Ceremonies) BeginRegistration(u app.WebAuthnUser) ([]byte, []byte, error) {
	wu, err := toUser(u)
	if err != nil {
		return nil, nil, err
	}
	exclude := make([]protocol.CredentialDescriptor, len(wu.creds))
	for i := range wu.creds {
		exclude[i] = wu.creds[i].Descriptor()
	}
	creation, session, err := c.w.BeginRegistration(wu,
		gowebauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			RequireResidentKey: protocol.ResidentKeyRequired(),
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			UserVerification:   protocol.VerificationRequired,
		}),
		gowebauthn.WithConveyancePreference(protocol.PreferNoAttestation),
		gowebauthn.WithCredentialParameters(credentialParams),
		gowebauthn.WithExclusions(exclude),
	)
	if err != nil {
		return nil, nil, err
	}
	return marshal(creation, session)
}

// FinishRegistration verifies the new credential.
func (c *Ceremonies) FinishRegistration(u app.WebAuthnUser, sessionJSON, response []byte) (app.VerifiedPasskey, error) {
	var session gowebauthn.SessionData
	if err := json.Unmarshal(sessionJSON, &session); err != nil {
		return app.VerifiedPasskey{}, fmt.Errorf("identity: decode webauthn session: %w", err)
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(response)
	if err != nil {
		return app.VerifiedPasskey{}, domain.ErrPasskeyInvalid
	}
	if !parsed.Response.AttestationObject.AuthData.Flags.HasUserVerified() {
		return app.VerifiedPasskey{}, domain.ErrUserVerificationRequired
	}
	wu, err := toUser(u)
	if err != nil {
		return app.VerifiedPasskey{}, err
	}
	cred, err := c.w.CreateCredential(wu, session, parsed)
	if err != nil {
		return app.VerifiedPasskey{}, domain.ErrPasskeyInvalid
	}
	return verified(cred)
}

// BeginLogin asks for a verified passkey of u, or of anyone.
func (c *Ceremonies) BeginLogin(u *app.WebAuthnUser) ([]byte, []byte, error) {
	uv := gowebauthn.WithUserVerification(protocol.VerificationRequired)
	if u == nil {
		assertion, session, err := c.w.BeginDiscoverableLogin(uv)
		if err != nil {
			return nil, nil, err
		}
		return marshal(assertion, session)
	}
	wu, err := toUser(*u)
	if err != nil {
		return nil, nil, err
	}
	assertion, session, err := c.w.BeginLogin(wu, uv)
	if err != nil {
		return nil, nil, err
	}
	return marshal(assertion, session)
}

// FinishLogin verifies an answer for u, or for the owner find returns.
func (c *Ceremonies) FinishLogin(u *app.WebAuthnUser, sessionJSON, response []byte, find app.FindPasskey) (uuid.UUID, app.VerifiedPasskey, error) {
	var session gowebauthn.SessionData
	if err := json.Unmarshal(sessionJSON, &session); err != nil {
		return uuid.Nil, app.VerifiedPasskey{}, fmt.Errorf("identity: decode webauthn session: %w", err)
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(response)
	if err != nil {
		return uuid.Nil, app.VerifiedPasskey{}, domain.ErrPasskeyInvalid
	}
	if !parsed.Response.AuthenticatorData.Flags.HasUserVerified() {
		return uuid.Nil, app.VerifiedPasskey{}, domain.ErrUserVerificationRequired
	}
	var lookupErr error
	var owner user
	var cred *gowebauthn.Credential
	if u != nil {
		if owner, err = toUser(*u); err != nil {
			return uuid.Nil, app.VerifiedPasskey{}, err
		}
		cred, err = c.w.ValidateLogin(owner, session, parsed)
	} else {
		handler := func(rawID, userHandle []byte) (gowebauthn.User, error) {
			found, err := find(rawID, userHandle)
			if err == nil {
				owner, err = toUser(found)
			}
			if err != nil {
				lookupErr = err
				return nil, err
			}
			return owner, nil
		}
		_, cred, err = c.w.ValidatePasskeyLogin(handler, session, parsed)
	}
	if lookupErr != nil && !errors.Is(lookupErr, domain.ErrPasskeyInvalid) {
		return uuid.Nil, app.VerifiedPasskey{}, lookupErr // the database, not the answer
	}
	if err != nil {
		return uuid.Nil, app.VerifiedPasskey{}, domain.ErrPasskeyInvalid
	}
	v, err := verified(cred)
	// The library keeps the stored counter when the new one is lower: report the one the
	// authenticator sent, so the service can refuse it (spec 0046 §5).
	v.SignCount = parsed.Response.AuthenticatorData.Counter
	return owner.u.ID, v, err
}

func verified(cred *gowebauthn.Credential) (app.VerifiedPasskey, error) {
	record, err := json.Marshal(cred)
	if err != nil {
		return app.VerifiedPasskey{}, fmt.Errorf("identity: encode passkey: %w", err)
	}
	v := app.VerifiedPasskey{
		CredentialID: cred.ID, Record: record, SignCount: cred.Authenticator.SignCount,
		BackupEligible: cred.Flags.BackupEligible, BackupState: cred.Flags.BackupState,
	}
	if id, err := uuid.FromBytes(cred.Authenticator.AAGUID); err == nil && id != uuid.Nil {
		v.AAGUID = &id
	}
	return v, nil
}

func marshal(options any, session *gowebauthn.SessionData) ([]byte, []byte, error) {
	o, err := json.Marshal(options)
	if err != nil {
		return nil, nil, err
	}
	s, err := json.Marshal(session)
	return o, s, err
}
