// Package automations is the public API of the automation rules module (spec 0031): when an
// event happens to a conversation and the conditions of a rule hold, the rule acts on it.
// It also keeps the business hours and automatic replies of each inbox. Other modules
// import only this package.
package automations

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	autohttp "github.com/Olmedo1996/omni/internal/modules/automations/adapters/http"
	ajobs "github.com/Olmedo1996/omni/internal/modules/automations/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/automations/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/automations/app"
	"github.com/Olmedo1996/omni/internal/modules/automations/domain"
	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/deals"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/modules/teams"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter interface {
	InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Deps are what the module needs. Jobs is nil in a process that only runs the purge.
type Deps struct {
	Pool          *pgxpool.Pool
	Logger        *slog.Logger
	Jobs          Inserter
	Tenancy       *tenancy.Module
	Identity      *identity.Module
	Teams         *teams.Module
	Contacts      *contacts.Module
	Inboxes       *inboxes.Module
	Integrations  *integrations.Module
	Conversations *conversations.Module
	Clock         clock.Clock
}

// SLA is the SLA module (spec 0034), which imports this one: set late with UseSLA.
type SLA interface {
	// ApplyByRule applies a policy as a rule, in the transaction of ctx; problem says why it
	// could not.
	ApplyByRule(ctx context.Context, conversation, policy, rule uuid.UUID, ruleName string) (applied bool, problem string, err error)
	// PolicyExists reports whether the policy exists in the company and is not archived.
	PolicyExists(ctx context.Context, policy uuid.UUID) (bool, error)
}

// Classifier is the AI module (spec 0040), which may be wired after this one: set with
// UseClassifier. It chooses at most 3 of tags and a priority for the conversation, with the
// company of ctx and outside any transaction; reason is a skip reason (ai_not_configured,
// ai_disabled, ai_budget_reached, ai_provider_error, ai_no_result) with a nil error.
type Classifier interface {
	Classify(ctx context.Context, conversation, rule uuid.UUID, key string, tags []string) (chosen []string, priority, reason string, err error)
}

// Module wires the use cases and adapters of automation.
type Module struct {
	svc    *app.Service
	logger *slog.Logger
	sla    *slaHolder
	flows  *flowsHolder
}

// slaHolder carries the SLA module once it exists.
type slaHolder struct{ s SLA }

// FlowDirectory says whether a flow can start (spec 0063): it exists in the company of ctx,
// is published and not archived. It runs in the transaction of ctx.
type FlowDirectory interface {
	PublishedFlow(ctx context.Context, id uuid.UUID) (bool, error)
}

// flowsHolder carries the flows module once it exists.
type flowsHolder struct{ f FlowDirectory }

// UseFlows connects the flows module, which the start_flow action names (spec 0063).
func (m *Module) UseFlows(f FlowDirectory) { m.flows.f = f }

// New wires the module.
func New(d Deps) *Module {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	holder := &slaHolder{}
	fh := &flowsHolder{}
	return &Module{logger: d.Logger, sla: holder, flows: fh, svc: app.NewService(app.Deps{
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{},
		Tenants:       tenantsAdapter{d.Tenancy},
		References:    referencesAdapter{inboxes: d.Inboxes, teams: d.Teams, tenancy: d.Tenancy, sla: holder, flows: fh},
		Directory:     directoryAdapter{contacts: d.Contacts, inboxes: d.Inboxes, integrations: d.Integrations, identity: d.Identity},
		Conversations: conversationsAdapter{d.Conversations},
		Texts:         textsAdapter{},
		Enqueuer:      ajobs.Enqueuer{Jobs: d.Jobs},
		Clock:         d.Clock, IDs: id.Random{}, Logger: d.Logger,
	})}
}

// Mount registers the automation HTTP routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(autohttp.BodyLimit)
		autohttp.HandlerWithOptions(autohttp.NewStrictHandlerWithOptions(
			autohttp.NewServer(m.svc), nil, autohttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), autohttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// Automator is what the conversations module tells about the changes rules react to
// (conversations.UseAutomator).
func (m *Module) Automator() conversations.Automator { return automator{m.svc} }

// Deals is what the sales pipeline tells about its deals (deals.UseAutomator, spec 0077).
func (m *Module) Deals() deals.Automator { return dealAutomator{m.svc} }

// UseSLA connects the SLA module (spec 0034): the apply_sla action and its policy checks.
func (m *Module) UseSLA(s SLA) {
	m.sla.s = s
	m.svc.UseSLA(s)
}

// UseClassifier connects the AI module (spec 0040): the ai_classify action.
func (m *Module) UseClassifier(c Classifier) { m.svc.UseClassifier(c) }

// WorkingTime returns how to count the seconds of a span that fall in the business hours of
// the inbox (spec 0033), in the transaction of ctx. Reports use it.
func (m *Module) WorkingTime(ctx context.Context, inbox uuid.UUID) (func(from, to time.Time) float64, error) {
	return m.svc.WorkingTime(ctx, inbox)
}

// BusinessDay is the business hours of one day of the week.
type BusinessDay = domain.Day

// InboxHours returns the business hours of the inbox, seven days Sunday first (none is always
// open), and their time zone, in the transaction of ctx (spec 0069).
func (m *Module) InboxHours(ctx context.Context, inbox uuid.UUID) ([]BusinessDay, *time.Location, error) {
	return m.svc.InboxHours(ctx, inbox)
}

// BusinessClock returns the clock of the inbox's business hours, in the transaction of ctx
// (spec 0034).
func (m *Module) BusinessClock(ctx context.Context, inbox uuid.UUID) (func(from time.Time, seconds float64) (time.Time, bool), func(from, to time.Time) float64, error) {
	return m.svc.BusinessClock(ctx, inbox)
}

// AddWorkers registers the evaluation of events and the daily purge of the history.
func (m *Module) AddWorkers(ws *jobs.Workers) { ajobs.AddWorkers(ws, m.svc) }

// PeriodicJobs are the module's scheduled jobs: the daily retention of the history and the
// waits of rules (spec 0052).
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{ajobs.PurgePeriodicJob(), ajobs.WaitsPeriodicJob(), ajobs.AutoResolvePeriodicJob()}
}

// ValidFlowConditions reports whether raw is a group of conditions a Condition block of a
// flow may use (spec 0063): the ones of rules that do not read the message of an event.
func ValidFlowConditions(raw json.RawMessage) bool {
	var g domain.Group
	if err := json.Unmarshal(raw, &g); err != nil {
		return false
	}
	_, err := domain.NormalizeFlowGroup(g)
	return err == nil
}

// FlowMatches evaluates the group of a Condition block of a flow on the conversation, in
// the transaction of ctx (a job of its company).
func (m *Module) FlowMatches(ctx context.Context, conversation uuid.UUID, raw json.RawMessage) (bool, error) {
	var g domain.Group
	if err := json.Unmarshal(raw, &g); err != nil {
		return false, err
	}
	g, err := domain.NormalizeFlowGroup(g)
	if err != nil {
		return false, err
	}
	return m.svc.FlowMatches(ctx, conversation, g)
}
