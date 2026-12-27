// Package flows is the public API of the flows module (spec 0063): a canvas of blocks that a
// rule starts in a conversation, which asks the customer, waits for answers and hands over to
// people, the AI assistant or nobody. Other modules import only this package.
package flows

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/modules/automations"
	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	fhttp "github.com/Olmedo1996/omni/internal/modules/flows/adapters/http"
	fjobs "github.com/Olmedo1996/omni/internal/modules/flows/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/flows/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/flows/app"
	"github.com/Olmedo1996/omni/internal/modules/flows/domain"
	"github.com/Olmedo1996/omni/internal/modules/replies"
	"github.com/Olmedo1996/omni/internal/modules/teams"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter = fjobs.Inserter

// Deps are what the module needs.
type Deps struct {
	Pool          *pgxpool.Pool
	Logger        *slog.Logger
	Conversations *conversations.Module
	Contacts      *contacts.Module
	Automations   *automations.Module
	Teams         *teams.Module
	Tenancy       *tenancy.Module
	// Jobs queues the advances of runs; nil where none are queued.
	Jobs  Inserter
	Clock clock.Clock
}

// Module wires the use cases and adapters of flows.
type Module struct {
	svc    *app.Service
	logger *slog.Logger
}

// New wires the module.
func New(d Deps) *Module {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	ad := app.Deps{
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{}, Texts: textsAdapter{},
		Enqueuer: fjobs.Enqueuer{Jobs: d.Jobs}, Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger,
	}
	if d.Conversations != nil {
		ad.Conversations = conversationsAdapter{d.Conversations}
	}
	if d.Contacts != nil {
		ad.Contacts = contactsAdapter{d.Contacts}
	}
	if d.Automations != nil {
		ad.Conditions = conditionsAdapter{d.Automations}
	}
	if d.Teams != nil && d.Tenancy != nil {
		ad.References = referencesAdapter{teams: d.Teams, tenancy: d.Tenancy}
	}
	return &Module{logger: d.Logger, svc: app.NewService(ad)}
}

// Mount registers the routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		fhttp.HandlerWithOptions(fhttp.NewStrictHandlerWithOptions(
			fhttp.NewServer(m.svc), nil, fhttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), fhttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// AddWorkers registers the jobs: the advance of a run, the sweep and the purge.
func (m *Module) AddWorkers(ws *jobs.Workers) { fjobs.AddWorkers(ws, m.svc) }

// PeriodicJobs are the module's scheduled jobs: the sweep every minute and the daily purge.
func PeriodicJobs() []*river.PeriodicJob { return fjobs.PeriodicJobs() }

// Directory says which flows a start_flow action may name; pass it to the automations
// module's UseFlows.
func (m *Module) Directory() automations.FlowDirectory { return m.svc }

// Attention is what the conversations module calls (conversations.Flows); pass it to its
// UseFlows.
func (m *Module) Attention() conversations.Flows { return m.svc }

// Advance moves a run now (tests; the job does it otherwise).
func (m *Module) Advance(ctx context.Context, tenant, run uuid.UUID) error {
	return m.svc.Advance(ctx, tenant, run)
}

// Sweep queues the runs whose time came now (tests; the periodic job does it otherwise).
func (m *Module) Sweep(ctx context.Context) (int, error) { return m.svc.Sweep(ctx) }

// Purge deletes the old ended runs now (tests; the periodic job does it otherwise).
func (m *Module) Purge(ctx context.Context) (int64, error) { return m.svc.Purge(ctx) }

// Run is the state of a run, for tests.
type Run = domain.Run

// RunOf reads a run in the transaction of ctx (tests).
func (m *Module) RunOf(ctx context.Context, id uuid.UUID) (Run, error) {
	return postgres.Repo{}.LockRun(ctx, id)
}

// The states of a run.
const (
	RunActive    = domain.RunActive
	RunCompleted = domain.RunCompleted
	RunHandedOff = domain.RunHandedOff
	RunStopped   = domain.RunStopped
	RunFailed    = domain.RunFailed
)

// authAdapter checks automations.manage (spec 0063 §3).
type authAdapter struct{}

var _ app.Authorizer = authAdapter{}

func (authAdapter) Manage(ctx context.Context) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, tenancy.PermAutomationsManage)
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID}, nil
}

// referencesAdapter checks teams and people with their modules.
type referencesAdapter struct {
	teams   *teams.Module
	tenancy *tenancy.Module
}

func (a referencesAdapter) Missing(ctx context.Context, ts, users []uuid.UUID) (bool, error) {
	for _, id := range ts {
		ok, err := a.teams.Exists(ctx, id)
		if err != nil || !ok {
			return !ok, err
		}
	}
	if len(users) == 0 {
		return false, nil
	}
	roles, err := a.tenancy.RolesByUsersTx(ctx, users)
	if err != nil {
		return false, err
	}
	for _, id := range users {
		if _, ok := roles[id]; !ok {
			return true, nil
		}
	}
	return false, nil
}

// textsAdapter fills the variables of canned replies.
type textsAdapter struct{}

