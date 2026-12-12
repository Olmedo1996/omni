package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
)

// Spec 0008 configuration: the keys that encrypt the credentials of channel providers
// (ADR-0040). Format of SECRETS_ENCRYPTION_KEYS: "id:base64,id:base64"; the first key
// encrypts and all of them decrypt, so a key is rotated by putting the new one first.

// devEncryptionKey is the fixed, public development key (32 bytes). Credentials sealed
// with it survive restarts in development. Production refuses it.
const devEncryptionKey = "omni-development-encryption-key!"

// DevEncryptionKeys is the SECRETS_ENCRYPTION_KEYS value of development. Exposed for the
// tests that check production rejects it.
func DevEncryptionKeys() string {
	return "1:" + base64.StdEncoding.EncodeToString([]byte(devEncryptionKey))
}

func loadEncryption(cfg *Config, role Role, getenv func(string) string) error {
	strict := cfg.Env == Production && role.needsAuth()
	spec := getenv("SECRETS_ENCRYPTION_KEYS")
	switch {
	case spec == "" && strict:
		return errors.New("config: SECRETS_ENCRYPTION_KEYS is required with APP_ENV=production (id:base64 of 32 bytes; generate one with: openssl rand -base64 32)")
	case spec == "" && role.needsAuth():
		spec = DevEncryptionKeys()
	case spec == "":
		return nil // migrate and cli never open a credential
	}
	if cfg.Env == Production && strings.Contains(spec, base64.StdEncoding.EncodeToString([]byte(devEncryptionKey))) {
		return errors.New("config: SECRETS_ENCRYPTION_KEYS contains the development key, which is public; use your own")
	}
	k, err := credcrypt.NewKeyring(spec)
	if err != nil {
		// NewKeyring's messages name the position of the problem, never the value.
		return fmt.Errorf("config: SECRETS_ENCRYPTION_KEYS: %w", err)
	}
	cfg.Keyring = k
	return nil
}
