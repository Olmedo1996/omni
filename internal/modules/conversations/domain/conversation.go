// Package domain holds the rules of conversations that need no infrastructure: statuses,
// transitions and errors (spec 0011).
package domain

import (
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Status of a conversation.
type Status string

// The statuses. Pending and snoozed are set by later specs (0024); they already count as
// active for the one-active-conversation rule (ADR-0029).
const (
	StatusOpen     Status = "open"
	StatusPending  Status = "pending"
	StatusSnoozed  Status = "snoozed"
	StatusResolved Status = "resolved"
)

// Active reports whether the status counts for the one-active-conversation rule.
func (s Status) Active() bool { return s == StatusOpen || s == StatusPending || s == StatusSnoozed }

// Valid reports whether s is a known status.
func (s Status) Valid() bool { return s.Active() || s == StatusResolved }

// Conversation is the unit of attention.
type Conversation struct {
	ID, TenantID, InboxID, ContactID uuid.UUID
	Number                           int64
	Status                           Status
	LastSeq, LastIncomingSeq         int64
	AssigneeID                       *uuid.UUID // the owner (ADR-0030); nil = in the queue
	AssignedAt                       *time.Time
	Version                          int32
	LastActivityAt                   time.Time
	ResolvedAt                       *time.Time
	CreatedAt, UpdatedAt             time.Time
	// Spec 0018: what the list and the panel show without reading the messages.
	Priority             Priority
	LastMessagePreview   string
	LastMessageDirection string // "incoming", "outgoing" or "" when there is none yet
	FirstReplyAt         *time.Time
	// Spec 0019: the team the conversation was handed to; nil = none. It grants no access.
	TeamID *uuid.UUID
	// Spec 0027: since when an open conversation waits without an owner, and why automatic
	// assignment has not handed it out ("" = unknown).
	WaitingSince  *time.Time
	WaitingReason string
	// Spec 0031: until when a snoozed conversation waits; nil otherwise.
	SnoozedUntil *time.Time
	// Spec 0038: the custom attribute values, by key (never nil once read).
	CustomAttributes map[string]any
	// Spec 0033 keeps it, spec 0039 shows it: since when the contact waits for a reply of a
	// person; nil when nobody is waiting.
	AwaitingReplySince *time.Time
	// Spec 0048: since when the AI assistant attends it (nil = it does not), how many replies
	// it sent and the last message of the contact it answered.
	AssistantSince   *time.Time
	AssistantReplies int
	AssistantSeq     int64
	// Spec 0063: the run of the flow that attends it (nil = none), the flow's name and since
	// when. Never with the assistant at the same time.
	FlowRunID *uuid.UUID
	FlowName  string
	FlowSince *time.Time
	// Spec 0058: the customer's tone read by the AI ("none" until read), whether there is an
	// urgency, why in one line, the contact's last message read and when; ToneRaisedTo is the
	// highest priority the AI asked for ("" = none).
	Tone         string
	ToneUrgent   bool
	ToneReason   string
	ToneSeq      int64
	ToneAt       *time.Time
	ToneRaisedTo Priority
}

// Rank orders the priorities from none (0) to urgent (4).
func (p Priority) Rank() int {
	switch p {
	case PriorityLow:
		return 1
	case PriorityMedium:
		return 2
	case PriorityHigh:
		return 3
	case PriorityUrgent:
		return 4
	}
	return 0
}

// TonePriority is the priority a tone asks for (spec 0058 §5.6): urgent for an urgency, high
// for a negative tone, none otherwise.
func TonePriority(tone string, urgent bool) Priority {
	switch {
	case urgent:
		return PriorityUrgent
	case tone == "negative":
		return PriorityHigh
	}
	return PriorityNone
}

// ToneRaise is the priority the AI raises c to after reading tone, or "" to keep it: never
// lower, and never again what it already asked for (a person who lowered it wins until the
// tone gets worse).
func ToneRaise(c Conversation, tone string, urgent bool) Priority {
	want := TonePriority(tone, urgent)
	if want == PriorityNone || want.Rank() <= c.Priority.Rank() || want.Rank() <= c.ToneRaisedTo.Rank() {
		return ""
	}
	return want
}

// Priority of a conversation, set by agents. It does not change the order of the list.
type Priority string

// The priorities.
const (
	PriorityNone   Priority = "none"
	PriorityLow    Priority = "low"
	PriorityMedium Priority = "medium"
	PriorityHigh   Priority = "high"
	PriorityUrgent Priority = "urgent"
)

// Valid reports whether p is a known priority.
func (p Priority) Valid() bool {
	switch p {
	case PriorityNone, PriorityLow, PriorityMedium, PriorityHigh, PriorityUrgent:
		return true
	}
	return false
}

// Tag limits (spec 0018): free-form words, lowercase and trimmed.
const (
	MaxTags   = 10
	MaxTagLen = 32
	// PreviewLen is how many characters of the last message the list shows.
	PreviewLen = 140
)

// NormalizeTags trims and lowercases the tags, drops empty and repeated ones and keeps the
// order. It returns ErrInvalidTags when one is too long, contains a control character or
// there are more than MaxTags.
func NormalizeTags(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, raw := range in {
		t := strings.ToLower(strings.TrimSpace(raw))
		if t == "" || seen[t] {
			continue
		}
		if utf8.RuneCountInString(t) > MaxTagLen {
			return nil, ErrInvalidTags
		}
		for _, r := range t {
			if unicode.IsControl(r) {
				return nil, ErrInvalidTags
			}
		}
		seen[t] = true
		out = append(out, t)
	}
	if len(out) > MaxTags {
		return nil, ErrInvalidTags
	}
	return out, nil
}

// Preview is the text the list shows for a message: whitespace collapsed, cut at PreviewLen.
func Preview(body string) string {
	flat := strings.Join(strings.Fields(body), " ")
	if utf8.RuneCountInString(flat) <= PreviewLen {
		return flat
	}
	return string([]rune(flat)[:PreviewLen-1]) + "…"
}

// Actor kinds of a timeline event.
const (
	ActorContact = "contact"
	ActorUser    = "user"
	ActorSystem  = "system"
	// ActorAutomation is an automation rule (spec 0031): ActorID is the rule.
	ActorAutomation = "automation"
	// ActorAssistant is the AI assistant of the company (spec 0048): ActorLabel is its name.
	ActorAssistant = "assistant"
	// ActorChannel is the company's own account at the provider, writing from the provider's
	// app outside omni (spec 0051 §5.4): a message of the channel has no author in omni.
	ActorChannel = "channel"
)

// Event kinds of the timeline.
const (
	EventCreated  = "created"
	EventReopened = "reopened"
	EventResolved = "resolved"
	// Ownership (spec 0014). Transferred is an assignment when someone already owned it.
	EventClaimed     = "claimed"
	EventAssigned    = "assigned"
	EventTransferred = "transferred"
	EventUnassigned  = "unassigned"
	// Spec 0019: handed to a team (TargetID) or taken out of one (TargetID nil).
	EventTeamChanged = "team_changed"
	// Spec 0024: a macro was applied (TargetID is the macro).
	EventMacroApplied = "macro_applied"
	// Spec 0027: handed out by automatic assignment (TargetID is who received it), and put
	// back in the queue by the system (TargetID is the previous owner).
	EventAutoAssigned    = "auto_assigned"
	EventReturnedToQueue = "returned_to_queue"
	// Spec 0031: snoozed until a time, and an automation rule acted (TargetID is the rule).
	EventSnoozed           = "snoozed"
	EventAutomationApplied = "automation_applied"
	// Spec 0038: custom attribute values changed (Fields names the keys, never the values).
	EventAttributesChanged = "attributes_changed"
	// Spec 0048: the AI assistant started to attend it, handed it over (Reason says why) or
	// a person stopped it (Reason agent_replied or stopped).
	EventAssistantStarted = "assistant_started"
	EventAssistantHandoff = "assistant_handoff"
	// EventTonePriorityRaised: the AI raised the priority for the customer's tone (spec 0058);
	// Fields are the priority before and after.
	EventTonePriorityRaised = "tone_priority_raised"
	EventAssistantStopped   = "assistant_stopped"
	// Spec 0063: a flow started to attend it (TargetID is the flow) or stopped (Reason says why).
	EventFlowStarted = "flow_started"
	EventFlowEnded   = "flow_ended"
	// EventAssistantAction: an action the AI assistant asked for and could not take (spec
	// 0064); Reason is refused and Fields the kind of action and what it named.
	EventAssistantAction = "assistant_action"
)

// AssistantActionRefused is the Reason of an EventAssistantAction.
const AssistantActionRefused = "refused"

// Reasons of an EventAssistantAction for an external action (spec 0064 §4.3): what came of the
// call. Its fields are ["external", name].
const (
	AssistantActionDone        = "done"
	AssistantActionConfirmed   = "confirmed"
	AssistantActionFailed      = "failed"
	AssistantActionUnconfirmed = "unconfirmed"
)

// ValidAssistantOutcome reports whether r is what came of an external action.
func ValidAssistantOutcome(r string) bool {
	switch r {
	case AssistantActionDone, AssistantActionConfirmed, AssistantActionFailed, AssistantActionUnconfirmed:
		return true
	}
	return false
}

// Why a flow stopped attending a conversation (spec 0063).
const (
	FlowCompleted    = "completed"
	FlowHandoff      = "handoff"
	FlowAssistant    = "assistant"
	FlowNoAnswer     = "no_answer"
	FlowFailed       = "failed"
	FlowLoop         = "loop"
	FlowAgentReplied = "agent_replied"
	FlowAssigned     = "assigned"
	FlowClosed       = "closed"
	FlowStopped      = "stopped"
)

// ValidFlowEnd reports whether r is a reason the flow itself ends for.
func ValidFlowEnd(r string) bool {
	switch r {
	case FlowCompleted, FlowNoAnswer, FlowFailed, FlowLoop:
		return true
	}
	return false
}

// Why the assistant handed over or stopped (spec 0048).
const (
	AssistantNoAnswer      = "no_answer"
	AssistantAskedHuman    = "asked_human"
	AssistantReplyLimit    = "reply_limit"
	AssistantUnavailable   = "ai_unavailable"
	AssistantWindowClosed  = "window_closed"
	AssistantNoText        = "no_text"
	AssistantAgentReplied  = "agent_replied"
	AssistantStoppedByUser = "stopped"
	// AssistantTeam: it handed the conversation to a team (spec 0064).
	AssistantTeam = "team"
	// AssistantActionFailedTwice: two calls to the company's systems failed in a turn.
	AssistantActionFailedTwice = "action_failed"
)

// ValidAssistantReason reports whether r is a reason the assistant hands over for.
func ValidAssistantReason(r string) bool {
	switch r {
	case AssistantNoAnswer, AssistantAskedHuman, AssistantReplyLimit, AssistantUnavailable, AssistantWindowClosed, AssistantNoText, AssistantTeam, AssistantActionFailedTwice:
		return true
	}
	return false
}

// Reasons of EventReturnedToQueue (spec 0027).
const (
	ReturnOwnerUnavailable = "owner_unavailable"
	ReturnAccessLost       = "access_lost"
)

// Why automatic assignment has not handed out a waiting conversation (spec 0027).
const (
	WaitNobodyOnline      = "nobody_online"
	WaitAllAtLimit        = "all_at_limit"
	WaitTeamDisabled      = "team_disabled"
	WaitTooOld            = "too_old"
	WaitOnlyPreviousOwner = "only_previous_owner"
)

// Event is one fact of the timeline of a conversation.
type Event struct {
	ID, ConversationID uuid.UUID
	Kind               string
	ActorType          string
	ActorID            *uuid.UUID
	TargetID           *uuid.UUID // who it was assigned or transferred to; the team of team_changed; the macro of macro_applied
	CreatedAt          time.Time
	// Spec 0027: why it went back to the queue (returned_to_queue), and how many active
	// conversations the person had when receiving it (auto_assigned).
	Reason      string
	ActiveCount *int
	// ActorLabel is the name of the rule when ActorType is automation (spec 0031).
	ActorLabel *string
	// Fields are the keys of an EventAttributesChanged (spec 0038).
	Fields []string
}

// Errors of the use cases.
var (
	// ErrNotFound: the conversation does not exist for the company, or its inbox is not
	// visible to the person. The two look alike.
	ErrNotFound = errors.New("conversations: not found")
	// ErrVersionConflict: the conversation changed since the version the caller read.
	ErrVersionConflict = errors.New("conversations: version conflict")
	// ErrInvalidTransition: the status change is not allowed from the current status.
	ErrInvalidTransition = errors.New("conversations: invalid status transition")
	// ErrContactBlocked: an agent cannot start a conversation with a blocked contact.
	ErrContactBlocked = errors.New("conversations: the contact is blocked")
	// ErrActiveExists: the pair already has an active conversation (reopening a resolved
	// one while a newer one is active).
	ErrActiveExists = errors.New("conversations: the contact already has an active conversation")
	// ErrAlreadyClaimed: someone took the conversation first (the UI shows who).
	ErrAlreadyClaimed = errors.New("conversations: already claimed")
	// ErrNotAssignable: the person is not a member of the inbox, so cannot own its conversations.
	ErrNotAssignable = errors.New("conversations: the person cannot be assigned in this inbox")
	// ErrForbidden: only the owner, a supervisor or an administrator may do this.
	ErrForbidden = errors.New("conversations: not allowed on this conversation")
	// ErrOwned: the conversation has an owner, so the AI assistant does not take it (spec 0048).
	ErrOwned = errors.New("conversations: the conversation has an owner")
	// ErrNotAttended: the AI assistant does not attend the conversation (spec 0048).
	ErrNotAttended = errors.New("conversations: the assistant does not attend the conversation")
	// ErrFlowNotAttended: that run of a flow does not attend the conversation (spec 0063).
	ErrFlowNotAttended = errors.New("conversations: the flow does not attend the conversation")
	// ErrNotAssignee: the inbox only lets the assignee answer the contact (assignee_only).
	ErrNotAssignee = errors.New("conversations: only the assignee may answer")
	// ErrNewMessages: the contact wrote after what the agent had seen; they must read first.
	ErrNewMessages = errors.New("conversations: new messages since the last one seen")
	// ErrJobTenantMismatch: a job ran for another company than its arguments say.
	ErrJobTenantMismatch = errors.New("conversations: job company mismatch")
	// ErrInvalidCursor: a list cursor that is not one of ours.
	ErrInvalidCursor = errors.New("conversations: invalid cursor")
	// ErrInvalidPriority: not one of none, low, medium, high, urgent.
	ErrInvalidPriority = errors.New("conversations: invalid priority")
	// ErrInvalidSnooze: the time to snooze until is not in the future (spec 0031).
	ErrInvalidSnooze = errors.New("conversations: invalid snooze")
	// ErrInvalidTags: a tag is too long or has control characters, or there are too many.
	ErrInvalidTags = errors.New("conversations: invalid tags")
	// ErrUnknownTeam: the team does not exist for the company (another company's looks the same).
	ErrUnknownTeam = errors.New("conversations: unknown team")
)

// CanResolve reports whether a conversation in status s may be resolved by an agent.
func CanResolve(s Status) bool { return s.Active() }

// CanReopen reports whether a conversation in status s may be reopened by an agent: a
// resolved one, or a snoozed one taken back before its time (spec 0052).
func CanReopen(s Status) bool { return s == StatusResolved || s == StatusSnoozed }