func (textsAdapter) Render(text string, c app.Contact, number int64) string {
	n := ""
	if number > 0 {
		n = strconv.FormatInt(number, 10)
	}
	return replies.RenderVariables(text, c.Name, c.Email, c.Phone, "", "", n)
}

// conditionsAdapter evaluates the conditions of rules with the automations module.
type conditionsAdapter struct{ m *automations.Module }

func (conditionsAdapter) Valid(raw json.RawMessage) bool { return automations.ValidFlowConditions(raw) }

func (a conditionsAdapter) Matches(ctx context.Context, conversation uuid.UUID, raw json.RawMessage) (bool, error) {
	return a.m.FlowMatches(ctx, conversation, raw)
}

// contactsAdapter reads and fills the contact with the contacts module.
type contactsAdapter struct{ m *contacts.Module }

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (a contactsAdapter) Get(ctx context.Context, id uuid.UUID) (app.Contact, error) {
	c, err := a.m.Get(ctx, id)
	if err != nil {
		return app.Contact{}, err
	}
	return app.Contact{Name: str(c.Name), Email: str(c.Email), Phone: str(c.Phone)}, nil
}

func (a contactsAdapter) SaveField(ctx context.Context, id uuid.UUID, field, value string) error {
	var name, email, phone string
	switch field {
	case domain.SaveContactName:
		name = value
	case domain.SaveContactEmail:
		email = value
	case domain.SaveContactPhone:
		phone = value
	default:
		return nil
	}
	_, err := a.m.SetChannelFields(ctx, id, name, email, phone)
	return err
}

// conversationsAdapter acts on the conversation as the flow, with the automation actor
// named after the flow (spec 0063 §3).
type conversationsAdapter struct{ m *conversations.Module }

func (conversationsAdapter) as(ctx context.Context, name string) (context.Context, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ctx, ptenancy.ErrNoTenant
	}
	return conversations.WithAutomation(ctx, conversations.Automation{TenantID: t, RuleName: name}), nil
}

func (a conversationsAdapter) State(ctx context.Context, conversation, run uuid.UUID, afterSeq int64) (app.State, error) {
	st, err := a.m.FlowState(ctx, conversation, run, afterSeq)
	if err != nil {
		return app.State{}, err
	}
	out := app.State{Attended: st.Attended, ContactID: st.ContactID, Number: st.Number, LastIncomingSeq: st.LastIncomingSeq}
	for _, m := range st.Incoming {
		out.Incoming = append(out.Incoming, app.Incoming{Seq: m.Seq, Body: m.Body, ChosenKey: m.ChosenKey})
	}
	return out, nil
}

func (a conversationsAdapter) Steps(ctx context.Context, name string, conversation, run uuid.UUID, steps []app.Step) ([]string, error) {
	ctx, err := a.as(ctx, name)
	if err != nil {
		return nil, err
	}
	in := make([]conversations.MacroStep, len(steps))
	for i, s := range steps {
		in[i] = conversations.MacroStep{Kind: s.Kind, Body: s.Body, ClientMessageID: s.ClientMessageID, Tags: s.Tags,
			Priority: s.Priority, Team: s.Team, User: s.User}
		if len(s.Options) > 0 {
			o := &conversations.OptionsInput{ListButton: s.ListButton, Items: make([]conversations.OptionInput, len(s.Options))}
			for j, it := range s.Options {
				o.Items[j] = conversations.OptionInput{Title: it.Title, Description: it.Description}
			}
			in[i].Options = o
		}
	}
	res, err := a.m.FlowSteps(ctx, conversation, run, in)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(res))
	for i, r := range res {
		out[i] = r.Problem
	}
	return out, nil
}

func (a conversationsAdapter) SaveAttribute(ctx context.Context, name string, conversation, run uuid.UUID, key string, value json.RawMessage) error {
	ctx, err := a.as(ctx, name)
	if err != nil {
		return err
	}
	return a.m.FlowSave(ctx, conversation, run, key, value)
}

func (a conversationsAdapter) End(ctx context.Context, name string, conversation, run uuid.UUID, reason string, resolve bool) error {
	ctx, err := a.as(ctx, name)
	if err != nil {
		return err
	}
	return a.m.FlowEnd(ctx, conversation, run, reason, resolve)
}

func (a conversationsAdapter) Handoff(ctx context.Context, name string, conversation, run uuid.UUID, h app.Handoff) error {
	ctx, err := a.as(ctx, name)
	if err != nil {
		return err
	}
	return a.m.FlowHandoff(ctx, conversation, run, conversations.FlowHandoffInput{Message: h.Message, MessageID: h.MessageID,
		Note: h.Note, NoteID: h.NoteID, Team: h.Team})
}

func (a conversationsAdapter) ToAssistant(ctx context.Context, name string, conversation, run uuid.UUID) (bool, error) {
	ctx, err := a.as(ctx, name)
	if err != nil {
		return false, err
	}
	return a.m.FlowToAssistant(ctx, conversation, run)
}

func (conversationsAdapter) Lost(err error) bool {
	return errors.Is(err, conversations.ErrFlowNotAttended)
}
