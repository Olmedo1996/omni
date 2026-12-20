package domain

import (
	"strings"
	"time"
)

// Role names, the same as the tenancy module's (kept as strings here: the domain does
// not import other modules).
const (
	RoleAdmin      = "admin"
	RoleSupervisor = "supervisor"
	RoleAgent      = "agent"
)

func validRole(r string) bool { return r == RoleAdmin || r == RoleSupervisor || r == RoleAgent }

// MappingRule gives Role to people in Group.
type MappingRule struct {
	Group string `json:"group"`
	Role  string `json:"role"`
}

// MaxMappingRules bounds the role mapping list.
const MaxMappingRules = 50

// Settings are how people sign in to one company (tenant_auth_settings).
type Settings struct {
	PasswordLoginEnabled bool
	SSOOnly              bool
	SSOAppliesToAdmins   bool
	SessionMaxHours      int
	AutoProvision        bool
	DefaultRole          string
	RoleMapping          []MappingRule
	RequireGroup         bool
	// MFARequired makes two-step sign-in mandatory for password sessions (spec 0036).
	MFARequired bool
	Version     int32
}

// DefaultSettings are those of a company that never saved any (decisions of §15).
func DefaultSettings() Settings {
	return Settings{
		PasswordLoginEnabled: true, SessionMaxHours: 12, AutoProvision: true,
		DefaultRole: RoleAgent, RoleMapping: []MappingRule{}, Version: 1, // the row's default
	}
}

// Validate checks the editable fields and normalizes the mapping.
func (s *Settings) Validate() error {
	var errs []error
	if s.SessionMaxHours < 1 || s.SessionMaxHours > 72 {
		errs = append(errs, FieldErr("sso_session_max_hours", CodeOutOfRange))
	}
	if !validRole(s.DefaultRole) {
		errs = append(errs, FieldErr("default_role", CodeInvalidRole))
	}
	if len(s.RoleMapping) > MaxMappingRules {
		errs = append(errs, FieldErr("role_mapping", CodeTooLong))
	}
	for i := range s.RoleMapping {
		s.RoleMapping[i].Group = strings.TrimSpace(s.RoleMapping[i].Group)
		g := s.RoleMapping[i].Group
		if g == "" || len(g) > 255 {
			errs = append(errs, FieldErr("role_mapping", CodeInvalid))
			break
		}
		if !validRole(s.RoleMapping[i].Role) {
			errs = append(errs, FieldErr("role_mapping", CodeInvalidRole))
			break
		}
	}
	if s.RequireGroup && len(s.RoleMapping) == 0 {
		errs = append(errs, FieldErr("require_group", CodeInvalid))
	}
	if s.RoleMapping == nil {
		s.RoleMapping = []MappingRule{}
	}
	return Collect(errs...)
}

// MappedRole returns the role the mapping gives to someone in groups: the strongest
// role among the rules that match (admin before supervisor before agent), "" when none
// matches. Group names compare exactly: providers send ids or names as configured.
func (s Settings) MappedRole(groups []string) string {
	if len(s.RoleMapping) == 0 || len(groups) == 0 {
		return ""
	}
	in := make(map[string]bool, len(groups))
	for _, g := range groups {
		in[g] = true
	}
	best := ""
	for _, r := range s.RoleMapping {
		if in[r.Group] && rank(r.Role) > rank(best) {
			best = r.Role
		}
	}
	return best
}

func rank(r string) int {
	switch r {
	case RoleAdmin:
		return 3
	case RoleSupervisor:
		return 2
	case RoleAgent:
		return 1
	}
	return 0
}

// Restricted reports whether passwords stop working for this company: "SSO only", or
// the password method switched off (spec 0022 §5.5).
func (s Settings) Restricted() bool { return s.SSOOnly || !s.PasswordLoginEnabled }

// SessionMax is the maximum age of an SSO session in a restricted company.
func (s Settings) SessionMax() time.Duration { return time.Duration(s.SessionMaxHours) * time.Hour }

// Session is how the current session was opened.
type Session struct {
	OIDC            bool
	TenantID        string // company whose provider opened it ("" for passwords)
	AuthenticatedAt time.Time
	// MFAEnabled says whether the person has two-step sign-in on (spec 0036).
	MFAEnabled bool
}

// NeedsMFA reports whether a session must set two-step sign-in up before acting on a
// company with these settings: the company requires it, the session was opened with a
// password and the person has none. A session opened by a provider is exempt: the provider
// asks its own second factor (spec 0036 §15 P4).
func (s Settings) NeedsMFA(sess Session) bool { return s.MFARequired && !sess.OIDC && !sess.MFAEnabled }

// Allows reports whether a session may act on a company with these settings, for a
// member with role (spec 0022 §5.5). Admins keep passwords unless SSOAppliesToAdmins.
func (s Settings) Allows(tenantID, role string, sess Session, now time.Time) bool {
	if !s.Restricted() {
		return true
	}
	if role == RoleAdmin && !s.SSOAppliesToAdmins {
		return true
	}
	return sess.OIDC && sess.TenantID == tenantID && now.Sub(sess.AuthenticatedAt) < s.SessionMax()
}
