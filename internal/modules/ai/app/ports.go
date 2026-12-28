// Package app holds the use cases of the AI foundation (spec 0040): the settings of a company
// (providers, models, features, limits, prompts), its usage and cost, and the actions an agent
// runs in a conversation. A call to a provider never runs inside a database transaction.
package app

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

// Actor is the person of a request in their active company.
type Actor struct {
	TenantID, UserID uuid.UUID
	Admin            bool
}

// Authorizer checks a request.
type Authorizer interface {
	// Manage needs ai.manage (admins).
	Manage(ctx context.Context) (Actor, error)
	// Member is any member of the company.
	Member(ctx context.Context) (Actor, error)
	// ManageKnowledge needs knowledge.manage (admins and supervisors), to make a FAQ from a
	// conversation (spec 0041).
	ManageKnowledge(ctx context.Context) (Actor, error)
}

// Conversations is what the actions need of the conversations module.
type Conversations interface {
	// Access confirms that the signed-in person may write in the conversation and returns
	// their company and user; domain.ErrNotFound when they may not see it.
	Access(ctx context.Context, conversation uuid.UUID) (tenant, user uuid.UUID, err error)
	// Transcript reads the newest messages of a conversation in the transaction of ctx,
	// without checking any permission.
	Transcript(ctx context.Context, conversation uuid.UUID, limit int) (domain.Transcript, error)
}

// Tenants is what the module needs of tenancy.
type Tenants interface {
	// TimeZoneTx is the time zone of the company, in the transaction of ctx.
	TimeZoneTx(ctx context.Context, tenant uuid.UUID) (*time.Location, error)
}

// TxRunner opens the transaction of the company of ctx (*tx.Runner).
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// Keyring seals the API keys at rest (*credcrypt.Keyring).
type Keyring interface {
	Seal(plaintext, aad []byte) ([]byte, int16, error)
	Open(blob, aad []byte, keyID int16) ([]byte, error)
}

// Target is where a call goes: the provider, its key and the model.
type Target struct {
	Kind    domain.Kind
	BaseURL string
	Key     string
	Model   string
}

// Answer is what a provider returned. Reported says the provider gave the tokens; otherwise
// they are estimated.
type Answer struct {
	Text                      string
	InputTokens, OutputTokens int
	Reported                  bool
	// Dimensions is the length of an embedding; Vectors are the embeddings of the texts, in
	// their order.
	Dimensions int
	Vectors    [][]float32
	// AudioSeconds is how long a transcribed audio was (Reported when the provider said it);
	// Language is the language it heard (spec 0054).
	AudioSeconds int
	Language     string
}

// ImageFile is an image a vision model reads (spec 0054): its bytes, at most MaxImageBytes.
type ImageFile struct {
	Data        []byte
	ContentType string
}

// AudioFile is an audio to transcribe. Body is read once.
type AudioFile struct {
	Body        io.Reader
	Filename    string
	ContentType string
	Size        int64
	// Language is a hint of the language spoken (ISO 639-1); empty lets the model detect it.
	Language string
}

// LLM calls the providers. Failures are a *domain.ProviderError or context.Canceled.
type LLM interface {
	Chat(ctx context.Context, t Target, msgs []domain.Message, maxTokens int) (Answer, error)
	Embed(ctx context.Context, t Target, texts []string) (Answer, error)
	Models(ctx context.Context, t Target) ([]string, error)
	// Transcribe turns an audio into text (spec 0054).
	Transcribe(ctx context.Context, t Target, f AudioFile) (Answer, error)
	// ReadImage asks a chat model with vision what an image shows and the text in it, with
	// domain.ImagePrompt (spec 0054).
	ReadImage(ctx context.Context, t Target, f ImageFile) (Answer, error)
}

// Publisher announces in the transaction of ctx that the AI spending of the company changed
// (it crossed a warning, or the budget changed).
type Publisher interface {
	UsageChanged(ctx context.Context) error
}

// SealedKey is the stored form of an API key.
type SealedKey struct {
	Ciphertext []byte
	KeyID      int16
}

// Usage is one row of the ledger.
type Usage struct {
	ID             uuid.UUID
	Feature        domain.Feature
	ProviderID     *uuid.UUID
	ProviderName   string
	ProviderKind   domain.Kind
	Model          string
	UserID         *uuid.UUID
	RuleID         *uuid.UUID
	ConversationID *uuid.UUID
	InputTokens    int
	OutputTokens   int
	Estimated      bool
	CostE8         int64
	Result         string
	Duration       time.Duration
	IdempotencyKey string
	// AudioSeconds is how long a transcribed audio was (spec 0054).
	AudioSeconds int
	CreatedAt    time.Time
}

