package domain

import (
	"encoding/base64"
	"net/url"
	"strings"
)

// pushHosts are the push services of the browsers people use (spec 0030 §5.9). Accepting any
// host would let a subscription make the server call any address.
var (
	pushHosts        = []string{"fcm.googleapis.com", "updates.push.services.mozilla.com", "web.push.apple.com"}
	pushHostSuffixes = []string{".push.services.mozilla.com", ".notify.windows.com", ".push.apple.com"}
)

// Subscription is a browser that receives pushes.
type Subscription struct {
	Endpoint, P256DH, Auth string
}

// ValidateSubscription checks the endpoint and keys a browser sent. anyHost accepts any
// HTTPS or HTTP endpoint (local trials and E2E with a fake push service).
func ValidateSubscription(s Subscription, anyHost bool) error {
	if len(s.Endpoint) > 1024 {
		return ErrInvalidEndpoint
	}
	u, err := url.Parse(s.Endpoint)
	if err != nil || u.Host == "" || u.User != nil {
		return ErrInvalidEndpoint
	}
	switch {
	case anyHost:
		if u.Scheme != "https" && u.Scheme != "http" {
			return ErrInvalidEndpoint
		}
	case u.Scheme != "https" || u.Port() != "" || !knownPushHost(u.Hostname()):
		return ErrInvalidEndpoint
	}
	key, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s.P256DH, "="))
	if err != nil || len(key) != 65 || key[0] != 4 {
		return ErrInvalidEndpoint // an uncompressed P-256 point
	}
	auth, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s.Auth, "="))
	if err != nil || len(auth) != 16 {
		return ErrInvalidEndpoint
	}
	return nil
}

func knownPushHost(host string) bool {
	host = strings.ToLower(host)
	for _, h := range pushHosts {
		if host == h {
			return true
		}
	}
	for _, s := range pushHostSuffixes {
		if strings.HasSuffix(host, s) {
			return true
		}
	}
	return false
}

// BrowserFamily names the browser of a user agent for the list of devices (no version, no
// system details).
func BrowserFamily(userAgent string) string {
	ua := strings.ToLower(userAgent)
	switch {
	case strings.Contains(ua, "edg/"):
		return "Edge"
	case strings.Contains(ua, "firefox/"):
		return "Firefox"
	case strings.Contains(ua, "chrome/") || strings.Contains(ua, "crios/"):
		return "Chrome"
	case strings.Contains(ua, "safari/"):
		return "Safari"
	}
	return ""
}
