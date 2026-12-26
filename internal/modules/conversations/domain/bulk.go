package domain

import "errors"

// Bulk operations (spec 0026).
const (
	// MaxBulkConversations is the most conversations of one bulk operation: a page of the list.
	MaxBulkConversations = 100
	// MaxBulkKeyLen is the longest idempotency key of a bulk operation.
	MaxBulkKeyLen = 100
	// BulkKeptForDays is how long a bulk operation and its results are kept for retries.
	BulkKeptForDays = 30
)

// Actions of a bulk operation.
const (
	BulkResolve     = "resolve"
	BulkReopen      = "reopen"
	BulkAssign      = "assign"
	BulkSetTeam     = "set_team"
	BulkAddTags     = "add_tags"
	BulkRemoveTags  = "remove_tags"
	BulkSetPriority = "set_priority"
	BulkApplyMacro  = "apply_macro"
)

// Outcomes of one conversation of a bulk operation.
const (
	BulkChanged      = "changed"
	BulkUnchanged    = "unchanged"
	BulkFailed       = "failed"
	BulkNotProcessed = "not_processed"
)

// Reasons of a failed conversation (spec 0026 §7).
const (
	ReasonNotFound           = "not_found"
	ReasonForbidden          = "forbidden"
	ReasonNotOwner           = "not_owner"
	ReasonInvalidTransition  = "invalid_transition"
	ReasonActiveExists       = "active_conversation_exists"
	ReasonNotInboxMember     = "not_inbox_member"
	ReasonTeamNotFound       = "team_not_found"
	ReasonTagsLimit          = "tags_limit"
	ReasonMacroNotApplicable = "macro_not_applicable"
	ReasonChanged            = "conversation_changed"
	// ReasonRequiredAttributes: an attribute required to resolve is empty (spec 0053).
	ReasonRequiredAttributes = "required_attributes_missing"
)

var (
	// ErrBulkKeyReused means the idempotency key was used for another request or by another person.
	ErrBulkKeyReused = errors.New("conversations: bulk idempotency key used for something else")
	// ErrTooManyConversations means more than MaxBulkConversations in one operation.
	ErrTooManyConversations = errors.New("conversations: too many conversations in one operation")
	// ErrMacroNotFound means the macro of a bulk operation does not exist or the person may not see it.
	ErrMacroNotFound = errors.New("conversations: macro not found")
	// ErrMacroChanged means the macro changed since the person chose it.
	ErrMacroChanged = errors.New("conversations: the macro changed")
)

// BulkFieldError is one invalid field of a bulk request.
type BulkFieldError struct{ Field, Code string }

// BulkValidationError lists what is wrong with a bulk request.
type BulkValidationError struct{ Fields []BulkFieldError }

func (e *BulkValidationError) Error() string { return "conversations: invalid bulk request" }
