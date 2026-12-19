package config

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// DefaultNotifyEmailDelay is how long a notice waits unread before its email (spec 0030 §5.8).
const DefaultNotifyEmailDelay = 5 * time.Minute

// Notifications configures the notices of spec 0030: the delayed email and the browser push.
type Notifications struct {
	// EmailDelay is NOTIFY_EMAIL_DELAY (5 minutes by default, between 10 seconds and a day).
	EmailDelay time.Duration
	// VAPIDPublicKey and VAPIDPrivateKey (VAPID_PUBLIC_KEY, VAPID_PRIVATE_KEY) sign browser
	// pushes: base64url, an uncompressed P-256 point and its 32-byte scalar. Both empty: no
	// push, everything else works.
	VAPIDPublicKey, VAPIDPrivateKey string
	// AllowAnyPushEndpoint (PUSH_ALLOW_ANY_ENDPOINT) accepts push endpoints of any host, for
	// local trials and E2E with the fake push service. Never in production.
	AllowAnyPushEndpoint bool
}

// PushConfigured reports whether browser pushes can be signed.
func (n Notifications) PushConfigured() bool { return n.VAPIDPrivateKey != "" }

func loadNotifications(cfg *Config, getenv func(string) string) error {
	n := Notifications{
		EmailDelay:      DefaultNotifyEmailDelay,
		VAPIDPublicKey:  strings.TrimSpace(getenv("VAPID_PUBLIC_KEY")),
		VAPIDPrivateKey: strings.TrimSpace(getenv("VAPID_PRIVATE_KEY")),
	}
	if v := strings.TrimSpace(getenv("NOTIFY_EMAIL_DELAY")); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < 10*time.Second || d > 24*time.Hour {
			return fmt.Errorf("config: NOTIFY_EMAIL_DELAY %q must be a duration between 10s and 24h", v)
		}
		n.EmailDelay = d
	}
	if v := strings.TrimSpace(getenv("PUSH_ALLOW_ANY_ENDPOINT")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("config: PUSH_ALLOW_ANY_ENDPOINT %q must be true or false", v)
		}
		if b && cfg.Env == Production {
			return fmt.Errorf("config: PUSH_ALLOW_ANY_ENDPOINT cannot be true in production")
		}
		n.AllowAnyPushEndpoint = b
	}
	if (n.VAPIDPublicKey == "") != (n.VAPIDPrivateKey == "") {
		return fmt.Errorf("config: VAPID_PUBLIC_KEY and VAPID_PRIVATE_KEY go together")
	}
	if n.VAPIDPrivateKey != "" {
		if err := checkVAPID(n.VAPIDPublicKey, n.VAPIDPrivateKey); err != nil {
			return err
		}
	}
	cfg.Notifications = n
	return nil
}

// checkVAPID checks that the keys are a P-256 pair in base64url.
func checkVAPID(public, private string) error {
	priv, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(private, "="))
	if err != nil {
		return fmt.Errorf("config: VAPID_PRIVATE_KEY must be base64url")
	}
	key, err := ecdh.P256().NewPrivateKey(priv)
	if err != nil {
		return fmt.Errorf("config: VAPID_PRIVATE_KEY is not a P-256 key")
	}
	pub, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(public, "="))
	if err != nil {
		return fmt.Errorf("config: VAPID_PUBLIC_KEY must be base64url")
	}
	if string(key.PublicKey().Bytes()) != string(pub) {
		return fmt.Errorf("config: VAPID_PUBLIC_KEY does not match VAPID_PRIVATE_KEY")
	}
	return nil
}

// GenerateVAPID returns a new VAPID key pair in base64url (omni config secrets).
func GenerateVAPID() (public, private string, err error) {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	return base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(key.Bytes()), nil
}
