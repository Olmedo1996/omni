package isolation

import (
	"fmt"

	"github.com/Olmedo1996/omni/tests/testkit"
)

// privacyModule registers the sensitive data rules of spec 0066. The rules are the company's
// own: a rule named with the company's mark must never show in another company.
func privacyModule() Module {
	return Module{
		Name: "privacy",
		Seed: seedPrivacy,
		Operations: []Operation{
			{ID: "getPrivacySettings", Class: Tenant},
			{ID: "putPrivacySettings", Class: Tenant,
				Body: func(c Company) map[string]any {
					return map[string]any{"rules": []string{"card"}, "custom": []map[string]string{{"name": c.Mark + " rule", "pattern": "ISO-[0-9]{4}"}}, "version": 1}
				}},
			{ID: "testPrivacyRules", Class: Tenant, ReadOnly: "tries rules on a text and stores nothing",
				Body: func(c Company) map[string]any {
					return map[string]any{"text": c.Mark + " 4509 9535 6623 3704", "rules": []string{"card"}, "custom": []map[string]string{}}
				}},
		},
	}
}

func seedPrivacy(e *testkit.Env, c *Company) {
	e.Exec(`INSERT INTO privacy_settings (tenant_id, rules, custom, updated_by) VALUES ($1, '{card}', $2::jsonb, $3)`,
		c.ID, fmt.Sprintf(`[{"id":"r1","name":%q,"pattern":"ISO-[0-9]{4}"}]`, c.Mark+" rule"), c.AdminID)
}
