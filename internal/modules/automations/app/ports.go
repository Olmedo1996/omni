// Package app holds the use cases of automation (spec 0031): managing rules, evaluating them
// when something happens in a conversation, testing them, their history, and the business
// hours and automatic replies of inboxes.
package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/automations/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

// Actor is the administrator of a request.
type Actor struct{ TenantID, UserID uuid.UUID }

// Authorizer lets only administrators manage automation (§3).
type Authorizer interface {
	Authorize(ctx context.Context) (Actor, error)
}

// TxRunner opens the transaction of the company of ctx (*tx.Runner).
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// Tenants is what the module needs from tenancy, in the transaction of ctx.
type Tenants interface {
	// LockTenantTx takes the company row lock until the transaction ends.
	LockTenantTx(ctx context.Context) error
	// TimeZone is the time zone of the company.
	TimeZone(ctx context.Context) (string, error)
}

// References tells, in the transaction of ctx, which inboxes, people and teams of r do not
// exist in the company (people: are not members of it).
type References interface {
	Missing(ctx context.Context, r domain.References) (map[uuid.UUID]bool, error)
}

// Directory gives names and channels, in the transaction of ctx. A missing value is "".
type Directory interface {
	Contact(ctx context.Context, contact uuid.UUID) (name, email, phone string, err error)
	InboxName(ctx context.Context, inbox uuid.UUID) (string, error)
	// InboxChannel is the provider of the inbox's connection (whatsapp, telegram, webchat,
	// simulator).
	InboxChannel(ctx context.Context, inbox uuid.UUID) (string, error)
	UserName(ctx context.Context, user uuid.UUID) (string, error)
}

// ConversationFacts is what the module reads of a conversation.
type ConversationFacts struct {
	ID, InboxID, ContactID uuid.UUID
	Number                 int64
	Status, Priority       string
	Tags                   []string
	AssigneeID, TeamID     *uuid.UUID
	FirstReplyAt           *time.Time
	// The message of the event (or the last one of the contact).
	HasMessage      bool
	MessageText     string
	MessageHasFiles bool
	// ChosenOption is the title of the option the message chose (spec 0062).
	ChosenOption    string
	FirstForContact bool
	// LastTeamMessageAt is when somebody of the team last wrote to the contact.
	LastTeamMessageAt *time.Time
	// Tone and ToneUrgent are the customer's tone as the AI last read it (spec 0075).
	Tone       string
	ToneUrgent bool
}

// Run is a rule acting: what the conversations module records as the actor.
type Run struct {
	RuleID   uuid.UUID // uuid.Nil for an automatic reply of the inbox
	RuleName string
	Depth    int
}

// Step is one action ready to run.
type Step struct {
	Kind            string
	Body            string
	ClientMessageID string
	Tags            []string
	Priority        string
	Team            uuid.UUID // uuid.Nil = out of its team
	User            uuid.UUID
	Until           time.Time
	Flow            uuid.UUID // start_flow (spec 0063)
	// Options make the message of send_message a message with options (spec 0062).
	Options *domain.Options
}

// The step kinds the conversations module runs.
const (
	StepSendMessage  = "send_message"
	StepAddNote      = "add_note"
	StepAddTags      = "add_tags"
	StepRemoveTags   = "remove_tags"
	StepSetPriority  = "set_priority"
	StepSetTeam      = "set_team"
	StepAssignUser   = "assign_user"
	StepAssignNobody = "assign_nobody"
	StepAutoAssign   = "auto_assign"
	StepResolve      = "resolve"
	StepSnooze       = "snooze"
)

// StepResult is what one step did, or the reason it could not be applied.
type StepResult struct {
	Applied bool
	Problem string
}

// Conversations is the conversations module. Every method runs in the transaction of ctx,
// which belongs to the company of the event.
type Conversations interface {
	// Facts reads a conversation; message nil takes the last message of the contact.
	Facts(ctx context.Context, id uuid.UUID, message *uuid.UUID) (ConversationFacts, error)
	RecentIDs(ctx context.Context, limit int) ([]uuid.UUID, error)
	// Lock takes the row lock of the conversation.
	Lock(ctx context.Context, id uuid.UUID) error
	// Apply runs the steps as the rule (or automatic reply) of r; a step that cannot be
	// applied comes back with its Problem and the others still run.
	Apply(ctx context.Context, r Run, id uuid.UUID, steps []Step) ([]StepResult, error)
	// CompanyTags are the most used tags of the company (what AI classification chooses from).
	CompanyTags(ctx context.Context, limit int) ([]string, error)
	// Episodes are where the open episodes of rules that wait start (spec 0052).
	Episodes(ctx context.Context, id uuid.UUID) (domain.Episodes, error)
	// AutoResolveDue are the open conversations of the inbox idle since before, oldest first
	// (spec 0082); AutoResolve closes one as r, after sending message when there is one.
	AutoResolveDue(ctx context.Context, r Run, inbox uuid.UUID, before time.Time, waiting bool, limit int) ([]uuid.UUID, error)
	AutoResolve(ctx context.Context, r Run, id uuid.UUID, before time.Time, waiting bool, message string) (bool, error)
}

