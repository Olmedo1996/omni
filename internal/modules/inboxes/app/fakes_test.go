package app_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/app"
	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/platform/id"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

var t0 = time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

type fixedClock struct{}

func (fixedClock) Now() time.Time { return t0 }

type txKey struct{}

// fakeTx runs fn directly and marks the context so fakes can tell if they run inside it.
type fakeTx struct{ opened int }

func (f *fakeTx) WithTenant(ctx context.Context, fn func(context.Context) error) error {
	f.opened++
	return fn(context.WithValue(ctx, txKey{}, true))
}

func inTx(ctx context.Context) bool { return ctx.Value(txKey{}) != nil }

// fakeAuth authorizes the actor it holds. The permission needed decides: a non admin
// fails PermManage with errForbidden.
type fakeAuth struct{ actor app.Actor }

var errForbidden = io.ErrClosedPipe // any distinct sentinel the fakes return as is

func (f *fakeAuth) Authorize(_ context.Context, p app.Perm) (app.Actor, error) {
	if p == app.PermManage && !f.actor.Admin {
		return app.Actor{}, errForbidden
	}
	return f.actor, nil
}

type fakeUsers struct{}

func (fakeUsers) UsersByIDsTx(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]app.User, error) {
	out := map[uuid.UUID]app.User{}
	for _, i := range ids {
		out[i] = app.User{DisplayName: "User " + i.String()[:4], Email: i.String()[:4] + "@example.com"}
	}
	return out, nil
}

// fakeTenants: members of the company are the ids in roles; the lock is recorded.
type fakeTenants struct {
	roles map[uuid.UUID]string
	log   *[]string
}

func (f *fakeTenants) LockTenantTx(context.Context) error {
	*f.log = append(*f.log, "lock_tenant")
	return nil
}

func (f *fakeTenants) RolesByUsersTx(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	for _, i := range ids {
		if r, ok := f.roles[i]; ok {
			out[i] = r
		}
	}
	return out, nil
}

// fakeRepo is an in-memory inboxes repository.
type fakeRepo struct {
	mu      sync.Mutex
	inboxes map[uuid.UUID]*domain.Inbox
	members map[uuid.UUID]map[uuid.UUID]time.Time
	// companyMembers are the people who may be added (the composite foreign key).
	companyMembers map[uuid.UUID]bool
	log            *[]string
	oauth          map[string]app.OAuthAttempt
}

func newRepo(log *[]string) *fakeRepo {
	return &fakeRepo{inboxes: map[uuid.UUID]*domain.Inbox{}, members: map[uuid.UUID]map[uuid.UUID]time.Time{}, companyMembers: map[uuid.UUID]bool{}, log: log}
}

func (r *fakeRepo) rec(s string) { *r.log = append(*r.log, s) }

func (r *fakeRepo) nameTaken(name string, except uuid.UUID) bool {
	for _, x := range r.inboxes {
		if x.ID != except && !x.Archived() && strings.EqualFold(x.Name, name) {
			return true
		}
	}
	return false
}

func (r *fakeRepo) Insert(_ context.Context, tenant uuid.UUID, n app.NewInbox) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rec("insert_inbox")
	if r.nameTaken(n.Name, uuid.Nil) {
		return domain.ErrNameTaken
	}
	r.inboxes[n.ID] = &domain.Inbox{ID: n.ID, TenantID: tenant, ConnectionID: n.ConnectionID, Settings: n.Settings, Version: 1, CreatedAt: n.Now}
	r.members[n.ID] = map[uuid.UUID]time.Time{}
	return nil
}

func (r *fakeRepo) get(tenant, id uuid.UUID) (domain.Inbox, error) {
	x, ok := r.inboxes[id]
	if !ok || x.TenantID != tenant {
		return domain.Inbox{}, domain.ErrNotFound
	}
	c := *x
	c.MemberCount = len(r.members[id])
	return c, nil
}

func (r *fakeRepo) Get(_ context.Context, tenant, id uuid.UUID) (domain.Inbox, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.get(tenant, id)
}

func (r *fakeRepo) GetForUpdate(_ context.Context, tenant, id uuid.UUID) (domain.Inbox, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rec("lock_inbox_update")
	return r.get(tenant, id)
}

func (r *fakeRepo) GetForAssignment(_ context.Context, tenant, id uuid.UUID) (domain.Inbox, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rec("lock_inbox_assignment")
	return r.get(tenant, id)
}