// UsageGroup is the total of a month for one provider, model, feature or person.
type UsageGroup struct {
	Key          string
	Calls        int64
	Failed       int64
	InputTokens  int64
	OutputTokens int64
	CostE8       int64
	Estimated    int64
	AudioSeconds int64
}

// Group of the usage screen.
const (
	GroupProvider = "provider"
	GroupModel    = "model"
	GroupFeature  = "feature"
	GroupUser     = "user"
)

// Prompt is a prompt a company changed.
type Prompt struct {
	Key       domain.PromptKey
	Content   string
	UpdatedBy *uuid.UUID
	UpdatedAt time.Time
}

// Repository is the persistence of the module, in the transaction of ctx.
type Repository interface {
	// Assistant is the company's assistant (spec 0048), its defaults when never saved;
	// SaveAssistant creates it with version 0, otherwise the version must match.
	Assistant(ctx context.Context, tenant uuid.UUID) (domain.Assistant, error)
	SaveAssistant(ctx context.Context, tenant uuid.UUID, a domain.Assistant, version int32, by uuid.UUID, now time.Time) (domain.Assistant, error)
	ListProviders(ctx context.Context) ([]domain.Provider, error)
	GetProvider(ctx context.Context, id uuid.UUID) (domain.Provider, *SealedKey, error)
	// InsertProvider and UpdateProvider return domain.ErrNameTaken when the name is taken.
	InsertProvider(ctx context.Context, tenant uuid.UUID, p domain.Provider, key *SealedKey, now time.Time) (domain.Provider, error)
	// UpdateProvider saves p at version; setKey replaces the key with key (nil removes it).
	// domain.ErrVersion when it changed.
	UpdateProvider(ctx context.Context, p domain.Provider, setKey bool, key *SealedKey, version int32, now time.Time) (domain.Provider, error)
	DeleteProvider(ctx context.Context, id uuid.UUID) error
	// MarkProvider keeps the result of the last call: reason "" is a success.
	MarkProvider(ctx context.Context, id uuid.UUID, reason string, now time.Time) error

	ListModels(ctx context.Context) ([]domain.Model, error)
	GetModel(ctx context.Context, id uuid.UUID) (domain.Model, error)
	// InsertModel and UpdateModel return domain.ErrModelTaken when the provider has it.
	InsertModel(ctx context.Context, tenant uuid.UUID, m domain.Model, now time.Time) (domain.Model, error)
	UpdateModel(ctx context.Context, m domain.Model, version int32, now time.Time) (domain.Model, error)
	DeleteModel(ctx context.Context, id uuid.UUID) error

	// Settings returns the settings of the company, the defaults when it has none.
	Settings(ctx context.Context, tenant uuid.UUID) (domain.Settings, error)
	// SaveSettings writes them at version (0 the first time); domain.ErrVersion when it
	// changed. It forgets the warnings sent, so a raised budget warns again.
	SaveSettings(ctx context.Context, tenant uuid.UUID, s domain.Settings, version int32, now time.Time) (domain.Settings, error)
	// MarkWarned records that the warning of a level (80 or 100) of month was sent; false
	// when it already was.
	MarkWarned(ctx context.Context, tenant uuid.UUID, level int, month string) (bool, error)

	Prompts(ctx context.Context) ([]Prompt, error)
	PutPrompt(ctx context.Context, tenant uuid.UUID, p Prompt) error
	DeletePrompt(ctx context.Context, key domain.PromptKey) error

	// SpentSince is the cost of the company's calls since a time, in 1e-8 USD.
	SpentSince(ctx context.Context, since time.Time) (int64, error)
	// CallsSince counts the successful calls of a person since a time.
	CallsSince(ctx context.Context, user uuid.UUID, since time.Time) (int64, error)
	// InsertUsage adds a row; false when its idempotency key was already used.
	InsertUsage(ctx context.Context, tenant uuid.UUID, u Usage) (bool, error)
	UsageByGroup(ctx context.Context, group string, from, to time.Time) ([]UsageGroup, error)
	// TenantIDs lists every company (outside any company).
	TenantIDs(ctx context.Context) ([]uuid.UUID, error)
	// PurgeUsage deletes the company's rows older than before, at most limit.
	PurgeUsage(ctx context.Context, before time.Time, limit int) (int64, error)

	// CopilotAnswer is the answer a request of the copilot already got; domain.ErrNotFound
	// when it got none.
	CopilotAnswer(ctx context.Context, key string) (CopilotAnswer, error)
	// CopilotTurns are the newest turns of a person about a conversation, oldest first.
	CopilotTurns(ctx context.Context, conversation, user uuid.UUID, limit int) ([]CopilotTurn, error)
	// SaveCopilot keeps a question and its answer and drops the person's turns beyond keep;
	// false when the request was already saved.
	SaveCopilot(ctx context.Context, tenant uuid.UUID, ex CopilotExchange, keep int) (bool, error)
	// ClearCopilot deletes the person's turns about a conversation.
	ClearCopilot(ctx context.Context, conversation, user uuid.UUID) error
	// PurgeCopilot deletes the company's turns older than before, at most limit.
	PurgeCopilot(ctx context.Context, before time.Time, limit int) (int64, error)
}

