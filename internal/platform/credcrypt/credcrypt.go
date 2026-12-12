// Package credcrypt encrypts the credentials of channel providers before they are stored
// (spec 0008, ADR-0040): AES-256-GCM, a keyring with rotation, and an authenticated
// context ("AAD") that ties every blob to its company, its row and its purpose, so a
// blob copied to another row does not open.
//
// A note for learning Go: GCM is "authenticated encryption": Open fails if a single
// bit of the blob or of the AAD changed, so there is no way to get garbage back.
package credcrypt

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

// formatV1 is the first byte of every blob: 0x01 ‖ nonce(12) ‖ ciphertext ‖ tag(16).
// It is also authenticated, so a blob cannot be downgraded to another version.
const (
	formatV1  = 1
	keyLen    = 32
	nonceLen  = 12
	tagLen    = 16
	minBlob   = 1 + nonceLen + tagLen
	maxKeyID  = math.MaxInt16
	aadPrefix = 32
)

var (
	// ErrUnknownKey means the blob was sealed with a key this process does not have.
	ErrUnknownKey = errors.New("credcrypt: unknown encryption key")
	// ErrDecrypt means the blob is damaged, or was sealed for another company, row or purpose.
	ErrDecrypt = errors.New("credcrypt: cannot decrypt")
)

// Keyring holds the encryption keys by id. The first one seals; all of them open.
// Its text forms never include key material.
type Keyring struct {
	current int16
	aeads   map[int16]cipher.AEAD
}

// NewKeyring parses "id:base64,id:base64": ids 1–32767 and unique, 32 bytes per key, at
// least one. The first is the key used to seal. Errors never include the input.
func NewKeyring(spec string) (*Keyring, error) {
	k := &Keyring{aeads: map[int16]cipher.AEAD{}}
	for i, part := range strings.Split(spec, ",") {
		idText, keyText, ok := strings.Cut(strings.TrimSpace(part), ":")
		if !ok {
			return nil, fmt.Errorf("credcrypt: key %d is not in the form id:base64", i+1)
		}
		id64, err := strconv.ParseInt(strings.TrimSpace(idText), 10, 16) // fails above 32767
		if err != nil || id64 < 1 {
			return nil, fmt.Errorf("credcrypt: key %d has an id outside 1-%d", i+1, maxKeyID)
		}
		id := int16(id64)
		raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(keyText))
		if err != nil || len(raw) != keyLen {
			return nil, fmt.Errorf("credcrypt: key %d (id %d) must be %d bytes in base64", i+1, id, keyLen)
		}
		if _, dup := k.aeads[id]; dup {
			return nil, fmt.Errorf("credcrypt: key id %d is repeated", id)
		}
		block, err := aes.NewCipher(raw)
		if err != nil {
			return nil, errors.New("credcrypt: cannot use the key")
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return nil, errors.New("credcrypt: cannot use the key")
		}
		k.aeads[id] = gcm
		if i == 0 {
			k.current = id
		}
	}
	return k, nil
}

// CurrentID is the id of the key that seals.
func (k *Keyring) CurrentID() int16 {
	if k == nil {
		return 0
	}
	return k.current
}

// Seal encrypts plaintext bound to aad and returns the blob and the id of the key used,
// which must be stored next to it.
func (k *Keyring) Seal(plaintext, aad []byte) (blob []byte, keyID int16, err error) {
	if k == nil || k.aeads[k.current] == nil {
		return nil, 0, errors.New("credcrypt: no keyring")
	}
	gcm := k.aeads[k.current]
	out := make([]byte, 1+nonceLen, 1+nonceLen+len(plaintext)+tagLen)
	out[0] = formatV1
	if _, err := rand.Read(out[1:]); err != nil {
		return nil, 0, errors.New("credcrypt: no randomness")
	}
	// The version byte is part of what is authenticated, after the caller's AAD.
	return gcm.Seal(out, out[1:1+nonceLen], plaintext, withVersion(aad)), k.current, nil
}

// Open decrypts a blob sealed with key keyID and the same aad.
func (k *Keyring) Open(blob, aad []byte, keyID int16) ([]byte, error) {
	if k == nil {
		return nil, ErrUnknownKey
	}
	gcm := k.aeads[keyID]
	if gcm == nil {
		return nil, ErrUnknownKey
	}
	if len(blob) < minBlob || blob[0] != formatV1 {
		return nil, ErrDecrypt
	}
	plain, err := gcm.Open(nil, blob[1:1+nonceLen], blob[1+nonceLen:], withVersion(aad))
	if err != nil {
		return nil, ErrDecrypt
	}
	return plain, nil
}

func withVersion(aad []byte) []byte {
	out := make([]byte, 0, len(aad)+1)
	out = append(out, formatV1)
	return append(out, aad...)
}

// AAD builds the authenticated context of a blob: company (16 bytes) ‖ row (16 bytes) ‖
// purpose. The first two have a fixed length, so two different contexts can never
// produce the same bytes by moving a byte from one field to the next.
func AAD(tenantID, rowID uuid.UUID, purpose string) []byte {
	out := make([]byte, 0, aadPrefix+len(purpose))
	out = append(out, tenantID[:]...)
	out = append(out, rowID[:]...)
	return append(out, purpose...)
}

// String keeps the keys out of logs and %v dumps.
func (k *Keyring) String() string { return "credcrypt.Keyring(redacted)" }

// GoString keeps the keys out of %#v dumps.
func (k *Keyring) GoString() string { return k.String() }

// Format implements fmt.Formatter so no verb prints the struct fields.
func (k *Keyring) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(k.String())) }