// AutoResolveInbox is how one inbox closes idle conversations (spec 0082).
type AutoResolveInbox struct {
	InboxID uuid.UUID
	Hours   int
	Message string
	Waiting bool
}

// Texts are the variables of replies and macros (spec 0024), shared by the texts of rules.
type Texts interface {
	CheckVariables(text string) string
	UsedVariables(text string) []string
	Render(text string, v Values) string
}

// Values are the values of the variables of one conversation.
type Values struct {
	ContactName, ContactEmail, ContactPhone, AgentName, InboxName, Number string
}

// Trigger is an event to evaluate (spec 0031 §4), as the job carries it.
type Trigger struct {
	TenantID       uuid.UUID
	Event          domain.Event
	ConversationID uuid.UUID
	EventID        uuid.UUID
	MessageID      *uuid.UUID
	// OriginRule is the rule that caused it; nil when a person, a contact or the system did.
	OriginRule *uuid.UUID
	Depth      int
	// SLATarget is the missed target of an sla_missed event (spec 0034).
	SLATarget string
	// CSATRating is the rating (1 to 5) of a csat_received event (spec 0042).
	CSATRating int
	// SenderType is who wrote the message of a message_stored event (spec 0052).
	SenderType string
	// DealStageID is the stage a deal moved to, for deal_stage_changed (spec 0077).
	DealStageID *uuid.UUID
}

// SLA applies an SLA policy as a rule, in the transaction of ctx (spec 0034; the SLA module,
// set late with UseSLA). problem is a skip reason when it could not be applied.
type SLA interface {
	ApplyByRule(ctx context.Context, conversation, policy, rule uuid.UUID, ruleName string) (applied bool, problem string, err error)
}

// Classifier is the AI module (spec 0040, set late with UseClassifier). It runs outside any
// transaction, with the company of ctx: it chooses at most 3 of tags and a priority ("" or
// "none" = keep). reason is a skip reason (domain.ReasonAI...) with a nil error when the AI
// is not available or gave nothing usable; any other error may be retried. key makes a
// retry count once in the AI usage.
type Classifier interface {
	Classify(ctx context.Context, conversation, rule uuid.UUID, key string, tags []string) (chosen []string, priority, reason string, err error)
}

// ClassifyJob is one AI classification of a rule's run (spec 0040), as its job carries it.
type ClassifyJob struct {
	TenantID       uuid.UUID
	RunID          uuid.UUID
	Index          int
	ConversationID uuid.UUID
	RuleID         uuid.UUID
	RuleName       string
	Depth          int
}

// Enqueuer queues jobs in the transaction of ctx (River InsertTx).
type Enqueuer interface {
	EnqueueEvaluate(ctx context.Context, t Trigger) error
	EnqueueClassify(ctx context.Context, j ClassifyJob) error
}

// RunRecord is one evaluation of a rule (§8).
type RunRecord struct {
	ID             uuid.UUID
	RuleID         uuid.UUID
	RuleName       string
	RuleVersion    int32
	Snapshot       []byte
	EventID        uuid.UUID
	Event          domain.Event
	ConversationID uuid.UUID
	Depth          int
	Outcome        string
	Details        []domain.ActionResult
	CreatedAt      time.Time
	// ConversationNumber is filled by the history.
	ConversationNumber int64
}

// RunCursor is where a page of history starts.
type RunCursor struct {
	At time.Time
	ID uuid.UUID
}

