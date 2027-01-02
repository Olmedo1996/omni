// Package app holds the use cases of conversations (spec 0011).
package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
	"github.com/Olmedo1996/omni/internal/platform/listfilter"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Actor is the validated person of a request.
type Actor struct {
	TenantID, UserID uuid.UUID
	Admin            bool
	// Manager: administrator or supervisor, who may always reassign.
	Manager bool
	// Scope narrows the conversations of their inboxes the person sees (spec 0056 §5); the zero
	// value, like ScopeAll, is all of them.
	Scope Scope
	// Rule is set when an automation rule acts (spec 0031): UserID is uuid.Nil, and what it
	// does names the rule as its actor.
	Rule *Automation
	// Assistant is set when the AI assistant writes (spec 0048): UserID is uuid.Nil.
	Assistant *AssistantActor
	// CanRedact: the person may hide data in a stored message by hand (messages.redact, spec 0066).
	CanRedact bool
}

// Scope is the conversation scope of a custom role (spec 0056 §5).
type Scope string

const (
	// ScopeAll is every conversation of the person's inboxes.
	ScopeAll Scope = "all"
	// ScopeUnassignedAndOwn is the ones without an owner and the person's own.
	ScopeUnassignedAndOwn Scope = "unassigned_and_own"
	// ScopeParticipating is the person's own and the ones where they wrote a message or a note.
	ScopeParticipating Scope = "participating"
)

// Narrows reports whether the scope hides some conversations of the person's inboxes.
func (s Scope) Narrows() bool { return s == ScopeUnassignedAndOwn || s == ScopeParticipating }

// Auth authorises a request for read or write (tenancy, adapted by the module).
type Auth interface {
	Read(ctx context.Context) (Actor, error)
	Write(ctx context.Context) (Actor, error)
}

// TxRunner runs fn in a transaction of the company of ctx.
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
}

// Inboxes is what conversations needs of the inboxes module.
type Inboxes interface {
	// ReopenWindowDays is how many days after resolving a new message reopens the conversation.
	ReopenWindowDays(ctx context.Context, inbox uuid.UUID) (int, error)
	// VisibleIDs are the inboxes the person may see conversations of.
	VisibleIDs(ctx context.Context, user uuid.UUID, admin bool) ([]uuid.UUID, error)
	// IsMember reports whether the person was added to the inbox (only members can own its conversations).
	IsMember(ctx context.Context, inbox, user uuid.UUID) (bool, error)
	// AssigneeOnly reports whether only the assignee may answer the contact in the inbox (ADR-0030).
	AssigneeOnly(ctx context.Context, inbox uuid.UUID) (bool, error)
	// Channel is the connection the inbox listens and answers on, and its provider key.
	Channel(ctx context.Context, inbox uuid.UUID) (connection uuid.UUID, provider string, err error)
}

// ChannelCaps are what the channel of a conversation supports beyond plain text (spec
// 0020). The zero value is a channel without window, templates or limit of its own.
type ChannelCaps struct {
	ReplyWindow   time.Duration
	Templates     bool
	MaxTextLength int
	// Typing: the contact sees the agent writing, and has a widget visitor (spec 0028).
	Typing bool
	// FileFits says whether the channel sends a file of this type and size (spec 0029);
	// nil means any file the general limit allows.
	FileFits func(contentType string, size int64) bool
	// MaxDownloadBytes is the largest file omni can fetch from the provider (0: no limit of its own).
	MaxDownloadBytes int64
	// Email: replies carry a subject, CC, BCC and the thread headers (spec 0035).
	Email bool
	// Reactions: the contact sees the company's reactions and reacts (spec 0045);
	// ReactionsLocal: they live in omni (the widget), nothing is sent; ReactionMaxAge
	// bounds the age of a message that takes one (0: no limit).
	Reactions      bool
	ReactionsLocal bool
	ReactionMaxAge time.Duration
	// HumanAgentWindow is how long a person may still answer with the human agent tag,
	// when the inbox turns it on (spec 0051 §5.2); 0: the channel has none.
	HumanAgentWindow time.Duration
	// Quote: the contact sees which message a reply answers (spec 0055).
	Quote bool
	// Change is what the company may do to a message it already sent (spec 0055 §5).
	Change domain.ChangeCaps
	// Options: the contact sees options as buttons (spec 0062); without, they go as a
	// numbered list in the text.
	Options bool
}

// HumanAgentInboxes is what an Inboxes may also answer: whether an inbox turned the human
// agent tag on (spec 0051 §5.2). An Inboxes without it has the tag off everywhere.
type HumanAgentInboxes interface {
	HumanAgentTag(ctx context.Context, inbox uuid.UUID) (bool, error)
}

