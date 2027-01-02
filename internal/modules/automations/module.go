package automations

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/automations/app"
	"github.com/Olmedo1996/omni/internal/modules/automations/domain"
	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/deals"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/modules/replies"
	"github.com/Olmedo1996/omni/internal/modules/teams"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// authAdapter lets only roles with automations.manage (admins) manage automation.
type authAdapter struct{}

var _ app.Authorizer = authAdapter{}

func (authAdapter) Authorize(ctx context.Context) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, tenancy.PermAutomationsManage) // returns an *httpx.Error as is
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID}, nil
}

// tenantsAdapter is the app.Tenants port over the tenancy module.
type tenantsAdapter struct{ m *tenancy.Module }

var _ app.Tenants = tenantsAdapter{}

func (a tenantsAdapter) LockTenantTx(ctx context.Context) error { return a.m.LockTenantTx(ctx) }

func (a tenantsAdapter) TimeZone(ctx context.Context) (string, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return "", ptenancy.ErrNoTenant
	}
	return a.m.TenantTimeZoneTx(ctx, t)
}

// referencesAdapter checks the inboxes, people and teams a rule names.
type referencesAdapter struct {
	inboxes *inboxes.Module
	teams   *teams.Module
	tenancy *tenancy.Module
	sla     *slaHolder
	flows   *flowsHolder
}

var _ app.References = referencesAdapter{}

func (a referencesAdapter) Missing(ctx context.Context, r domain.References) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for _, id := range r.Inboxes {
		in, err := a.inboxes.Get(ctx, id)
		switch {
		case errors.Is(err, inboxes.ErrNotFound):
			out[id] = true
		case err != nil:
			return nil, err
		case in.Archived():
			out[id] = true
		}
	}
	for _, id := range r.Teams {
		ok, err := a.teams.Exists(ctx, id)
		if err != nil {
			return nil, err
		}
		if !ok {
			out[id] = true
		}
	}
	for _, id := range r.Policies {
		ok := false
		if a.sla != nil && a.sla.s != nil {
			var err error
			if ok, err = a.sla.s.PolicyExists(ctx, id); err != nil {
				return nil, err
			}
		}
		if !ok {
			out[id] = true
		}
	}
	for _, id := range r.Flows {
		ok := false
		if a.flows != nil && a.flows.f != nil {
			var err error
			if ok, err = a.flows.f.PublishedFlow(ctx, id); err != nil {
				return nil, err
			}
		}
		if !ok {
			out[id] = true
		}
	}
	if len(r.Users) > 0 {
		roles, err := a.tenancy.RolesByUsersTx(ctx, r.Users)
		if err != nil {
			return nil, err
		}
		for _, id := range r.Users {
			if _, ok := roles[id]; !ok {
				out[id] = true
			}
		}
	}
	return out, nil
}

// directoryAdapter reads names and channels from the other modules.
type directoryAdapter struct {
	contacts     *contacts.Module
	inboxes      *inboxes.Module
	integrations *integrations.Module
	identity     *identity.Module
}

var _ app.Directory = directoryAdapter{}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (a directoryAdapter) Contact(ctx context.Context, id uuid.UUID) (string, string, string, error) {
	c, err := a.contacts.Get(ctx, id)
	if errors.Is(err, contacts.ErrNotFound) {
		return "", "", "", nil
	}
	if err != nil {
		return "", "", "", err
	}
	if c.ErasedAt != nil {
		return "", "", "", nil
	}
	return deref(c.Name), deref(c.Email), deref(c.Phone), nil
}

func (a directoryAdapter) InboxName(ctx context.Context, id uuid.UUID) (string, error) {
	in, err := a.inboxes.Get(ctx, id)
	if err != nil {
		return "", err
	}
	return in.Name, nil
}

func (a directoryAdapter) InboxChannel(ctx context.Context, id uuid.UUID) (string, error) {
	in, err := a.inboxes.Get(ctx, id)
	if err != nil {
		return "", err
	}
	c, err := a.integrations.Get(ctx, in.ConnectionID)
	if err != nil {
		return "", err
	}
	return c.Provider, nil
}

func (a directoryAdapter) UserName(ctx context.Context, id uuid.UUID) (string, error) {
	us, err := a.identity.UsersByIDsTx(ctx, []uuid.UUID{id})
	if err != nil {
		return "", err
	}
	return us[id].DisplayName, nil
}

// conversationsAdapter reads conversations and runs the steps of a rule with the
// conversations module.
type conversationsAdapter struct{ m *conversations.Module }

var _ app.Conversations = conversationsAdapter{}

func notFound(err error) error {
	if errors.Is(err, conversations.ErrNotFound) {
		return domain.ErrNotFound
	}
	return err
}

func (a conversationsAdapter) Facts(ctx context.Context, id uuid.UUID, message *uuid.UUID) (app.ConversationFacts, error) {
	f, err := a.m.FactsOf(ctx, id, message)
	if err != nil {
		return app.ConversationFacts{}, notFound(err)
	}
	c := f.Conversation
	return app.ConversationFacts{
		ID: c.ID, InboxID: c.InboxID, ContactID: c.ContactID, Number: c.Number,
		Status: string(c.Status), Priority: string(c.Priority), Tags: f.Tags,
		AssigneeID: c.AssigneeID, TeamID: c.TeamID, FirstReplyAt: c.FirstReplyAt,
		HasMessage: f.MessageBody != "" || f.MessageHasFiles, MessageText: f.MessageBody, MessageHasFiles: f.MessageHasFiles,
		ChosenOption:    f.ChosenOption,
		FirstForContact: f.FirstForContact, LastTeamMessageAt: f.LastTeamMessageAt,
		Tone: toneFact(c.Tone), ToneUrgent: c.ToneUrgent,
	}, nil
}

