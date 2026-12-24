package config

import (
	"fmt"
	netmail "net/mail"
	"strings"
)

// Ops configures the operator alerts of the installation (spec 0047).
type Ops struct {
	// AlertEmail is OPS_ALERT_EMAIL, where the alert emails of the checks go. Empty: the
	// checks run and omni ops status shows them, but no email goes out.
	AlertEmail string
	// AlertLocale is OPS_ALERT_LOCALE, es (default) or en.
	AlertLocale string
}

func loadOps(cfg *Config, getenv func(string) string) error {
	o := Ops{AlertEmail: strings.TrimSpace(getenv("OPS_ALERT_EMAIL")), AlertLocale: "es"}
	if o.AlertEmail != "" {
		addr, err := netmail.ParseAddress(o.AlertEmail)
		if err != nil || addr.Address != o.AlertEmail {
			return fmt.Errorf("config: OPS_ALERT_EMAIL must be one email address, without a name")
		}
	}
	if v := strings.TrimSpace(getenv("OPS_ALERT_LOCALE")); v != "" {
		if v != "es" && v != "en" {
			return fmt.Errorf("config: OPS_ALERT_LOCALE %q must be es or en", v)
		}
		o.AlertLocale = v
	}
	cfg.Ops = o
	return nil
}