// Channels is what conversations needs of the providers (integrations, adapted).
type Channels interface {
	// Capabilities of the provider with that key (none when unknown).
	Capabilities(provider string) ChannelCaps
	// RenderTemplate finds the approved template of the connection and fills its body
	// with the values. It may call the provider: ctx must have no transaction. Errors:
	// domain.ErrTemplateNotFound, ErrTemplateVariables, ErrCapabilityUnsupported,
	// ErrCredentialsInvalid, ErrProviderUnavailable, ErrNotConnected.
	RenderTemplate(ctx context.Context, connection uuid.UUID, t domain.TemplateRequest) (string, error)
}

func (s *Service) caps(provider string) ChannelCaps {
	if s.d.Channels == nil {
		return ChannelCaps{}
	}
	return s.d.Channels.Capabilities(provider)
}

// Teams is what conversations needs of the teams module (spec 0019), in the transaction of ctx.
type Teams interface {
	// Exists reports whether the team is one of the company of ctx.
	Exists(ctx context.Context, team uuid.UUID) (bool, error)
	// IsMember reports whether the person belongs to the team.
	IsMember(ctx context.Context, team, user uuid.UUID) (bool, error)
	// IDsOf returns the teams the person belongs to.
	IDsOf(ctx context.Context, user uuid.UUID) ([]uuid.UUID, error)
}

// Contacts is what conversations needs of the contacts module.
type Contacts interface {
	// Writable reports whether an agent may start a conversation with the contact: it exists,
	// is not blocked, deleted or erased. A contact that does not exist (or is another
	// company's) is domain.ErrNotFound.
	Writable(ctx context.Context, contact uuid.UUID) (bool, error)
	// ReplyTarget is how to address the contact on a connection (its id at the provider)
	// and when it last wrote there (nil: never). domain.ErrNotFound when it has no
	// identity on the connection.
	ReplyTarget(ctx context.Context, contact, connection uuid.UUID) (ref string, lastInbound *time.Time, err error)
}

// ListFilter selects conversations. Zero values mean "any".
type ListFilter struct {
	Status    domain.Status
	InboxID   uuid.UUID
	ContactID uuid.UUID
	// Channel limits to the inboxes of one provider, such as whatsapp (spec 0065).
	Channel string
	// Assignee limits to the conversations of a person; Unassigned to the queue.
	Assignee   uuid.UUID
	Unassigned bool
	Mine       bool // the conversations of the person who asks
	// Spec 0019. Teams limits to the conversations of those teams (non nil; empty = none);
	// NoTeam to the ones without a team; MyTeams resolves to the teams of the person.
	Teams   []uuid.UUID
	NoTeam  bool
	MyTeams bool
	// SLAAtRisk limits to the conversations whose SLA is at risk (spec 0034).
	SLAAtRisk bool
	// Assistant limits to the conversations the AI assistant attends now (spec 0048).
	Assistant bool
	// Upset limits to the conversations whose customer sounds negative or urgent (spec 0058).
	Upset bool
	// OnlyIDs, when not nil, limits to these conversations (set by List from SLAAtRisk).
	OnlyIDs []uuid.UUID
	Cursor  string
	Limit   int
	// Filter is the filter of spec 0038 (fields, attributes, AND across conditions). List
	// resolves it into Advanced before it reaches the repository.
	Filter   listfilter.Filter
	Advanced *AdvancedFilter
	// Scope and ScopeUser narrow the list to what the person's role sees (spec 0056); List sets them.
	Scope     Scope
	ScopeUser uuid.UUID
}

// AdvancedFilter is a filter ready for the repository: the conditions, the types of the custom
// attributes of conversations and contacts, and the conversations of each SLA state the filter
// names (spec 0038).
type AdvancedFilter struct {
	Filter       listfilter.Filter
	Attributes   map[string]customattrs.Field
	ContactAttrs map[string]customattrs.Field
	Now          time.Time
}

// Counts are the numbers of the inbox tabs.
type Counts struct {
	Mine, Unassigned, Open, Resolved int64
}

