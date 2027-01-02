// Package ai is the public API of the AI foundation module (spec 0040): each company's
// providers and models, the features that use them, the monthly budget and daily cap, the
// prompts, the usage and cost ledger, and the actions an agent runs in a conversation. Other
// modules import only this package.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/modules/ai/adapters/call"
	aihttp "github.com/Olmedo1996/omni/internal/modules/ai/adapters/http"
	aijobs "github.com/Olmedo1996/omni/internal/modules/ai/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/ai/adapters/llm"
	"github.com/Olmedo1996/omni/internal/modules/ai/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/ai/app"
	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
	"github.com/Olmedo1996/omni/internal/modules/attachments"
	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/realtime"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Deps are what the module needs.
type Deps struct {
	Pool          *pgxpool.Pool
	Logger        *slog.Logger
	Tenancy       *tenancy.Module
	Conversations *conversations.Module
	Contacts      *contacts.Module
	// Keyring seals the API keys (the credentials keyring, ADR-0040).
	Keyring *credcrypt.Keyring
	// AllowPrivateNetwork is AI_ALLOW_PRIVATE_NETWORK; Timeout is AI_TIMEOUT.
	AllowPrivateNetwork bool
	Timeout             time.Duration
	// LLM replaces the provider client (tests); nil uses the real one.
	LLM   app.LLM
	Clock clock.Clock
}

// Module wires the use cases and adapters of the AI foundation.
type Module struct {
	svc    *app.Service
	logger *slog.Logger
	clock  clock.Clock
}

// New wires the module.
func New(d Deps) *Module {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.LLM == nil {
		d.LLM = llm.New(llm.Options{AllowPrivate: d.AllowPrivateNetwork, Timeout: d.Timeout})
	}
	return &Module{logger: d.Logger, clock: d.Clock, svc: app.NewService(app.Deps{
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{},
		Conversations: conversationsAdapter{conversations: d.Conversations, contacts: d.Contacts}, Readings: postgres.Repo{},
		Tenants: tenantsAdapter{d.Tenancy}, Keyring: d.Keyring, LLM: d.LLM, Publisher: publisher{},
		Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger,
	})}
}