// Repository is the persistence of the module. Every method runs in the transaction of
// ctx, which belongs to one company.
type Repository interface {
	ListRules(ctx context.Context) ([]domain.Rule, error)
	// ActiveRules are the active rules of the event, in their order.
	ActiveRules(ctx context.Context, event domain.Event) ([]domain.Rule, error)
	// HasWork reports whether the event has an active rule or, withReplies, the company an
	// inbox with an automatic reply.
	HasWork(ctx context.Context, event domain.Event, withReplies bool) (bool, error)
	GetRule(ctx context.Context, id uuid.UUID) (domain.Rule, error)
	CountRules(ctx context.Context) (int, error)
	NextPosition(ctx context.Context) (int, error)
	// InsertRule returns domain.ErrNameTaken for a name already used.
	InsertRule(ctx context.Context, r domain.Rule) (domain.Rule, error)
	// UpdateRule replaces the fields at version (domain.ErrVersionConflict otherwise).
	UpdateRule(ctx context.Context, id uuid.UUID, version int32, f domain.Fields, user uuid.UUID, now time.Time) (domain.Rule, error)
	SetActive(ctx context.Context, id uuid.UUID, active bool, user uuid.UUID, now time.Time) (domain.Rule, error)
	DeleteRule(ctx context.Context, id uuid.UUID) error
	SetPositions(ctx context.Context, ids []uuid.UUID, now time.Time) error
	// LastActed is when each rule last acted, for the list.
	LastActed(ctx context.Context) (map[uuid.UUID]time.Time, error)

	// RunOutcome is the outcome of the run of the rule for the event, or "" when none.
	RunOutcome(ctx context.Context, rule, event uuid.UUID) (string, error)
	// InsertRun returns false when the rule already ran for the event.
	InsertRun(ctx context.Context, r RunRecord) (bool, error)
	// RunDetails reads the results of a run's actions under its row lock; domain.ErrNotFound
	// once the run is gone (purged with its conversation).
	RunDetails(ctx context.Context, run uuid.UUID) ([]domain.ActionResult, error)
	// SetRunDetails replaces the results of a run's actions.
	SetRunDetails(ctx context.Context, run uuid.UUID, details []domain.ActionResult) error
	// ActedSince counts the runs that acted on the conversation since t.
	ActedSince(ctx context.Context, rule, conversation uuid.UUID, t time.Time) (int, error)
	ListRuns(ctx context.Context, rule uuid.UUID, after *RunCursor, limit int) ([]RunRecord, error)
	PurgeRuns(ctx context.Context, before time.Time) (int64, error)
	TenantIDs(ctx context.Context) ([]uuid.UUID, error)

	// AutoReplies are the settings of the inbox; zero value without a row.
	AutoReplies(ctx context.Context, inbox uuid.UUID) (domain.AutoReplies, error)
	// SaveAutoReplies stores them at version (0 = a new row); domain.ErrVersionConflict
	// when the stored row moved on.
	SaveAutoReplies(ctx context.Context, inbox uuid.UUID, a domain.AutoReplies, user uuid.UUID, now time.Time) (domain.AutoReplies, error)
	// AutoResolveInboxes are the inboxes of the company that close idle conversations (spec 0082).
	AutoResolveInboxes(ctx context.Context) ([]AutoResolveInbox, error)
	// ClaimAutoReply records that the reply of the kind goes out for the conversation on
	// day; false when it already went.
	ClaimAutoReply(ctx context.Context, conversation uuid.UUID, kind string, day time.Time) (bool, error)

	// ArmWait arms w, or moves the time of the pending no_customer_reply wait of its episode
	// (spec 0052).
	ArmWait(ctx context.Context, w domain.Wait, now time.Time) error
	// ClaimDueWaits takes up to limit due waits of the company and marks them executing.
	ClaimDueWaits(ctx context.Context, now time.Time, limit int) ([]domain.Wait, error)
	// FinishWait marks a wait executed or skipped (with its reason).
	FinishWait(ctx context.Context, id uuid.UUID, status, reason string, now time.Time) error
	// DiscardRuleWaits skips the pending waits of a rule.
	DiscardRuleWaits(ctx context.Context, rule uuid.UUID, now time.Time) error
	// PurgeWaits deletes the finished waits older than before.
	PurgeWaits(ctx context.Context, before time.Time) (int64, error)
	// TenantsWithDueWaits are the companies with a wait due at now; it runs without a
	// company.
	TenantsWithDueWaits(ctx context.Context, now time.Time) ([]uuid.UUID, error)
}

// Deps are the ports every use case shares.
type Deps struct {
	Auth          Authorizer
	Tx            TxRunner
	Repo          Repository
	Tenants       Tenants
	References    References
	Directory     Directory
	Conversations Conversations
	Texts         Texts
	Enqueuer      Enqueuer
	// SLA is the SLA module, nil until UseSLA (then apply_sla is skipped).
	SLA SLA
	// Classifier is the AI module, nil until UseClassifier (then ai_classify is skipped).
	Classifier Classifier
	Clock      clock.Clock
	IDs        id.Generator
	Logger     *slog.Logger
}

// Service holds the use cases.
type Service struct{ d Deps }

// UseSLA connects the SLA module (spec 0034).
func (s *Service) UseSLA(x SLA) { s.d.SLA = x }

// UseClassifier connects the AI module (spec 0040).
func (s *Service) UseClassifier(c Classifier) { s.d.Classifier = c }

// NewService returns the use cases over d.
func NewService(d Deps) *Service {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Service{d: d}
}

func (s *Service) now() time.Time { return s.d.Clock.Now() }