// Repository is the persistence of conversations, in the transaction of the context.
type Repository interface {
	NextNumber(ctx context.Context) (int64, error)
	LockPair(ctx context.Context, inbox, contact uuid.UUID) error
	Insert(ctx context.Context, c domain.Conversation) (domain.Conversation, error)
	Get(ctx context.Context, id uuid.UUID) (domain.Conversation, error)
	// ByIDs returns the conversations of ids that exist (spec 0030).
	ByIDs(ctx context.Context, ids []uuid.UUID) ([]domain.Conversation, error)
	Lock(ctx context.Context, id uuid.UUID) (domain.Conversation, error)
	// ActiveForPair locks the active conversation of the pair, or domain.ErrNotFound.
	ActiveForPair(ctx context.Context, inbox, contact uuid.UUID) (domain.Conversation, error)
	// LastResolvedForPair locks the latest resolved one, or domain.ErrNotFound.
	LastResolvedForPair(ctx context.Context, inbox, contact uuid.UUID) (domain.Conversation, error)
	// SetStatus changes the status and bumps version. expectedVersion 0 skips the check;
	// otherwise a different version is domain.ErrVersionConflict.
	SetStatus(ctx context.Context, id uuid.UUID, status domain.Status, expectedVersion int32, touch bool, now time.Time) (domain.Conversation, error)
	Touch(ctx context.Context, id uuid.UUID, now time.Time) error
	// SetAssignee sets the owner (uuid.Nil = back to the queue) of a conversation the caller holds locked.
	SetAssignee(ctx context.Context, id, assignee uuid.UUID, now time.Time) (domain.Conversation, error)
	List(ctx context.Context, inboxes []uuid.UUID, f ListFilter, after *Cursor, limit int) ([]domain.Conversation, error)
	// Count counts over the inboxes, narrowed to what the scope of user sees (spec 0056).
	Count(ctx context.Context, inboxes []uuid.UUID, user uuid.UUID, scope Scope) (Counts, error)
	// CountByInbox counts the conversations of a contact in each of the inboxes (spec 0065).
	CountByInbox(ctx context.Context, contact uuid.UUID, inboxes []uuid.UUID, user uuid.UUID, scope Scope) (map[uuid.UUID]int64, error)
	// WroteIn reports whether the person wrote a message or a note in the conversation (spec 0056).
	WroteIn(ctx context.Context, conversation, user uuid.UUID) (bool, error)
	InsertEvent(ctx context.Context, e domain.Event) error
	ListEvents(ctx context.Context, conversation uuid.UUID) ([]domain.Event, error)
	MarkRead(ctx context.Context, conversation, user uuid.UUID, seq int64, now time.Time) error
	// UnreadCounts says, for each conversation with something unread by user, how many
	// messages of the contact came after the read position (at most 99, spec 0039).
	UnreadCounts(ctx context.Context, user uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]int, error)
	// SetTeam sets the team (uuid.Nil = none) of a conversation the caller holds locked (spec 0019).
	SetTeam(ctx context.Context, id, team uuid.UUID, now time.Time) (domain.Conversation, error)
	// Spec 0018. SetPriority checks the version like SetStatus (0 skips it).
	SetPriority(ctx context.Context, id uuid.UUID, p domain.Priority, expectedVersion int32, now time.Time) (domain.Conversation, error)
	// Spec 0058. SetTone keeps the tone read up to seq; false when a newer one is kept.
	SetTone(ctx context.Context, id uuid.UUID, tone string, urgent bool, reason string, seq int64, now time.Time) (domain.Conversation, bool, error)
	// RaiseTonePriority raises the priority from `from` at version; false when it changed.
	RaiseTonePriority(ctx context.Context, id uuid.UUID, from, to domain.Priority, version int32, now time.Time) (domain.Conversation, bool, error)
	// SetLastMessage records the preview of the message just stored, under the row lock.
	SetLastMessage(ctx context.Context, id uuid.UUID, preview, direction string, isReply bool, now time.Time) error
	TagsFor(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]string, error)
	// EmailSubjects gives the subject of the newest email of each conversation that has one (spec 0039).
	EmailSubjects(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
	// ReplaceTags makes the tags of a locked conversation exactly the given set.
	ReplaceTags(ctx context.Context, id uuid.UUID, tags []string) error
	// Spec 0038. SetAttributes merges set into the values of a locked conversation and removes
	// unset, without touching the version.
	SetAttributes(ctx context.Context, id uuid.UUID, set []byte, unset []string, now time.Time) (domain.Conversation, error)
	// CountAttribute and CountAttributeOptions count the conversations of the company with a
	// value for key (one of the option ids); PurgeAttribute removes key from up to limit of them.
	CountAttribute(ctx context.Context, key string) (int64, error)
	CountAttributeOptions(ctx context.Context, key string, options []string) (int64, error)
	PurgeAttribute(ctx context.Context, key string, limit int) (int64, error)
	TagSuggestions(ctx context.Context, inboxes []uuid.UUID) ([]TagUse, error)
	// Spec 0031. Snooze snoozes a locked conversation until a time; nil until the contact
	// writes (spec 0052).
	Snooze(ctx context.Context, id uuid.UUID, until *time.Time, now time.Time) (domain.Conversation, error)
	DueSnoozed(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error)
	TenantsToWake(ctx context.Context) ([]uuid.UUID, error)
	// CountForContact is how many conversations the contact has in the company.
	CountForContact(ctx context.Context, contact uuid.UUID) (int64, error)
	// RecentIDs are the latest conversations of the company by activity.
	RecentIDs(ctx context.Context, limit int) ([]uuid.UUID, error)
	// AutoResolveDue are the open conversations of the inbox idle since before, oldest first
	// (spec 0082); without waiting, those whose contact waits for a reply are left out.
	AutoResolveDue(ctx context.Context, inbox uuid.UUID, before time.Time, waiting bool, limit int) ([]uuid.UUID, error)
	// CompanyTags are the most used tags of the company, over every inbox.
	CompanyTags(ctx context.Context, limit int) ([]string, error)
	// Spec 0048. The caller holds the row lock. StartAssistant makes an active conversation
	// without an owner pending for the assistant; AssistantReplied counts a reply to the
	// contact's messages up to seq; EndAssistant opens it in the queue (domain.ErrNotFound
	// when the assistant did not attend it).
	StartAssistant(ctx context.Context, id uuid.UUID, now time.Time) (domain.Conversation, error)
	AssistantReplied(ctx context.Context, id uuid.UUID, seq int64, now time.Time) (domain.Conversation, error)
	EndAssistant(ctx context.Context, id uuid.UUID, now time.Time) (domain.Conversation, error)
	// Spec 0063. The caller holds the row lock. StartFlow makes an active conversation without
	// an owner nor the assistant pending for the run; EndFlow opens it in the queue
	// (domain.ErrNotFound when that run does not attend it).
	StartFlow(ctx context.Context, id, run uuid.UUID, name string, now time.Time) (domain.Conversation, error)
	EndFlow(ctx context.Context, id, run uuid.UUID, now time.Time) (domain.Conversation, error)
	// LastOwnershipKind is the kind of the last event that changed the owner ("" = none).
	LastOwnershipKind(ctx context.Context, id uuid.UUID) (string, error)
	// AssistantAttended reports whether the assistant attended the conversation since it
	// was last created or reopened (spec 0064).
	AssistantAttended(ctx context.Context, id uuid.UUID) (bool, error)
}