// Mount registers the AI HTTP routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(aihttp.BodyLimit)
		aihttp.HandlerWithOptions(aihttp.NewStrictHandlerWithOptions(
			aihttp.NewServer(m.svc), nil, aihttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), aihttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// AddWorkers registers the daily purges and the assistant's replies (spec 0048).
func (m *Module) AddWorkers(ws *jobs.Workers) {
	aijobs.AddPurgeWorker(ws, m.svc, m.logger)
	aijobs.AddPurgeCopilotWorker(ws, m.svc, m.logger)
	aijobs.AddAssistantWorker(ws, m.svc)
	aijobs.AddReadWorker(ws, m.svc)
	aijobs.AddToneWorker(ws, m.svc)
	aijobs.AddMemoryWorker(ws, m.svc)
}

// UseFiles connects the transcription of audios (spec 0054): the attachments module tells it
// which files are ready and gives their content, the jobs read them, and the conversations
// module announces the message whose file was read. Without jobs nothing is transcribed.
func (m *Module) UseFiles(att *attachments.Module, conv *conversations.Module, j Inserter) {
	if j == nil || att == nil {
		return
	}
	f := filesAdapter{att}
	m.svc.UseFiles(f, aijobs.ReadingEnqueuer{Jobs: j}, conv)
	att.UseReadyHook(func(ctx context.Context, a attachments.Attachment) error {
		return m.svc.FileReady(ctx, a.TenantID, fileInfo(a))
	})
}

// TranscribeFile queues the transcript of an audio of a conversation, in the transaction of
// ctx, when the company's AI transcribes (spec 0069 part 3: a call's recording).
func (m *Module) TranscribeFile(ctx context.Context, tenant, attachment uuid.UUID) error {
	return m.svc.TranscribeFile(ctx, tenant, attachment)
}

// filesAdapter reads the files of the attachments module.
type filesAdapter struct{ m *attachments.Module }

var _ app.Files = filesAdapter{}

func fileInfo(a attachments.Attachment) app.FileInfo {
	return app.FileInfo{
		ID: a.ID, ConversationID: a.ConversationID, MessageID: a.MessageID, Kind: string(a.Kind), Filename: a.Filename,
		ContentType: a.ContentType, Size: a.SizeBytes, Ready: a.Status == attachments.StatusReady,
		FromCustomer: a.UploadedByType == attachments.ByProvider || a.UploadedByType == attachments.ByVisitor,
	}
}

func (f filesAdapter) File(ctx context.Context, tenant, id uuid.UUID) (app.FileInfo, error) {
	a, err := f.m.Get(ctx, tenant, id)
	if errors.Is(err, attachments.ErrNotFound) {
		return app.FileInfo{}, domain.ErrNotFound
	}
	return fileInfo(a), err
}

func (f filesAdapter) Open(ctx context.Context, tenant, id uuid.UUID) (app.FileInfo, io.ReadCloser, error) {
	a, o, err := f.m.Read(ctx, tenant, id)
	if errors.Is(err, attachments.ErrNotFound) {
		return app.FileInfo{}, nil, domain.ErrNotFound
	}
	if err != nil {
		return app.FileInfo{}, nil, err
	}
	return fileInfo(a), o.Body, nil
}

// Inserter queues jobs in the transaction of the context (*jobs.Client).
type Inserter = aijobs.Inserter

// UseAssistant connects the assistant that answers customers (spec 0048) both ways: the
// conversations module hands it conversations and the contact's messages, and it answers
// through that module. Without jobs it never attends a conversation.
func (m *Module) UseAssistant(conv *conversations.Module, j Inserter) {
	if j == nil {
		return
	}
	m.svc.UseAssistant(attendedAdapter{conv}, aijobs.AssistantEnqueuer{Jobs: j, Clock: m.clock})
	conv.UseAssistant(m.svc)
}

// UseTone connects the reading of the customer's tone (spec 0058) both ways: the
// conversations module asks for a reading after each message of the contact, and the reading
// is kept there. Without jobs nothing is read.
func (m *Module) UseTone(conv *conversations.Module, j Inserter) {
	if j == nil {
		return
	}
	m.svc.UseTone(tonedAdapter{conv}, aijobs.ToneEnqueuer{Jobs: j, Clock: m.clock})
	conv.UseTone(m.svc)
}

// UseMemories connects what the AI remembers of contacts (spec 0064) both ways: the
// conversations module tells it when a conversation is resolved, and the contacts module
// keeps the memories. types names the contact attributes the assistant reads; nil names them
// by their keys. Without jobs nothing is learned, but what is stored is still read.
func (m *Module) UseMemories(conv *conversations.Module, ctc *contacts.Module, types customattrs.Types, j Inserter) {
	if conv == nil || ctc == nil {
		return
	}
	var jobs app.MemoryJobs
	if j != nil {
		jobs = aijobs.MemoryEnqueuer{Jobs: j, Clock: m.clock}
		conv.UseMemories(m.svc)
	}
	m.svc.UseMemories(profilesAdapter{conv: conv, contacts: ctc, types: types}, jobs)
}

// profilesAdapter reads what omni knows of customers with the conversations, contacts and
// attributes modules.
type profilesAdapter struct {
	conv     *conversations.Module
	contacts *contacts.Module
	types    customattrs.Types
}

var _ app.Profiles = profilesAdapter{}

func (a profilesAdapter) ContactOf(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	c, err := a.conv.ContactOf(ctx, id)
	if errors.Is(err, conversations.ErrNotFound) {
		return uuid.Nil, domain.ErrNotFound
	}
	return c, err
}

func (a profilesAdapter) Profile(ctx context.Context, id uuid.UUID, keys []string) (domain.Profile, error) {
	c, err := a.contacts.Get(ctx, id)
	if errors.Is(err, contacts.ErrNotFound) {
		return domain.Profile{}, nil
	}
	if err != nil {
		return domain.Profile{}, err
	}
	if c.IsDeleted() {
		return domain.Profile{}, nil
	}
	var p domain.Profile
	if c.Name != nil {
		p.Name = *c.Name
	}
	if len(keys) > 0 && len(c.CustomAttributes) > 0 {
		var fields map[string]customattrs.Field
		if a.types != nil {
			if fields, err = a.types.TypesTx(ctx, customattrs.ModelContact); err != nil {
				return domain.Profile{}, err
			}
		}
		for _, k := range keys {
			v, ok := c.CustomAttributes[k]
			if !ok || v == nil {
				continue
			}
			label := k
			if f, ok := fields[k]; ok && f.Name != "" {
				label = f.Name
			} else if a.types != nil {
				continue // the attribute was deleted
			}
			p.Attributes = append(p.Attributes, domain.ProfileAttribute{Label: label, Value: attributeText(v)})
		}
	}
	ms, err := a.contacts.AIMemories(ctx, id)
	if err != nil {
		return domain.Profile{}, err
	}
	for _, x := range ms {
		p.Memories = append(p.Memories, x.Text)
	}
	return p, nil
}

// attributeText is a stored attribute value as text.
func attributeText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case bool:
		if x {
			return "yes"
		}
		return "no"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

func (a profilesAdapter) Memories(ctx context.Context, id uuid.UUID) ([]domain.StoredMemory, error) {
	ms, err := a.contacts.AIMemories(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]domain.StoredMemory, len(ms))
	for i, x := range ms {
		out[i] = domain.StoredMemory{ID: x.ID, Version: x.Version, Text: x.Text, ByPerson: x.Source != contacts.MemoryAI}
	}
	return out, nil
}

