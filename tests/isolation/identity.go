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
			// Spec 0046: remembered devices are the person's, like the sessions.
			user("listTrustedDevices", nil),
			user("forgetTrustedDevices", nil),
			{ID: "forgetTrustedDevice", Class: User, CompanyRef: NoCompanyRef, NotACompany: "the id is a remembered device of the person"},
			public("signup", body(map[string]any{"email": "newcomer@example.com", "display_name": "Newcomer", "password": testkit.Password})),
			public("verifyEmail", body(map[string]any{"token": token})),
			public("resendVerification", func(c Company) map[string]any { return map[string]any{"email": c.AdminEmail} }),
			public("login", func(c Company) map[string]any {
				return map[string]any{"email": c.AdminEmail, "password": testkit.Password}
			}),
			public("forgotPassword", func(c Company) map[string]any { return map[string]any{"email": c.AdminEmail} }),
			public("resetPassword", body(map[string]any{"token": token, "password": testkit.Password})),
			// Spec 0036: two-step sign-in is the person's; the second step of a login is public and
			// names a challenge, never a company.
			user("getMFA", nil),
			user("startMFA", body(map[string]any{"password": testkit.Password})),
			user("verifyMFA", body(map[string]any{"code": "000000"})),
			user("disableMFA", body(map[string]any{"password": testkit.Password, "code": "000000"})),
			user("regenerateBackupCodes", body(map[string]any{"code": "000000"})),
			public("loginMFA", body(map[string]any{"challenge": token, "code": "000000"})),
			public("loginMFAEnroll", body(map[string]any{"challenge": token})),
			// Spec 0046: passkeys are the person's; signing in with one names no company.
			user("listPasskeys", nil),
			user("startPasskeyRegistration", body(map[string]any{"password": testkit.Password})),
			user("addPasskey", body(map[string]any{"token": token, "credential": map[string]any{}})),
			{ID: "renamePasskey", Class: User, CompanyRef: NoCompanyRef, NotACompany: "the id is a passkey of the person", Body: body(map[string]any{"name": "Phone"})},
			{ID: "removePasskey", Class: User, CompanyRef: NoCompanyRef, NotACompany: "the id is a passkey of the person", Body: body(map[string]any{"password": testkit.Password})},
			public("startPasskeyLogin", body(map[string]any{})),
			public("loginPasskey", body(map[string]any{"token": token, "credential": map[string]any{}})),
		},
		Jobs: []Job{
			{Kind: "identity.send_verification_email", Class: SystemJob},
			{Kind: "identity.send_account_exists", Class: SystemJob},
			{Kind: "identity.send_password_reset", Class: SystemJob},
			{Kind: "identity.send_finish_signup", Class: SystemJob},
			{Kind: "identity.send_mfa_enabled", Class: SystemJob},
			{Kind: "identity.send_mfa_disabled", Class: SystemJob},
			{Kind: "identity.send_mfa_reset", Class: SystemJob},
			{Kind: "identity.send_mfa_backup_code_used", Class: SystemJob},
			{Kind: "identity.send_passkey_added", Class: SystemJob},
			{Kind: "identity.send_passkey_rejected", Class: SystemJob},
			{Kind: "identity.cleanup_auth", Class: SystemJob},
		},
	}
}
