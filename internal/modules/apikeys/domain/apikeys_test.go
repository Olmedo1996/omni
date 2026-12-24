package domain

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSecret_RoundTrip(t *testing.T) {
	tenant := uuid.New()
	s, err := NewSecret(tenant, bytes.NewReader(bytes.Repeat([]byte{7}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(s), Prefix) || len(s) != len(Prefix)+64 {
		t.Fatalf("format %q", s)
	}
	got, gotTenant, err := ParseSecret(string(s))
	if err != nil || got != s || gotTenant != tenant {
		t.Fatalf("parse: %v %v", gotTenant, err)
	}
	if len(s.Hash()) != 32 || s.Hint() != string(s)[len(s)-4:] {
		t.Fatal("hash or hint")
	}
	for _, bad := range []string{"", "omni_", "omni_short", "nope_" + string(s)[5:], string(s) + "x"} {
		if _, _, err := ParseSecret(bad); err != ErrInvalidKey {
			t.Fatalf("%q: %v", bad, err)
		}
	}
}

func TestFromHeader(t *testing.T) {
	cases := map[string]string{
		"Bearer omni_abc":  "omni_abc",
		"bearer  omni_abc": "omni_abc",
		"Bearer abc":       "",
		"Basic omni_abc":   "",
		"":                 "",
	}
	for in, want := range cases {
		if got := FromHeader(in); got != want {
			t.Fatalf("%q: %q", in, got)
		}
	}
}

func TestNewKey(t *testing.T) {
	n, err := NewKey{Name: "  Mi   CRM ", ExpiresInDays: 90}.Normalize()
	if err != nil || n.Name != "Mi CRM" {
		t.Fatalf("%v %q", err, n.Name)
	}
	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	if got := n.ExpiresAt(now); got == nil || !got.Equal(now.Add(90*24*time.Hour)) {
		t.Fatal("expiry")
	}
	if (NewKey{Name: "x"}).ExpiresAt(now) != nil {
		t.Fatal("never")
	}
	_, err = NewKey{Name: "", ExpiresInDays: 7}.Normalize()
	ve, ok := err.(*ValidationError)
	if !ok || len(ve.Fields) != 2 {
		t.Fatalf("%v", err)
	}
}

func TestStateAt(t *testing.T) {
	now := time.Now()
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	if (Key{}).StateAt(now) != StateActive || (Key{ExpiresAt: &future}).StateAt(now) != StateActive {
		t.Fatal("active")
	}
	if (Key{ExpiresAt: &past}).StateAt(now) != StateExpired || (Key{RevokedAt: &past}).StateAt(now) != StateRevoked {
		t.Fatal("expired or revoked")
	}
}