func (a profilesAdapter) ApplyMemories(ctx context.Context, id, conversation uuid.UUID, ch domain.MemoryChanges) (int, error) {
	in := contacts.MemoryChange{ConversationID: conversation, Add: ch.Add}
	for _, u := range ch.Update {
		in.Update = append(in.Update, contacts.MemoryEdit{ID: u.ID, Version: u.Version, Text: u.Text})
	}
	for _, r := range ch.Remove {
		in.Remove = append(in.Remove, contacts.MemoryEdit{ID: r.ID, Version: r.Version})
	}
	return a.contacts.ApplyAIMemories(ctx, id, in)
}

func (a profilesAdapter) AssistantAttended(ctx context.Context, id uuid.UUID) (bool, error) {
	return a.conv.AssistantAttended(ctx, id)
}

// tonedAdapter reads and keeps the tone through the conversations module.
type tonedAdapter struct{ m *conversations.Module }

var _ app.Toned = tonedAdapter{}

func (a tonedAdapter) ToneState(ctx context.Context, id uuid.UUID) (app.ToneState, error) {
	st, err := a.m.ToneState(ctx, id)
	return app.ToneState{LastIncomingSeq: st.LastIncomingSeq, ToneSeq: st.ToneSeq}, err
}

func (a tonedAdapter) SetTone(ctx context.Context, id uuid.UUID, r domain.ToneReading, seq int64, raise bool) error {
	return a.m.SetTone(ctx, id, conversations.ToneInput{Tone: string(r.Tone), Urgent: r.Urgent, Reason: r.Reason}, seq, raise)
}

// attendedAdapter answers and hands over through the conversations module, as the assistant.
type attendedAdapter struct{ m *conversations.Module }

var _ app.Attended = attendedAdapter{}

