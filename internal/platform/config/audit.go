package config

import (
	"fmt"
	"strconv"
	"strings"
)

// Audit configures the company audit log (spec 0050).
type Audit struct {
	// RetentionDays is AUDIT_RETENTION_DAYS: how long entries are kept (365 by default,
	// between 30 and 3650).
	RetentionDays int
	// FullIP is AUDIT_FULL_IP=true: keep whole client addresses instead of /24 and /48.
	FullIP bool
}

// DefaultAuditRetentionDays is the retention of the audit log by default.
const DefaultAuditRetentionDays = 365

func loadAudit(cfg *Config, getenv func(string) string) error {
	cfg.Audit = Audit{RetentionDays: DefaultAuditRetentionDays}
	if v := strings.TrimSpace(getenv("AUDIT_RETENTION_DAYS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 30 || n > 3650 {
			return fmt.Errorf("config: AUDIT_RETENTION_DAYS %q must be a number of days between 30 and 3650", v)
		}
		cfg.Audit.RetentionDays = n
	}
	switch v := strings.ToLower(strings.TrimSpace(getenv("AUDIT_FULL_IP"))); v {
	case "", "false":
	case "true":
		cfg.Audit.FullIP = true
	default:
		return fmt.Errorf("config: AUDIT_FULL_IP %q must be true or false", v)
	}
	return nil
}
