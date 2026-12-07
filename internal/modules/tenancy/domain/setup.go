package domain

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"strings"
)

// setupCodeLen is the number of base32 characters of the installation code.
const setupCodeLen = 20

// setupCodeLabel makes the code different from any other use of AUTH_SECRET.
const setupCodeLabel = "omni-setup-v1"

func rawSetupCode(secret []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(setupCodeLabel))
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(mac.Sum(nil))[:setupCodeLen]
}

// SetupCode is the installation code of /setup: HMAC-SHA256(AUTH_SECRET, "omni-setup-v1")
// in base32, its first 20 characters, in groups of 4 ("ABCD-EFGH-…"). Every process
// computes the same one without storing it (spec 0004 §5).
func SetupCode(secret []byte) string {
	raw := rawSetupCode(secret)
	groups := make([]string, 0, setupCodeLen/4)
	for i := 0; i < setupCodeLen; i += 4 {
		groups = append(groups, raw[i:i+4])
	}
	return strings.Join(groups, "-")
}

// CheckSetupCode compares input with the installation code in constant time. Case,
// dashes and spaces are ignored.
func CheckSetupCode(secret []byte, input string) bool {
	clean := strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' {
			return -1
		}
		return r
	}, strings.ToUpper(input))
	return subtle.ConstantTimeCompare([]byte(clean), []byte(rawSetupCode(secret))) == 1
}