func (a attendedAdapter) State(ctx context.Context, id uuid.UUID) (app.AttendedState, error) {
	st, err := a.m.AssistantState(ctx, id)
	if err != nil {
		return app.AttendedState{}, err
	}
	return app.AttendedState{
		Active: st.Active, Replies: st.Replies, AnsweredSeq: st.AnsweredSeq,
		LastIncomingSeq: st.LastIncomingSeq, LastIncomingText: st.LastIncomingText,
	}, nil
}

func (a attendedAdapter) as(ctx context.Context, name string) (context.Context, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, ptenancy.ErrNoTenant
	}
	return conversations.WithAssistant(ctx, conversations.AssistantActor{TenantID: tenant, Name: name}), nil
}

func (a attendedAdapter) Reply(ctx context.Context, name string, id uuid.UUID, fromSeq, seq int64, text, clientID string) error {
	ctx, err := a.as(ctx, name)
	if err != nil {
		return err
	}
	err = a.m.AssistantReply(ctx, id, fromSeq, seq, text, clientID)
	switch {
	case errors.Is(err, conversations.ErrNotAttended), errors.Is(err, conversations.ErrNotFound):
		return app.ErrNotAttended
	case errors.Is(err, conversations.ErrReplyWindowClosed):
		return app.ErrWindowClosed
	}
	return err
}

func (a attendedAdapter) Handoff(ctx context.Context, name string, id uuid.UUID, reason, message, clientID string) error {
	ctx, err := a.as(ctx, name)
	if err != nil {
		return err
	}
	err = a.m.AssistantHandoff(ctx, id, reason, message, clientID)
	if errors.Is(err, conversations.ErrNotAttended) || errors.Is(err, conversations.ErrNotFound) {
		return nil // a person took it meanwhile
	}
	return err
}

// UseTeams names the teams the assistant may hand a conversation to (spec 0064).
func (m *Module) UseTeams(t app.Teams) { m.svc.UseTeams(t) }

// Identities reads the customer's identity on the channel of a conversation (spec 0064 §5.4).
type Identities = app.Identities

// Identity is the customer's identity on the channel; empty when the channel gives none.
type Identity = domain.Identity

// Limiter counts the calls of each company (*ratelimit.KeyedLimiter).
type Limiter = app.Limiter

// UseExternal connects the assistant's external actions (spec 0064 §4.3): the identity of the
// channel, the limit of calls and whether they may reach private networks
// (AI_ACTIONS_ALLOW_PRIVATE_NETWORK).
func (m *Module) UseExternal(ids Identities, l Limiter, allowPrivate bool) {
	m.svc.UseExternal(postgres.Repo{}, call.New(allowPrivate), l, ids, allowPrivate)
}

// RateLimits are the module's limits: the calls of the external actions per company.
func RateLimits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{app.RateLimitPolicy: {Rate: domain.ExternalCallsPerMinute, Period: time.Minute}}
}

// PeriodicJobs are the module's scheduled jobs: the daily purge of usage older than 13 months.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{aijobs.PurgePeriodicJob(), aijobs.PurgeCopilotPeriodicJob()}
}

// PurgeUsage deletes the usage older than 13 months of every company (the daily job).
func (m *Module) PurgeUsage(ctx context.Context) (int64, error) { return m.svc.PurgeUsage(ctx) }

// authAdapter checks the permissions of the AI over tenancy.
type authAdapter struct{}

var _ app.Authorizer = authAdapter{}

func (authAdapter) Manage(ctx context.Context) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, tenancy.PermAIManage) // returns an *httpx.Error as is
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID, Admin: true}, nil
}

func (authAdapter) Member(ctx context.Context) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, tenancy.PermConversationsRead)
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID, Admin: m.Can(tenancy.PermAIManage)}, nil
}

func (authAdapter) ManageKnowledge(ctx context.Context) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, tenancy.PermKnowledgeManage)
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID, Admin: m.Can(tenancy.PermAIManage)}, nil
}

// tenantsAdapter reads the company's time zone.
type tenantsAdapter struct{ m *tenancy.Module }