func (r *fakeRepo) GetForShare(_ context.Context, tenant, id uuid.UUID) (domain.Inbox, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rec("lock_inbox_share")
	return r.get(tenant, id)
}

func (r *fakeRepo) ByConnection(_ context.Context, tenant, conn uuid.UUID) (domain.Inbox, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, x := range r.inboxes {
		if x.TenantID == tenant && x.ConnectionID == conn {
			return r.get(tenant, x.ID)
		}
	}
	return domain.Inbox{}, domain.ErrNotFound
}

func (r *fakeRepo) list(tenant uuid.UUID, keep func(*domain.Inbox) bool) []domain.Inbox {
	var out []domain.Inbox
	for _, x := range r.inboxes {
		if x.TenantID == tenant && keep(x) {
			c, _ := r.get(tenant, x.ID)
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

func (r *fakeRepo) ListAll(_ context.Context, tenant uuid.UUID, includeArchived bool) ([]domain.Inbox, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.list(tenant, func(x *domain.Inbox) bool { return includeArchived || !x.Archived() }), nil
}

func (r *fakeRepo) ListForUser(_ context.Context, tenant, user uuid.UUID) ([]domain.Inbox, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.list(tenant, func(x *domain.Inbox) bool { _, ok := r.members[x.ID][user]; return ok && !x.Archived() }), nil
}

func (r *fakeRepo) Update(_ context.Context, tenant, id uuid.UUID, version int32, s domain.Settings, _ time.Time) (domain.Inbox, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	x, ok := r.inboxes[id]
	if !ok || x.TenantID != tenant || x.Version != version || x.Archived() {
		return domain.Inbox{}, false, nil
	}
	if r.nameTaken(s.Name, id) {
		return domain.Inbox{}, false, domain.ErrNameTaken
	}
	x.Settings, x.Version = s, x.Version+1
	c, _ := r.get(tenant, id)
	return c, true, nil
}

func (r *fakeRepo) Archive(_ context.Context, tenant, id uuid.UUID, now time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rec("archive_inbox")
	x, ok := r.inboxes[id]
	if !ok || x.TenantID != tenant || x.Archived() {
		return false, nil
	}
	x.ArchivedAt = &now
	return true, nil
}

func (r *fakeRepo) CountActive(_ context.Context, tenant uuid.UUID) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rec("count_inboxes")
	return len(r.list(tenant, func(x *domain.Inbox) bool { return !x.Archived() })), nil
}

func (r *fakeRepo) AddMembers(_ context.Context, _, inbox uuid.UUID, users []uuid.UUID, now time.Time) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rec("add_members")
	for _, u := range users {
		if !r.companyMembers[u] {
			return 0, domain.ErrInvalidMember
		}
	}
	n := 0
	for _, u := range users {
		if _, ok := r.members[inbox][u]; !ok {
			r.members[inbox][u] = now
			n++
		}
	}
	return n, nil
}

func (r *fakeRepo) RemoveMember(_ context.Context, _, inbox, user uuid.UUID) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.members[inbox][user]
	delete(r.members[inbox], user)
	return ok, nil
}

func (r *fakeRepo) ListMembers(_ context.Context, _, inbox uuid.UUID) ([]app.MemberRow, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []app.MemberRow
	for u, at := range r.members[inbox] {
		out = append(out, app.MemberRow{UserID: u, JoinedAt: at})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UserID.String() < out[j].UserID.String() })
	return out, nil
}

func (r *fakeRepo) IsMember(_ context.Context, _, inbox, user uuid.UUID) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.members[inbox][user]
	return ok, nil
}

type env struct {
	svc     *app.Service
	conns   *fakeConns
	lim     *toggleLimiter
	tenants *fakeTenants
	repo    *fakeRepo
	auth    *fakeAuth
	tx      *fakeTx
	log     *[]string // ordered record of the lock and write steps
	logs    *bytes.Buffer
	tenant  uuid.UUID
	admin   app.Actor
}

