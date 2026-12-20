package domain

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// The SHA-1 vectors of RFC 6238 appendix B; the RFC prints 8 digits, an app shows the last 6.
func TestTOTPCode_RFC6238Vectors(t *testing.T) {
	secret := []byte("12345678901234567890")
	cases := map[int64]string{
		59:         "287082",
		1111111109: "081804",
		1111111111: "050471",
		1234567890: "005924",
		2000000000: "279037",
	}
	for unix, want := range cases {
		if got := TOTPCode(secret, TOTPStepAt(time.Unix(unix, 0))); got != want {
			t.Errorf("time %d: code %s, want %s", unix, got, want)
		}
	}
}

func TestMatchTOTP_AcceptsOneStepOfDriftEitherWay(t *testing.T) {
	secret := []byte("12345678901234567890")
	now := time.Unix(1_700_000_000, 0)
	cur := TOTPStepAt(now)
	for _, d := range []int64{-1, 0, 1} {
		step, ok := MatchTOTP(secret, TOTPCode(secret, cur+d), now)
		if !ok || step != cur+d {
			t.Errorf("drift %d: step %d ok %v", d, step, ok)
		}
	}
	for _, d := range []int64{-2, 2} {
		if _, ok := MatchTOTP(secret, TOTPCode(secret, cur+d), now); ok {
			t.Errorf("drift %d accepted", d)
		}
	}
	if _, ok := MatchTOTP(secret, "12345", now); ok {
		t.Error("five digits accepted")
	}
	code := TOTPCode(secret, cur)
	if _, ok := MatchTOTP(secret, code[:3]+" "+code[3:], now); !ok {
		t.Error("code with a space rejected")
	}
}

func TestBackupCodes_DistinctAndNormalized(t *testing.T) {
	codes, err := NewBackupCodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != BackupCodeCount {
		t.Fatalf("%d codes", len(codes))
	}
	seen := map[string]bool{}
	for _, c := range codes {
		n, ok := NormalizeBackupCode(strings.ToLower(c))
		if !ok || len(n) != BackupCodeLen || seen[n] {
			t.Fatalf("code %q normalized to %q ok %v", c, n, ok)
		}
		seen[n] = true
	}
	if _, ok := NormalizeBackupCode("ABCDE-FGHJ0"); ok {
		t.Error("a zero is not in the alphabet")
	}
	a, b := uuid.New(), uuid.New()
	if string(HashBackupCode(a, "ABCDEFGHJK")) == string(HashBackupCode(b, "ABCDEFGHJK")) {
		t.Error("two people's equal codes share a hash")
	}
}

func TestOTPAuthURL_HasIssuerLabelAndSecret(t *testing.T) {
	u := OTPAuthURL([]byte("12345678901234567890"), "ana@example.com")
	for _, want := range []string{"otpauth://totp/omni:ana@example.com?", "secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", "issuer=omni", "digits=6", "period=30"} {
		if !strings.Contains(u, want) {
			t.Errorf("%s lacks %s", u, want)
		}
	}
	if got := SecretText([]byte("12345678901234567890")); !strings.HasPrefix(got, "GEZD GNBV ") {
		t.Errorf("secret text %q", got)
	}
}

func TestPasswordFingerprint_ChangesWithTheHash(t *testing.T) {
	if string(PasswordFingerprint("a")) == string(PasswordFingerprint("b")) {
		t.Error("same fingerprint for two hashes")
	}
}