func (a tenantsAdapter) TimeZoneTx(ctx context.Context, tenant uuid.UUID) (*time.Location, error) {
	name, err := a.m.TenantTimeZoneTx(ctx, tenant)
	if err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC, nil //nolint:nilerr // a zone the server does not know counts as UTC
	}
	return loc, nil
}

// conversationsAdapter checks access and reads transcripts with the conversations module.
type conversationsAdapter struct {
	conversations *conversations.Module
	contacts      *contacts.Module
}

var _ app.Conversations = conversationsAdapter{}

func (a conversationsAdapter) Access(ctx context.Context, id uuid.UUID) (uuid.UUID, uuid.UUID, error) {
	tenant, user, err := a.conversations.Access(ctx, id, true)
	if errors.Is(err, conversations.ErrNotFound) {
		return uuid.Nil, uuid.Nil, domain.ErrNotFound
	}
	return tenant, user, err
}

func (a conversationsAdapter) Transcript(ctx context.Context, id uuid.UUID, limit int) (domain.Transcript, error) {
	t, err := a.conversations.Transcript(ctx, id, limit)
	if errors.Is(err, conversations.ErrNotFound) {
		return domain.Transcript{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Transcript{}, err
	}
	out := domain.Transcript{Channel: t.Provider, Resolved: t.Resolved}
	if c, err := a.contacts.Get(ctx, t.ContactID); err == nil && c.ErasedAt == nil && c.Name != nil {
		out.FirstName = domain.FirstName(*c.Name)
	}
	for _, l := range t.Lines {
		out.Lines = append(out.Lines, domain.Line{Author: l.Author, Text: l.Text, At: l.At, Files: l.Files})
	}
	return out, nil
}

// publisher announces ai.usage.changed to every member of the company of ctx at commit.
type publisher struct{}

func (publisher) UsageChanged(ctx context.Context) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	return realtime.Publish(ctx, realtime.Event{Type: realtime.AIUsageChanged, TenantID: tenant})
}

// Why embeddings could not be made (spec 0041): the reasons a pending chunk waits for.
const (
	EmbedNotConfigured = "ai_not_configured"
	EmbedDisabled      = "ai_disabled"
	EmbedBudget        = "ai_budget_reached"
	EmbedProvider      = "ai_provider_error"
)

// Embed makes the embeddings of texts (at most 64) with the company's embedding model, with the
// company of ctx and outside any transaction, and returns the model they belong to. reason is
// set, with a nil error, when the AI is not available or the provider failed; other errors may
// be retried. key makes a retry count once in the usage.
func (m *Module) Embed(ctx context.Context, key string, texts []string) (vectors [][]float32, model uuid.UUID, reason string, err error) {
	vectors, model, err = m.svc.Embed(ctx, key, texts)
	var pe *domain.ProviderError
	switch {
	case errors.Is(err, domain.ErrNotConfigured):
		return nil, uuid.Nil, EmbedNotConfigured, nil
	case errors.Is(err, domain.ErrDisabled):
		return nil, uuid.Nil, EmbedDisabled, nil
	case errors.Is(err, domain.ErrBudgetReached):
		return nil, uuid.Nil, EmbedBudget, nil
	case errors.As(err, &pe):
		return nil, uuid.Nil, EmbedProvider, nil
	}
	return vectors, model, "", err
}

// EmbeddingModel is the embedding model the company of ctx chose, in the transaction of ctx;
// false when there is none or the AI is off.
func (m *Module) EmbeddingModel(ctx context.Context) (uuid.UUID, bool, error) {
	return m.svc.EmbeddingModel(ctx)
}

// Source is a piece of the knowledge base given to a suggested reply (spec 0041).
type Source = app.Source

// Knowledge searches the company's knowledge base for what a reply may lean on.
type Knowledge = app.Knowledge

// Redactor hides sensitive data (spec 0066).
type Redactor = app.Redactor