// CopilotAnswer is what the copilot answered and the sources it used (never their text).
type CopilotAnswer struct {
	Text    string
	Sources []Source
}

// CopilotTurn is one kept message of the copilot chat.
type CopilotTurn struct {
	ID        uuid.UUID
	Role      string
	Content   string
	Sources   []Source
	CreatedAt time.Time
}

// CopilotExchange is a question of a person to the copilot and its answer.
type CopilotExchange struct {
	QuestionID, AnswerID   uuid.UUID
	ConversationID, UserID uuid.UUID
	Question               string
	Answer                 CopilotAnswer
	RequestKey             string
	AskedAt, AnsweredAt    time.Time
}

// Deps are the ports of the use cases.
type Deps struct {
	Auth          Authorizer
	Tx            TxRunner
	Repo          Repository
	Conversations Conversations
	Tenants       Tenants
	Keyring       Keyring
	LLM           LLM
	Publisher     Publisher
	// Knowledge is the company's knowledge base (spec 0041); nil without it.
	Knowledge Knowledge
	// Attended and AssistantJobs serve the assistant that answers customers (spec 0048);
	// set with UseAssistant, nil until then (then it never attends a conversation).
	Attended      Attended
	AssistantJobs AssistantJobs
	// Spec 0058: the tone of the customer.
	Toned    Toned
	ToneJobs ToneJobs
	// Spec 0064: what omni knows of the customer and what the AI remembers, set with
	// UseMemories; nil until then (then the AI reads only the conversation).
	Profiles Profiles
	// Redactor hides sensitive data (spec 0066); set late with UseRedactor.
	Redactor   Redactor
	MemoryJobs MemoryJobs
	// Teams names the teams the assistant may hand over to (spec 0064); nil offers none.
	Teams Teams
	// The external actions (spec 0064 §4.3), set with UseExternal; nil offers none.
	External        ExternalRepository
	Caller          Caller
	Limiter         Limiter
	Identities      Identities
	ExternalPrivate bool
	// Readings keeps what the AI read from files; Files, ReadingJobs and Messages serve the
	// transcriptions (spec 0054), set with UseFiles; without them nothing is transcribed.
	Readings    ReadingRepository
	Files       Files
	ReadingJobs ReadingJobs
	Messages    Messages
	Clock       clock.Clock
	IDs         id.Generator
	Logger      *slog.Logger
}

// Source is a piece of the knowledge base a suggested reply leaned on (spec 0041).
type Source struct {
	ID      uuid.UUID
	Kind    string
	Title   string
	URL     string
	Content string
}

// Knowledge searches the company's knowledge base. It runs outside any transaction, with the
// company of ctx; key makes a retry count once.
type Knowledge interface {
	Retrieve(ctx context.Context, text, key string) ([]Source, error)
}

// Service holds the use cases.
type Service struct{ d Deps }

// UseKnowledge sets the knowledge base, which is wired after this module (it uses the
// embeddings of this module). Call it before serving.
func (s *Service) UseKnowledge(k Knowledge) { s.d.Knowledge = k }

// Redactor hides sensitive data before a text reaches a model or is stored (spec 0066): in
// place, in the transaction of ctx. An error means the text must not go on.
type Redactor interface {
	Redact(ctx context.Context, plain []*string, html []*string) ([]string, error)
}

// UseRedactor sets the rules that hide sensitive data in what a person writes to the AI and in
// what the AI reads from files. Without one texts go as they are.
func (s *Service) UseRedactor(r Redactor) { s.d.Redactor = r }

// redact hides sensitive data in the texts, in place, in the transaction of ctx.
func (s *Service) redact(ctx context.Context, texts ...*string) error {
	if s.d.Redactor == nil {
		return nil
	}
	_, err := s.d.Redactor.Redact(ctx, texts, nil)
	return err
}

// NewService returns the use cases over d.
func NewService(d Deps) *Service { return &Service{d: d} }