// toneFact is the tone a condition tests: "" before any reading (stored as "none").
func toneFact(tone string) string {
	if tone == "none" {
		return ""
	}
	return tone
}

func (a conversationsAdapter) Episodes(ctx context.Context, id uuid.UUID) (domain.Episodes, error) {
	e, err := a.m.WaitEpisodesOf(ctx, id)
	if err != nil {
		return domain.Episodes{}, notFound(err)
	}
	return domain.Episodes{NoTeamReply: e.NoTeamReply, NoCustomerReply: e.NoCustomerReply, Resolved: e.Resolved}, nil
}

func (a conversationsAdapter) RecentIDs(ctx context.Context, limit int) ([]uuid.UUID, error) {
	return a.m.RecentIDs(ctx, limit)
}

func (a conversationsAdapter) CompanyTags(ctx context.Context, limit int) ([]string, error) {
	return a.m.CompanyTags(ctx, limit)
}

func (a conversationsAdapter) Lock(ctx context.Context, id uuid.UUID) error {
	return notFound(a.m.LockForAutomation(ctx, id))
}

func (a conversationsAdapter) run(ctx context.Context, r app.Run) (context.Context, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ctx, ptenancy.ErrNoTenant
	}
	return conversations.WithAutomation(ctx, conversations.Automation{TenantID: tenant, RuleID: r.RuleID, RuleName: r.RuleName, Depth: r.Depth}), nil
}

func (a conversationsAdapter) AutoResolveDue(ctx context.Context, r app.Run, inbox uuid.UUID, before time.Time, waiting bool, limit int) ([]uuid.UUID, error) {
	ctx, err := a.run(ctx, r)
	if err != nil {
		return nil, err
	}
	return a.m.AutoResolveDue(ctx, inbox, before, waiting, limit)
}

func (a conversationsAdapter) AutoResolve(ctx context.Context, r app.Run, id uuid.UUID, before time.Time, waiting bool, message string) (bool, error) {
	ctx, err := a.run(ctx, r)
	if err != nil {
		return false, err
	}
	done, err := a.m.AutoResolve(ctx, id, before, waiting, message)
	return done, notFound(err)
}

func (a conversationsAdapter) Apply(ctx context.Context, r app.Run, id uuid.UUID, steps []app.Step) ([]app.StepResult, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, ptenancy.ErrNoTenant
	}
	ctx = conversations.WithAutomation(ctx, conversations.Automation{TenantID: tenant, RuleID: r.RuleID, RuleName: r.RuleName, Depth: r.Depth})
	in := make([]conversations.MacroStep, len(steps))
	for i, s := range steps {
		in[i] = conversations.MacroStep{
			Kind: s.Kind, Body: s.Body, ClientMessageID: s.ClientMessageID, Tags: s.Tags,
			Priority: s.Priority, Team: s.Team, User: s.User, Until: s.Until, Flow: s.Flow,
		}
		if o := s.Options; o != nil {
			in[i].Options = &conversations.OptionsInput{ListButton: o.ListButton, Items: make([]conversations.OptionInput, len(o.Items))}
			for j, it := range o.Items {
				in[i].Options.Items[j] = conversations.OptionInput{Title: it.Title, Description: it.Description}
			}
		}
	}
	res, err := a.m.ApplyAutomation(ctx, id, in)
	if err != nil {
		return nil, notFound(err)
	}
	out := make([]app.StepResult, len(res))
	for i, r := range res {
		out[i] = app.StepResult{Applied: r.Applied, Problem: r.Problem}
	}
	return out, nil
}

// textsAdapter renders the variables of the texts with those of canned replies.
type textsAdapter struct{}

var _ app.Texts = textsAdapter{}

func (textsAdapter) CheckVariables(text string) string  { return replies.CheckVariables(text) }
func (textsAdapter) UsedVariables(text string) []string { return replies.UsedVariables(text) }
func (textsAdapter) Render(text string, v app.Values) string {
	return replies.RenderVariables(text, v.ContactName, v.ContactEmail, v.ContactPhone, v.AgentName, v.InboxName, v.Number)
}

// automator turns the changes of the conversations module into triggers.
type automator struct{ svc *app.Service }

// dealAutomator tells the rules about the stage changes of the deals (spec 0077).
type dealAutomator struct{ svc *app.Service }

var _ deals.Automator = dealAutomator{}

func (a dealAutomator) DealStageChanged(ctx context.Context, c deals.StageChange) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	stage := c.StageID
	return a.svc.Trigger(ctx, app.Trigger{TenantID: tenant, Event: domain.EventDealStageChanged, ConversationID: c.ConversationID,
		EventID: c.EventID, DealStageID: &stage})
}

var _ conversations.Automator = automator{}

func (a automator) Trigger(ctx context.Context, e conversations.AutomationEvent) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	return a.svc.Trigger(ctx, app.Trigger{
		TenantID: tenant, Event: domain.Event(e.Kind), ConversationID: e.ConversationID, EventID: e.EventID,
		MessageID: e.MessageID, OriginRule: e.OriginRule, Depth: e.Depth, SLATarget: e.SLATarget, CSATRating: e.CSATRating,
		SenderType: e.SenderType,
	})
}