// UseKnowledge sets the knowledge base the suggested replies read; the knowledge module is
// wired after this one because it uses its embeddings. Call it before serving.
func (m *Module) UseKnowledge(k Knowledge) { m.svc.UseKnowledge(k) }

// UseRedactor sets the rules that hide sensitive data (spec 0066).
func (m *Module) UseRedactor(r Redactor) { m.svc.UseRedactor(r) }

// Why a classification for a rule could not be made (spec 0040): the reasons the history of
// the rule shows for its skipped step.
const (
	ClassifyNotConfigured = "ai_not_configured"
	ClassifyDisabled      = "ai_disabled"
	ClassifyBudget        = "ai_budget_reached"
	ClassifyProvider      = "ai_provider_error"
	ClassifyEmpty         = "ai_no_result"
)

// Classify chooses, for the rule, at most 3 of tags and a priority ("" or "none" = keep) for
// the conversation, with the company of ctx (a job's). reason is set, with a nil error, when
// the AI is not available or did not answer; other errors may be retried.
func (m *Module) Classify(ctx context.Context, conversation, rule uuid.UUID, key string, tags []string) (chosen []string, priority, reason string, err error) {
	c, err := m.svc.Classify(ctx, conversation, rule, key, tags)
	var ve *domain.ValidationError
	var pe *domain.ProviderError
	switch {
	case errors.Is(err, domain.ErrNotConfigured):
		return nil, "", ClassifyNotConfigured, nil
	case errors.Is(err, domain.ErrDisabled):
		return nil, "", ClassifyDisabled, nil
	case errors.Is(err, domain.ErrBudgetReached):
		return nil, "", ClassifyBudget, nil
	case errors.As(err, &pe):
		return nil, "", ClassifyProvider, nil
	case errors.As(err, &ve), errors.Is(err, domain.ErrNotFound):
		return nil, "", ClassifyEmpty, nil
	case err != nil:
		return nil, "", "", err
	}
	if len(c.Tags) == 0 && (c.Priority == "" || c.Priority == "none") {
		return nil, "", ClassifyEmpty, nil
	}
	return c.Tags, c.Priority, "", nil
}

// FillContact implements app.Profiles (spec 0064): only an empty field is filled, through
// the path of the web widget form, which skips a value another contact holds.
func (a profilesAdapter) FillContact(ctx context.Context, id uuid.UUID, field, value string) (bool, error) {
	c, err := a.contacts.Get(ctx, id)
	if errors.Is(err, contacts.ErrNotFound) {
		return false, nil
	}
	if err != nil || c.IsDeleted() || c.IsBlocked() {
		return false, err
	}
	var name, email, phone string
	switch {
	case field == "name" && empty(c.Name):
		name = value
	case field == "email" && empty(c.Email):
		email = value
	case field == "phone" && empty(c.Phone):
		phone = value
	default:
		return false, nil
	}
	after, err := a.contacts.SetChannelFieldsFrom(ctx, id, contacts.ChannelFields{Name: name, Email: email, Phone: phone, Source: contacts.SourceAI})
	var ve *contacts.ValidationError
	if errors.As(err, &ve) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return after.Version != c.Version, nil
}

func empty(s *string) bool { return s == nil || strings.TrimSpace(*s) == "" }

// Act implements app.Attended (spec 0064).
func (a attendedAdapter) Act(ctx context.Context, name string, id uuid.UUID, fromSeq int64, ok []domain.Permitted, refused []domain.ActionRequest) error {
	ctx, err := a.as(ctx, name)
	if err != nil {
		return err
	}
	steps := make([]conversations.MacroStep, 0, len(ok))
	for _, p := range ok {
		switch p.Kind {
		case domain.ActionLabel:
			steps = append(steps, conversations.MacroStep{Kind: conversations.StepAddTags, Tags: []string{p.Label}})
		case domain.ActionPriority:
			steps = append(steps, conversations.MacroStep{Kind: conversations.StepSetPriority, Priority: p.Priority})
		case domain.ActionAttribute:
			steps = append(steps, conversations.MacroStep{
				Kind: conversations.StepSetAttributes, Attributes: customattrs.Request{Set: map[string]json.RawMessage{p.Field: p.Value}},
			})
		}
	}
	rs := make([]conversations.AssistantRefusal, len(refused))
	for i, r := range refused {
		rs[i] = conversations.AssistantRefusal{Kind: r.Kind, Name: r.Name()}
	}
	_, err = a.m.AssistantActions(ctx, id, fromSeq, steps, rs)
	if errors.Is(err, conversations.ErrNotAttended) || errors.Is(err, conversations.ErrNotFound) {
		return app.ErrNotAttended
	}
	return err
}