// TagUse is a tag and how many conversations carry it.
type TagUse struct {
	Tag  string
	Uses int64
}

// Notice is what changed, for the realtime gateway: ids and positions, never text.
type Notice struct {
	Type           string
	InboxID        uuid.UUID
	ConversationID uuid.UUID
	MessageID      *uuid.UUID
	Seq            int64
	// ContactID is the contact of the conversation and Internal says the message is a note
	// (spec 0028): the web widget hears only its own contact and never a note.
	ContactID uuid.UUID
	Internal  bool
	// Typing says whether the agent started or stopped writing, in a
	// NoticeConversationTyping (spec 0028).
	Typing bool
}

// Notice types.
const (
	NoticeConversationCreated = "conversation.created"
	NoticeConversationUpdated = "conversation.updated"
	NoticeMessageCreated      = "message.created"
	NoticeMessageUpdated      = "message.updated"
	// NoticeConversationTyping: an agent started or stopped writing (spec 0028). Only the
	// web widget shows it to the contact.
	NoticeConversationTyping = "conversation.typing"
)

// Publisher announces a change in the transaction of ctx; it is delivered when that
// transaction commits (spec 0013). Optional.
type Publisher interface {
	Publish(ctx context.Context, n Notice) error
}

// Deps are what the service needs.
type Deps struct {
	Auth     Auth
	Tx       TxRunner
	Repo     Repository
	Messages MessageRepository
	Bulk     BulkRepository // spec 0026
	// Retention reads and deletes what the company's retention takes (spec 0085).
	Retention RetentionRepository
	// Scheduled keeps the scheduled messages and ActAs sends them as their authors (spec
	// 0083); ActAs is set late with UseActAs, nil until then (then nothing is sent).
	Scheduled ScheduledRepository
	ActAs     ActAs
	Macros    MacroApplier // spec 0026; set late with UseMacros, nil until then
	// Attributes checks custom attribute values (spec 0038); set late with UseAttributes.
	Attributes customattrs.Checker
	Auto       AutoRepository    // spec 0027
	Contact    ContactRepository // spec 0028; nil in processes without the web widget
	Assigner   Assigner          // spec 0027; set late with UseAssigner, nil until then
	Enqueuer   Enqueuer
	Deliverer  Deliverer
	// Reactions, ReactionJobs and Reactor are reactions to messages (spec 0045); with
	// Reactions nil no message shows or takes one. The worker needs Reactor.
	Reactions    ReactionRepository
	ReactionJobs ReactionEnqueuer
	Reactor      Reactor
	// Changer edits and deletes sent messages at the provider (spec 0055); nil edits and
	// deletes only where the channel is local.
	Changer   MessageChanger
	Publisher Publisher
	Inboxes   Inboxes
	Contacts  Contacts
	Teams     Teams // nil in processes that never list nor hand over (the worker)
	// Channels is nil in processes that never send nor show a conversation (the worker):
	// then no channel has capabilities.
	Channels Channels
	// Visitors is the web widget (spec 0028); set late with UseVisitors, nil until then.
	Visitors Visitors
	// Files is the attachments module (spec 0029); set late with UseFiles, nil until then
	// (then messages carry no files).
	Files Files
	// Notifier is the notifications module (spec 0030); set late with UseNotifier, nil
	// until then (then nobody is notified and notes cannot mention).
	Notifier Notifier
	// Automator is the automations module (spec 0031), set late with UseAutomator.
	Automator Automator
	// Assistant is the AI assistant (spec 0048), set late with UseAssistant; nil until then
	// (then the ai_assist step is skipped).
	Assistant Assistant
	// Flows runs the flows (spec 0063), set with UseFlows; nil until then.
	Flows Flows
	// Redactor hides sensitive data before texts are stored (spec 0066); nil stores them as they come.
	Redactor Redactor
	// Tone reads the customer's tone (spec 0058, module ai); nil reads nothing.
	Tone ToneReader
	// Memories hears about resolved conversations so the AI learns about the contact (spec
	// 0064, module ai); nil learns nothing.
	Memories MemoryListener
	// Consent hears the contact's opt-out and opt-in words (spec 0059, module campaigns);
	// nil hears nothing.
	Consent ConsentListener
	// SLA is the SLA module (spec 0034), set late with UseSLA; nil until then (then no
	// conversation shows an SLA).
	SLA    SLAReader
	Clock  clock.Clock
	IDs    interface{ New() uuid.UUID }
	Logger *slog.Logger
}

