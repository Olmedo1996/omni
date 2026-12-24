package domain

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Remembered devices (spec 0046): after the second step a person can ask that browser to
// skip it for TrustedDeviceTTL. The time does not move with use.
const (
	TrustedDeviceTTL = 30 * 24 * time.Hour
	// MaxTrustedDevices is how many one person keeps: a new one forgets the oldest use.
	MaxTrustedDevices = 10
	// MaxDeviceLabelLen bounds the readable name of a device.
	MaxDeviceLabelLen = 80
)

// ErrDeviceNotFound means that no remembered device of the person has that id, or that cookie.
var ErrDeviceNotFound = errors.New("identity: trusted device not found")

// TrustedDevice is a browser that skips the second step until ExpiresAt.
type TrustedDevice struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	Label      string
	CreatedAt  time.Time
	LastUsedAt *time.Time
	ExpiresAt  time.Time
	// Current is the device of the request that lists them.
	Current bool
}

// DeviceLabel is a readable name for the browser of userAgent, such as "Chrome on macOS";
// "Browser" when it cannot tell. It never keeps the whole header.
func DeviceLabel(userAgent string) string {
	ua := strings.ToLower(userAgent)
	browser := "Browser"
	switch {
	case strings.Contains(ua, "edg/"):
		browser = "Edge"
	case strings.Contains(ua, "opr/") || strings.Contains(ua, "opera"):
		browser = "Opera"
	case strings.Contains(ua, "firefox/") || strings.Contains(ua, "fxios/"):
		browser = "Firefox"
	case strings.Contains(ua, "chrome/") || strings.Contains(ua, "crios/"):
		browser = "Chrome"
	case strings.Contains(ua, "safari/"):
		browser = "Safari"
	}
	system := ""
	switch {
	case strings.Contains(ua, "iphone") || strings.Contains(ua, "ipad"):
		system = "iOS"
	case strings.Contains(ua, "android"):
		system = "Android"
	case strings.Contains(ua, "mac os x") || strings.Contains(ua, "macintosh"):
		system = "macOS"
	case strings.Contains(ua, "windows"):
		system = "Windows"
	case strings.Contains(ua, "cros"):
		system = "ChromeOS"
	case strings.Contains(ua, "linux"):
		system = "Linux"
	}
	if system == "" {
		return browser
	}
	return browser + " · " + system
}