// HandoffTo implements app.Attended (spec 0064).
func (a attendedAdapter) HandoffTo(ctx context.Context, name string, id uuid.UUID, reason, message, note string, team uuid.UUID, clientID string) error {
	ctx, err := a.as(ctx, name)
	if err != nil {
		return err
	}
	err = a.m.AssistantHandoffTo(ctx, id, reason, message, note, team, clientID)
	if errors.Is(err, conversations.ErrNotAttended) || errors.Is(err, conversations.ErrNotFound) {
		return nil
	}
	return err
}

// Resolve implements app.Attended (spec 0064).
func (a attendedAdapter) Resolve(ctx context.Context, name string, id uuid.UUID, fromSeq, seq int64, message, clientID string) error {
	ctx, err := a.as(ctx, name)
	if err != nil {
		return err
	}
	err = a.m.AssistantResolve(ctx, id, fromSeq, seq, message, clientID)
	switch {
	case errors.Is(err, conversations.ErrNotAttended), errors.Is(err, conversations.ErrNotFound):
		return app.ErrNotAttended
	case errors.Is(err, conversations.ErrReplyWindowClosed):
		return app.ErrWindowClosed
	}
	return err
}

// Ask implements app.Attended (spec 0064 §4.3): the question for the customer's yes.
func (a attendedAdapter) Ask(ctx context.Context, name string, id uuid.UUID, fromSeq, seq int64, text string, choices []string, clientID string) error {
	ctx, err := a.as(ctx, name)
	if err != nil {
		return err
	}
	err = a.m.AssistantAsk(ctx, id, fromSeq, seq, text, choices, domain.ConfirmFallback, clientID)
	switch {
	case errors.Is(err, conversations.ErrNotAttended), errors.Is(err, conversations.ErrNotFound):
		return app.ErrNotAttended
	case errors.Is(err, conversations.ErrReplyWindowClosed):
		return app.ErrWindowClosed
	}
	return err
}

// Record implements app.Attended: what came of the external actions, on the timeline.
func (a attendedAdapter) Record(ctx context.Context, name string, id uuid.UUID, records []app.ActionRecord) error {
	ctx, err := a.as(ctx, name)
	if err != nil {
		return err
	}
	out := make([]conversations.AssistantOutcome, len(records))
	for i, r := range records {
		out[i] = conversations.AssistantOutcome{Name: r.Name, Outcome: r.Outcome}
	}
	err = a.m.AssistantRecord(ctx, id, out)
	if errors.Is(err, conversations.ErrNotAttended) || errors.Is(err, conversations.ErrNotFound) {
		return app.ErrNotAttended
	}
	return err
}

// RedactFunc is what the history review of spec 0066 §4.6 passes to hide a batch.
type RedactFunc = app.RedactFunc

// ReviewPage is what one batch of the history review read and changed.
type ReviewPage = app.ReviewPage

// ReviewReadings hides what the rules find in the text read from the next limit files after
// after, in the transaction of ctx (spec 0066 §4.6).
func (m *Module) ReviewReadings(ctx context.Context, tenant uuid.UUID, after *uuid.UUID, limit int, redact RedactFunc) (ReviewPage, error) {
	return m.svc.ReviewReadings(ctx, tenant, after, limit, redact)
}