// Service is the conversations use cases.
type Service struct {
	d Deps
	// limiter limits changes of custom attribute values and types names the defined ones, for
	// the filter (spec 0038); set with UseAttributes.
	limiter customattrs.Limiter
	types   customattrs.Types
	// webhooks hears conversation and message events (spec 0043); set with UseWebhooks.
	webhooks Webhooks
	// receipts hides in the channel's receipts what a person hid by hand (spec 0066); set with
	// UseReceipts.
	receipts Receipts
}

// NewService returns the service.
func NewService(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	s := &Service{d: d}
	if d.Repo != nil {
		s.d.Repo = notifyingRepo{Repository: d.Repo, s: s}
	}
	if d.Messages != nil {
		s.d.Messages = notifyingMessages{MessageRepository: d.Messages, s: s}
	}
	return s
}

// ctxTenant puts the company of the validated person in ctx for tx.WithTenant.
func ctxTenant(ctx context.Context, a Actor) context.Context {
	return ptenancy.WithTenantID(ctx, a.TenantID)
}

// announce publishes a change of a conversation, and of one of its messages when m is set.
func (s *Service) announce(ctx context.Context, typ string, c domain.Conversation, m *domain.Message) error {
	if s.d.Publisher == nil {
		return nil
	}
	n := Notice{Type: typ, InboxID: c.InboxID, ConversationID: c.ID, ContactID: c.ContactID}
	if m != nil {
		n.MessageID, n.Seq = &m.ID, m.Seq
		n.Internal = m.Kind == domain.KindNote
	}
	return s.d.Publisher.Publish(ctx, n)
}

// announceMessage loads the conversation of a message and announces the message.
func (s *Service) announceMessage(ctx context.Context, typ string, m domain.Message) error {
	if s.d.Publisher == nil {
		return nil
	}
	c, err := s.d.Repo.Get(ctx, m.ConversationID)
	if err != nil {
		return err
	}
	return s.announce(ctx, typ, c, &m)
}
