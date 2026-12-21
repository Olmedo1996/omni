// Package sla is the public API of the SLA module (spec 0034): policies with first response,
// next response and resolution targets, applying one to a conversation by hand or by a rule,
// the check job that finds missed targets, and the SLA report. Other modules import only this
// package.
package sla

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/sla/adapters/http"
	sjobs "github.com/Olmedo1996/omni/internal/modules/sla/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/sla/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/sla/app"
	"github.com/Olmedo1996/omni/internal/modules/sla/domain"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// BusinessHours gives the clock of an inbox's business hours (the automations module).
type BusinessHours = app.BusinessHours

// Deps are what the module needs.
type Deps struct {
	Pool   *pgxpool.Pool
	Logger *slog.Logger
	// Hours is nil when no policy should count business hours (tests): the whole day counts.
	Hours BusinessHours
	// Conversations writes the SLA lines of a conversation's history; nil in tests of
	// policies only.
	Conversations *conversations.Module
	Clock         clock.Clock
}

// Module wires the use cases and adapters of SLA.
type Module struct {
	svc    *app.Service
	logger *slog.Logger
}

// New wires the module.
func New(d Deps) *Module {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	var tl app.Timeline
	if d.Conversations != nil {
		tl = timeline{d.Conversations}
	}
	return &Module{logger: d.Logger, svc: app.NewService(app.Deps{
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{}, Hours: d.Hours,
		Timeline: tl, Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger,
	})}
}

// Mount registers the SLA HTTP routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		http.HandlerWithOptions(http.NewStrictHandlerWithOptions(
			http.NewServer(m.svc), nil, http.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), http.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// AddWorkers registers the check.
func (m *Module) AddWorkers(ws *jobs.Workers) { sjobs.AddWorkers(ws, m.svc, m.logger) }

// PeriodicJobs are the module's scheduled jobs: the check every 15 s.
func PeriodicJobs() []*river.PeriodicJob { return []*river.PeriodicJob{sjobs.CheckPeriodicJob()} }

// Check evaluates now the cycles that changed or whose deadline came (tests and the job).
func (m *Module) Check(ctx context.Context) (int, error) { return m.svc.Check(ctx) }

// ApplyByRule is the apply_sla action of an automation rule (spec 0031), in the transaction
// of ctx. It reports whether it applied the policy, or why it could not.
func (m *Module) ApplyByRule(ctx context.Context, conversation, policy, rule uuid.UUID, ruleName string) (bool, string, error) {
	return m.svc.ApplyByRule(ctx, conversation, policy, rule, ruleName)
}

// PolicyExists reports whether a policy of the company of ctx exists and is not archived, in
// the transaction of ctx (to validate a rule's action).
func (m *Module) PolicyExists(ctx context.Context, policy uuid.UUID) (bool, error) {
	return m.svc.PolicyUsable(ctx, policy)
}

// Target is one target of the SLA a conversation runs: its status and, while it runs, its
// deadline. Status is "" when the policy has no such target or it has not started.
type Target struct {
	Status string
	DueAt  *time.Time
}

// Running is the SLA a conversation runs now (spec 0034 §9).
type Running struct {
	PolicyID                                uuid.UUID
	PolicyName                              string
	StartedAt                               time.Time
	FirstResponse, NextResponse, Resolution Target
}

// Current returns the running SLA of each conversation that has one, in the transaction of
// ctx (the conversations module shows it in the list and the conversation).
func (m *Module) Current(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Running, error) {
	cur, err := m.svc.Current(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]Running, len(cur))
	t := func(x domain.Target) Target { return Target{Status: string(x.Status), DueAt: x.DueAt} }
	for k, a := range cur {
		out[k] = Running{PolicyID: a.PolicyID, PolicyName: a.PolicyName, StartedAt: a.StartedAt,
			FirstResponse: t(a.FirstResponse), NextResponse: t(a.NextResponse), Resolution: t(a.Resolution)}
	}
	return out, nil
}

// timeline adapts the conversations module.
type timeline struct{ c *conversations.Module }

func (t timeline) SLAEvent(ctx context.Context, e app.TimelineEvent) error {
	return t.c.SLAEvent(ctx, conversations.SLALine{Conversation: e.Conversation, Kind: e.Kind, Policy: e.Policy,
		Reason: e.Reason, UserID: e.UserID, RuleID: e.RuleID, RuleName: e.RuleName, At: e.At})
}

func (t timeline) CanSee(ctx context.Context, conversation uuid.UUID) (bool, error) {
	return t.c.CanSee(ctx, conversation)
}

// authAdapter checks the permissions of spec 0034 §3.
type authAdapter struct{}

var _ app.Authorizer = authAdapter{}

func (authAdapter) actor(ctx context.Context, p tenancy.Permission) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, p) // returns an *httpx.Error as is
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID}, nil
}

func (a authAdapter) Manage(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermSLAManage)
}
func (a authAdapter) Apply(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermSLAApply)
}
func (a authAdapter) Member(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermTenantRead)
}
func (a authAdapter) Reports(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermReportsRead)
}

// Reader is the port the conversations module reads the running SLA through (bootstrap
// passes it to conversations.UseSLA).
func (m *Module) Reader() conversations.SLAReader { return reader{m} }

type reader struct{ m *Module }

func (r reader) AtRisk(ctx context.Context) ([]uuid.UUID, error) { return r.m.svc.AtRisk(ctx) }

func (r reader) Breached(ctx context.Context) ([]uuid.UUID, error) { return r.m.svc.Breached(ctx) }

func (r reader) Running(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]conversations.SLASummary, error) {
	cur, err := r.m.Current(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]conversations.SLASummary, len(cur))
	t := func(x Target) conversations.SLATarget {
		return conversations.SLATarget{Status: x.Status, DueAt: x.DueAt}
	}
	for k, a := range cur {
		out[k] = conversations.SLASummary{PolicyID: a.PolicyID, PolicyName: a.PolicyName, StartedAt: a.StartedAt,
			FirstResponse: t(a.FirstResponse), NextResponse: t(a.NextResponse), Resolution: t(a.Resolution)}
	}
	return out, nil
}
