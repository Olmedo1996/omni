package domain

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

// PermConversationsReassign lets a member hand a conversation another person owns to someone
// else (spec 0014, spec 0056): administrators and supervisors, and a custom role that adds it.
const PermConversationsReassign Permission = "conversations.reassign"

// ConversationScope says which conversations of their inboxes a custom role sees (spec 0056 §5).
type ConversationScope string

// Scopes.
const (
	// ScopeAll: every conversation of the inboxes the member belongs to, as an agent today.
	ScopeAll ConversationScope = "all"
	// ScopeUnassignedAndOwn: the unassigned ones and those assigned to the member.
	ScopeUnassignedAndOwn ConversationScope = "unassigned_and_own"
	// ScopeParticipating: those assigned to the member or where they wrote a message or note.
	ScopeParticipating ConversationScope = "participating"
)

// Limits of a custom role (spec 0056 §5).
const (
	MaxCustomRoles          = 50
	maxRoleNameRunes        = 40
	maxRoleDescriptionRunes = 200
)

// Errors of custom roles.
var (
	// ErrRoleNameTaken: another role of the company has that name (422 role_name_taken).
	ErrRoleNameTaken = errors.New("tenancy: role name taken")
	// ErrRoleLimit: the company already has MaxCustomRoles roles (422 role_limit).
	ErrRoleLimit = errors.New("tenancy: role limit")
)

// CodeInvalidPermission is the field error code of a permission a custom role may not have.
const CodeInvalidPermission = "invalid_permission"

// CodeInvalidScope is the field error code of an unknown conversation scope.
const CodeInvalidScope = "invalid_scope"

// grantable is what a custom role may add to the agent's permissions, in the order the
// settings screen shows them. What could raise a member's own access (people, invitations,
// sign-in, inboxes, integrations…) stays with administrators (spec 0056 §5).
var grantable = []Permission{
	PermConversationsReassign, PermSLAApply,
	PermContactsBlock, PermContactsDelete, PermContactsMerge,
	PermRepliesManage,
	PermReportsRead,
	PermKnowledgeManage,
	PermCampaignsRead, PermCampaignsManage,
	PermDealsManage,
	PermMessagesRedact,
	PermOrdersManage,
}

// Grantable returns the permissions a custom role may add, in display order.
func Grantable() []Permission { return slices.Clone(grantable) }

// IsGrantable reports whether a custom role may add p.
func IsGrantable(p Permission) bool { return slices.Contains(grantable, p) }

// CustomRole is a role a company made (spec 0056): the agent's permissions plus Extra.
type CustomRole struct {
	Name        string
	Description string
	Scope       ConversationScope
	Extra       []Permission
}

// NormalizeCustomRole trims and checks a role from a request: name 1 to 40 characters,
// description up to 200, a known scope and only grantable permissions (sorted, no repeats).
func NormalizeCustomRole(r CustomRole) (CustomRole, error) {
	r.Name = strings.TrimSpace(r.Name)
	r.Description = strings.TrimSpace(r.Description)
	var errs []error
	switch n := utf8.RuneCountInString(r.Name); {
	case n == 0:
		errs = append(errs, FieldErr("name", CodeRequired))
	case n > maxRoleNameRunes:
		errs = append(errs, FieldErr("name", CodeTooLong))
	}
	if utf8.RuneCountInString(r.Description) > maxRoleDescriptionRunes {
		errs = append(errs, FieldErr("description", CodeTooLong))
	}
	switch r.Scope {
	case "":
		r.Scope = ScopeAll
	case ScopeAll, ScopeUnassignedAndOwn, ScopeParticipating:
	default:
		errs = append(errs, FieldErr("conversation_scope", CodeInvalidScope))
	}
	extra := make([]Permission, 0, len(r.Extra))
	for _, p := range r.Extra {
		if !IsGrantable(p) {
			errs = append(errs, FieldErr("permissions", CodeInvalidPermission))
			break
		}
		if !slices.Contains(extra, p) {
			extra = append(extra, p)
		}
	}
	slices.Sort(extra)
	r.Extra = extra
	return r, Collect(errs...)
}

// CanWith reports whether a member with role r and the extra permissions of their custom role
// has p. A custom role only ever adds grantable permissions to the agent's.
func CanWith(r Role, extra []Permission, p Permission) bool {
	return r.Can(p) || (IsGrantable(p) && slices.Contains(extra, p))
}

// EffectivePermissions lists, sorted, what a member with role r and the extra permissions of
// their custom role may do: the panel shows what these allow (spec 0056 §7).
func EffectivePermissions(r Role, extra []Permission) []Permission {
	out := make([]Permission, 0, len(permissions[r])+len(extra))
	for p, ok := range permissions[r] {
		if ok {
			out = append(out, p)
		}
	}
	for _, p := range extra {
		if IsGrantable(p) && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}