func newEnv(t *testing.T) env {
	t.Helper()
	steps := &[]string{}
	conns := newFakeConns(steps)
	lim := &toggleLimiter{}
	tenants := &fakeTenants{roles: map[uuid.UUID]string{}, log: steps}
	e := env{lim: lim, conns: conns, tenants: tenants, repo: newRepo(steps), tx: &fakeTx{}, log: steps, logs: &bytes.Buffer{}, tenant: id.New()}
	e.admin = app.Actor{TenantID: e.tenant, UserID: id.New(), Admin: true}
	e.auth = &fakeAuth{actor: e.admin}
	e.svc = app.NewService(app.Deps{
		Auth: e.auth, Tx: e.tx, Repo: e.repo,
		Tenants: tenants, Users: fakeUsers{},
		Connections: conns, Limiter: lim, Clock: fixedClock{}, IDs: id.Random{},
		Logger: slog.New(slog.NewTextHandler(e.logs, nil)),
	})
	return e
}

func (e env) ctx() context.Context { return ptenancy.WithTenantID(context.Background(), e.tenant) }

// as switches the person of the request.
func (e env) as(a app.Actor) { e.auth.actor = a }

// svcTenantRole gives a company role to a member, as tenancy would report it.
func (e env) svcTenantRole(u uuid.UUID, role string) { e.tenants.roles[u] = role }

// member makes a company member and returns their id.
func (e env) member() uuid.UUID {
	u := id.New()
	e.repo.companyMembers[u] = true
	return u
}

// seed inserts an inbox directly in the repository, with a fake connection.
func (e env) seed(t *testing.T, name string) domain.Inbox {
	t.Helper()
	conn := id.New()
	st, _ := domain.NewSettings(name, nil, nil, nil, nil)
	in := id.New()
	if err := e.repo.Insert(context.Background(), e.tenant, app.NewInbox{ID: in, ConnectionID: conn, Settings: st, Now: t0}); err != nil {
		t.Fatal(err)
	}
	e.conns.add(conn, "dev_fake", "acct-"+name)
	got, _ := e.repo.Get(context.Background(), e.tenant, in)
	return got
}

// toggleLimiter allows every event until deny is set.
type toggleLimiter struct{ deny bool }

func (l *toggleLimiter) Allow(context.Context, string, string) (bool, time.Duration) {
	return !l.deny, time.Minute
}

// Spec 0027: the fake keeps no switch per member; every member receives automatically.
func (r *fakeRepo) SetMemberAutoAssign(_ context.Context, _, inbox, user uuid.UUID, _ bool) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.members[inbox][user]
	return ok, nil
}

func (r *fakeRepo) AutoAssignMemberIDs(_ context.Context, _, inbox uuid.UUID) ([]uuid.UUID, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]uuid.UUID, 0, len(r.members[inbox]))
	for u := range r.members[inbox] {
		out = append(out, u)
	}
	return out, nil
}

func (r *fakeRepo) AutoAssignInboxesOf(_ context.Context, _, user uuid.UUID) ([]uuid.UUID, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []uuid.UUID
	for id, ms := range r.members {
		if _, ok := ms[user]; ok && r.inboxes[id] != nil && r.inboxes[id].AutoAssign {
			out = append(out, id)
		}
	}
	return out, nil
}

func (r *fakeRepo) AutoAssignInboxIDs(_ context.Context, _ uuid.UUID) ([]uuid.UUID, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []uuid.UUID
	for id, in := range r.inboxes {
		if in.AutoAssign {
			out = append(out, id)
		}
	}
	return out, nil
}

func (r *fakeRepo) InsertOAuthAttempt(_ context.Context, a app.OAuthAttempt) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.oauth == nil {
		r.oauth = map[string]app.OAuthAttempt{}
	}
	r.oauth[string(a.StateHash)] = a
	return nil
}

func (r *fakeRepo) TakeOAuthAttempt(_ context.Context, tenant uuid.UUID, hash []byte) (app.OAuthAttempt, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.oauth[string(hash)]
	if !ok || a.TenantID != tenant {
		return app.OAuthAttempt{}, domain.ErrNotFound
	}
	delete(r.oauth, string(hash))
	return a, nil
}

func (r *fakeRepo) PurgeOAuthAttempts(_ context.Context, tenant uuid.UUID, now time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var n int64
	for k, a := range r.oauth {
		if a.TenantID == tenant && a.ExpiresAt.Before(now) {
			delete(r.oauth, k)
			n++
		}
	}
	return n, nil
}

func (r *fakeRepo) TenantIDs(context.Context) ([]uuid.UUID, error) { return nil, nil }

func (f *fakeTx) WithoutTenant(ctx context.Context, _ string, fn func(ctx context.Context) error) error {
	return fn(ctx)
}
