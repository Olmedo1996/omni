package domain

// Role is the fixed role of a member in a company (spec 0004 §3).
type Role string

// Roles.
const (
	RoleAdmin      Role = "admin"
	RoleSupervisor Role = "supervisor"
	RoleAgent      Role = "agent"
)

// ParseRole validates a role from a request (field "role").
func ParseRole(s string) (Role, error) {
	switch r := Role(s); r {
	case RoleAdmin, RoleSupervisor, RoleAgent:
		return r, nil
	}
	return "", FieldErr("role", CodeInvalidRole)
}

// Permission is something a role may do. Later specs add permissions to this list
// (conversations.reassign…); custom roles (Fase 5) will reuse them without migrating.
type Permission string

// Permissions of spec 0004 §3.
const (
	PermTenantRead        Permission = "tenant.read"
	PermMembersRead       Permission = "members.read"
	PermTenantUpdate      Permission = "tenant.update"
	PermMembersManage     Permission = "members.manage"
	PermInvitationsManage Permission = "invitations.manage"
)

// Permissions of spec 0008 §3. Every role may read the inboxes it has access to (the
// module narrows the list to the inboxes it belongs to); only admins manage them.
const (
	PermInboxesRead   Permission = "inboxes.read"
	PermInboxesManage Permission = "inboxes.manage"
)

// Permissions of spec 0007 §3 (contacts).
const (
	PermContactsRead   Permission = "contacts.read"
	PermContactsWrite  Permission = "contacts.write"
	PermContactsBlock  Permission = "contacts.block"
	PermContactsDelete Permission = "contacts.delete"
	PermContactsErase  Permission = "contacts.erase"
	// PermContactsMerge (spec 0037): merge two contacts and undo it. Admins and supervisors.
	PermContactsMerge Permission = "contacts.merge"
)

// Permissions of spec 0011 (conversations). Every role reads and writes the conversations of
// the inboxes it can see; who may do what inside them (claim, transfer) is spec 0014.
const (
	PermConversationsRead  Permission = "conversations.read"
	PermConversationsWrite Permission = "conversations.write"
)

// Permissions of spec 0019 §3 (teams). Everybody sees the teams, to hand conversations
// over; only admins create, change and staff them.
const (
	PermTeamsRead   Permission = "teams.read"
	PermTeamsManage Permission = "teams.manage"
)

// Permissions of spec 0024 §3 (canned replies and macros). Everybody uses the shared ones
// and keeps their own; admins and supervisors manage the shared ones.
const (
	PermRepliesRead     Permission = "replies.read"
	PermRepliesWriteOwn Permission = "replies.write_own"
	PermRepliesManage   Permission = "replies.manage"
)

// PermAuthSettingsManage is the permission of spec 0022: how people sign in to the company (providers, domains, SSO
// only). Admins only.
const PermAuthSettingsManage Permission = "auth_settings.manage"

// PermAutomationsManage is the permission of spec 0031: automation rules and the business
// hours and automatic replies of inboxes. Admins only.
const PermAutomationsManage Permission = "automations.manage"

// PermReportsRead is the permission of spec 0033: the reports of the whole company.
// Administrators and supervisors; every member sees their own metrics without it.
const PermReportsRead Permission = "reports.read"

// PermSLAManage is the permission of spec 0034 to create, edit and archive SLA policies.
// Administrators only.
const PermSLAManage Permission = "sla.manage"

// PermSLAApply is the permission of spec 0034 to apply, change or remove the SLA of a
// conversation by hand. Administrators and supervisors.
const PermSLAApply Permission = "sla.apply"

// PermAttributesManage is the permission of spec 0038 to create, change and delete custom
// attribute definitions and to share saved views with the whole company. Administrators only.
const PermAttributesManage Permission = "attributes.manage"

// PermAIManage is the permission of spec 0040: AI providers, models and prices, budget, caps,
// prompts and the usage screen. Administrators only; using the AI in a conversation needs only
// write access to it.
const PermAIManage Permission = "ai.manage"

// PermKnowledgeManage is the permission of spec 0041 to write, publish and delete the articles,
// FAQs and web pages of the knowledge base. Administrators and supervisors; every member searches
// what is published.
const PermKnowledgeManage Permission = "knowledge.manage"

// PermCampaignsManage is the permission of spec 0059 to write, schedule, pause and cancel
// campaigns and to set the company's opt-out words. Administrators only.
const PermCampaignsManage Permission = "campaigns.manage"

// PermCampaignsRead is the permission of spec 0059 to see campaigns and their report.
// Administrators and supervisors.
const PermCampaignsRead Permission = "campaigns.read"

