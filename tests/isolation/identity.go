package isolation

import (
	"strings"

	"github.com/Olmedo1996/omni/tests/testkit"
)

// identity is about people, not companies: no operation of its receives one.
func identityModule() Module {
	// A token with the right shape that matches nothing.
	token := strings.Repeat("A", 43)
	body := func(m map[string]any) func(Company) map[string]any {
		return func(Company) map[string]any { return m }
	}
	user := func(id string, b func(Company) map[string]any) Operation {
		return Operation{ID: id, Class: User, CompanyRef: NoCompanyRef, Body: b}
	}
	public := func(id string, b func(Company) map[string]any) Operation {
		return Operation{ID: id, Class: Public, CompanyRef: NoCompanyRef, Body: b}
	}
	return Module{
		Name: "identity",
		Operations: []Operation{
			user("getMe", nil),
			user("updateMe", body(map[string]any{"display_name": "New name"})),
			user("logout", nil),
			user("changePassword", body(map[string]any{"current_password": testkit.Password, "new_password": "another correct horse"})),
			user("listSessions", nil),
			{ID: "revokeSession", Class: User, CompanyRef: NoCompanyRef, NotACompany: "the id is a session of the person"},
			user("revokeOtherSessions", nil),
			public("signup", body(map[string]any{"email": "newcomer@example.com", "display_name": "Newcomer", "password": testkit.Password})),
			public("verifyEmail", body(map[string]any{"token": token})),
			public("resendVerification", func(c Company) map[string]any { return map[string]any{"email": c.AdminEmail} }),
			public("login", func(c Company) map[string]any {
				return map[string]any{"email": c.AdminEmail, "password": testkit.Password}
			}),
			public("forgotPassword", func(c Company) map[string]any { return map[string]any{"email": c.AdminEmail} }),
			public("resetPassword", body(map[string]any{"token": token, "password": testkit.Password})),
		},
		Jobs: []Job{
			{Kind: "identity.send_verification_email", Class: SystemJob},
			{Kind: "identity.send_account_exists", Class: SystemJob},
			{Kind: "identity.send_password_reset", Class: SystemJob},
			{Kind: "identity.send_finish_signup", Class: SystemJob},
			{Kind: "identity.cleanup_auth", Class: SystemJob},
		},
	}
}
