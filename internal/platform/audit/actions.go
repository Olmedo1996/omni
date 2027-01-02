package audit

// Target types.
const (
	TargetCompany    = "company"
	TargetMember     = "member"
	TargetInvitation = "invitation"
	TargetProvider   = "sso_provider"
	TargetAPIKey     = "api_key"
	TargetWebhook    = "webhook"
	TargetInbox      = "inbox"
	TargetTeam       = "team"
	TargetRule       = "rule"
	TargetMacro      = "macro"
	TargetSLA        = "sla_policy"
	TargetAttribute  = "attribute"
	TargetAIProvider = "ai_provider"
	TargetAIModel    = "ai_model"
	TargetAIPrompt   = "ai_prompt"
	TargetAIAction   = "ai_action"
	TargetHelpCenter = "help_center"
	TargetContact    = "contact"
	TargetBulk       = "bulk_operation"
	TargetMessage    = "message"
	TargetRole       = "role"
	TargetPipeline   = "pipeline"
	TargetDeal       = "deal"
	TargetFlow       = "flow"
	TargetProduct    = "product"
	TargetOrder      = "order"
)

// Actions are every action the log knows (spec 0050 §8), with the type of their target. The
// panel names each one; Record refuses any other.
var Actions = map[string]string{
	"company.settings_changed":   TargetCompany,
	"company.appearance_changed": TargetCompany,

	"member.invited":            TargetInvitation,
	"member.invitation_revoked": TargetInvitation,
	"member.role_changed":       TargetMember,
	"member.removed":            TargetMember,
	"member.mfa_reset":          TargetMember,

	"role.created": TargetRole,
	"role.updated": TargetRole,
	"role.deleted": TargetRole,

	"pipeline.created":  TargetPipeline,
	"pipeline.updated":  TargetPipeline,
	"pipeline.archived": TargetPipeline,
	"deal.created":      TargetDeal,
	"deal.won":          TargetDeal,
	"deal.lost":         TargetDeal,
	"deal.deleted":      TargetDeal,

	"flow.created":   TargetFlow,
	"flow.published": TargetFlow,
	"flow.archived":  TargetFlow,
	"flow.restored":  TargetFlow,
	"flow.deleted":   TargetFlow,

	"product.created":                  TargetProduct,
	"product.updated":                  TargetProduct,
	"product.deleted":                  TargetProduct,
	"catalog.settings_changed":         TargetCompany,
	"catalog.payment_provider_changed": TargetCompany,
	"order.marked_paid":                TargetOrder,
	"order.cancelled":                  TargetOrder,

	"auth.settings_changed": TargetCompany,
	"auth.provider_created": TargetProvider,
	"auth.provider_updated": TargetProvider,
	"auth.provider_deleted": TargetProvider,

	"apikey.created": TargetAPIKey,
	"apikey.revoked": TargetAPIKey,

	"webhook.created":        TargetWebhook,
	"webhook.updated":        TargetWebhook,
	"webhook.deleted":        TargetWebhook,
	"webhook.secret_rotated": TargetWebhook,

	"inbox.created":               TargetInbox,
	"inbox.updated":               TargetInbox,
	"inbox.archived":              TargetInbox,
	"inbox.disconnected":          TargetInbox,
	"inbox.reconnected":           TargetInbox,
	"inbox.credentials_changed":   TargetInbox,
	"inbox.webhook_token_rotated": TargetInbox,
	"inbox.member_added":          TargetInbox,
	"inbox.member_removed":        TargetInbox,
	"inbox.chat_settings_changed": TargetInbox,
	"inbox.chat_secret_viewed":    TargetInbox,
	"inbox.chat_secret_rotated":   TargetInbox,
	"inbox.call_settings_changed": TargetInbox,

	"team.created":        TargetTeam,
	"team.updated":        TargetTeam,
	"team.deleted":        TargetTeam,
	"team.member_added":   TargetTeam,
	"team.member_removed": TargetTeam,

	"rule.created":     TargetRule,
	"rule.updated":     TargetRule,
	"rule.deleted":     TargetRule,
	"rule.activated":   TargetRule,
	"rule.deactivated": TargetRule,

	"macro.created": TargetMacro,
	"macro.updated": TargetMacro,
	"macro.deleted": TargetMacro,

	"sla.created":  TargetSLA,
	"sla.updated":  TargetSLA,
	"sla.archived": TargetSLA,
	"sla.restored": TargetSLA,

	"attribute.created": TargetAttribute,
	"attribute.updated": TargetAttribute,
	"attribute.deleted": TargetAttribute,

	"ai.action_created":        TargetAIAction,
	"ai.action_updated":        TargetAIAction,
	"ai.action_deleted":        TargetAIAction,
	"ai.action_secret_rotated": TargetAIAction,
	"ai.provider_created":      TargetAIProvider,
	"ai.provider_updated":      TargetAIProvider,
	"ai.provider_deleted":      TargetAIProvider,
	"ai.model_created":         TargetAIModel,
	"ai.model_updated":         TargetAIModel,
	"ai.model_deleted":         TargetAIModel,
	"ai.prompt_reset":          TargetAIPrompt,
	"ai.prompt_changed":        TargetAIPrompt,
	"ai.settings_changed":      TargetCompany,
	"ai.assistant_changed":     TargetCompany,

	"help_center.changed":   TargetHelpCenter,
	"csat.settings_changed": TargetInbox,

	"contact.merged":       TargetContact,
	"contact.merge_undone": TargetContact,
	// Spec 0064: what a person changes in what the AI remembers (never the text).
	"contact.memory_added":   TargetContact,
	"contact.memory_changed": TargetContact,
	"contact.memory_deleted": TargetContact,
	// Spec 0065: possible duplicates and the setting that merges proved pairs alone.
	"contact.duplicate_dismissed": TargetContact,
	"contact.auto_merge_changed":  TargetCompany,
	// Spec 0066: the rules that hide sensitive data (which ones, never the patterns).
	"privacy.settings_changed":        TargetCompany,
	"privacy.retention_changed":       TargetCompany,
	"privacy.retention_ran":           TargetCompany,
	"privacy.history_review_started":  TargetCompany,
	"privacy.history_review_finished": TargetCompany,
	"messages.redacted":               TargetMessage,

	"bulk.applied": TargetBulk,

	"message.edited":  TargetMessage,
	"message.deleted": TargetMessage,
}