// Permissions of spec 0060 (sales pipeline). Everybody who attends sees and moves deals;
// administrators change the pipelines and their stages.
const (
	PermDealsRead   Permission = "deals.read"
	PermDealsWrite  Permission = "deals.write"
	PermDealsManage Permission = "deals.manage"
)

// PermMessagesRedact is the permission of spec 0066 §4.5 to hide data in a stored message by
// hand. Administrators and supervisors; a custom role can add it.
const PermMessagesRedact Permission = "messages.redact"

// The permissions of spec 0067: catalog.manage (administrators) changes the products, the
// currency and later the payment providers; orders.manage (administrators and supervisors;
// grantable) marks an order paid by hand and cancels any order.
const (
	PermCatalogManage Permission = "catalog.manage"
	PermOrdersManage  Permission = "orders.manage"
)

var permissions = map[Role]map[Permission]bool{
	RoleAdmin: {
		PermTenantRead: true, PermMembersRead: true, PermTenantUpdate: true,
		PermMembersManage: true, PermInvitationsManage: true,
		PermInboxesRead: true, PermInboxesManage: true,
		PermContactsRead: true, PermContactsWrite: true, PermContactsBlock: true,
		PermContactsDelete: true, PermContactsErase: true, PermContactsMerge: true,
		PermConversationsRead: true, PermConversationsWrite: true, PermConversationsReassign: true,
		PermTeamsRead: true, PermTeamsManage: true,
		PermAuthSettingsManage: true, PermAutomationsManage: true, PermReportsRead: true,
		PermSLAManage: true, PermSLAApply: true, PermAttributesManage: true, PermAIManage: true, PermKnowledgeManage: true, PermIntegrationsManage: true, PermAuditRead: true, PermPrivacyManage: true, PermMessagesRedact: true,
		PermCatalogManage: true, PermOrdersManage: true,
		PermRepliesRead: true, PermRepliesWriteOwn: true, PermRepliesManage: true,
		PermCampaignsManage: true, PermCampaignsRead: true,
		PermDealsRead: true, PermDealsWrite: true, PermDealsManage: true,
	},
	RoleSupervisor: {
		PermTenantRead: true, PermMembersRead: true, PermInboxesRead: true,
		PermContactsRead: true, PermContactsWrite: true, PermContactsBlock: true, PermContactsMerge: true,
		PermConversationsRead: true, PermConversationsWrite: true, PermConversationsReassign: true,
		PermTeamsRead:   true,
		PermRepliesRead: true, PermRepliesWriteOwn: true, PermRepliesManage: true,
		PermReportsRead: true, PermSLAApply: true, PermKnowledgeManage: true,
		PermCampaignsRead: true, PermMessagesRedact: true, PermOrdersManage: true,
		PermDealsRead: true, PermDealsWrite: true,
	},
	RoleAgent: {
		PermTenantRead: true, PermMembersRead: true, PermInboxesRead: true,
		PermContactsRead: true, PermContactsWrite: true,
		PermConversationsRead: true, PermConversationsWrite: true,
		PermTeamsRead:   true,
		PermRepliesRead: true, PermRepliesWriteOwn: true,
		PermDealsRead: true, PermDealsWrite: true,
	},
}

// Can reports whether r has permission p. Unknown roles have none.
func (r Role) Can(p Permission) bool { return permissions[r][p] }

// LeavesNoAdmin reports whether changing a member whose role is current to next ("" =
// removed or left) would leave the company with no admin, given admins, the number of
// admins counted while the company row is locked (spec 0004 §5).
func LeavesNoAdmin(current, next Role, admins int64) bool {
	return current == RoleAdmin && next != RoleAdmin && admins <= 1
}

// PermIntegrationsManage is the permission of spec 0043: the company's API keys and outgoing
// webhooks. Administrators only.
const PermIntegrationsManage Permission = "integrations.manage"

// PermPrivacyManage is the permission of spec 0066: the rules that hide sensitive data.
// Administrators only.
const PermPrivacyManage Permission = "privacy.manage"

// PermAuditRead is the permission of spec 0050: reading and exporting the company's audit
// log. Administrators only.
const PermAuditRead Permission = "audit.read"

// What a company API key may do (spec 0043 §3): read the company, its people, inboxes, teams
// and replies, and read and write contacts and conversations. A read-only key only reads.
var (
	apiKeyReads  = map[Permission]bool{PermTenantRead: true, PermMembersRead: true, PermInboxesRead: true, PermContactsRead: true, PermConversationsRead: true, PermTeamsRead: true, PermRepliesRead: true}
	apiKeyWrites = map[Permission]bool{PermContactsWrite: true, PermConversationsWrite: true}
)

// APIKeyMay reports whether a company API key may use permission p.
func APIKeyMay(p Permission, readOnly bool) bool {
	return apiKeyReads[p] || (!readOnly && apiKeyWrites[p])
}
