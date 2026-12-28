package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/app"
	"github.com/Olmedo1996/omni/internal/modules/channels/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

var (
	tenant = uuid.New()
	connID = uuid.New()
	t0     = time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
)

type fakeResolver struct {
	err  error
	prov string
	ext  string
}

func (f fakeResolver) ResolveWebhookSecrets(_ context.Context, token string) (app.Connection, map[string]string, error) {
	if f.err != nil {
		return app.Connection{}, nil, f.err
	}
	if token != "good" {
		return app.Connection{}, nil, domain.ErrUnknownWebhook
	}
	return app.Connection{ID: connID, TenantID: tenant, Provider: f.prov, ExternalID: f.ext}, map[string]string{"signing_secret": "s"}, nil
}

type fakeAdapter struct {
	events []domain.InboundEvent
	err    error
}

func (fakeAdapter) Key() string { return "fake" }
func (a fakeAdapter) Receive(map[string]string, http.Header, []byte, time.Time) ([]domain.InboundEvent, error) {
	return a.events, a.err
}

type fakeTx struct {
	tenants []uuid.UUID
	fail    error
}

func (f *fakeTx) WithoutTenant(ctx context.Context, _ string, fn func(context.Context) error) error {
	return fn(ctx)
}

func (f *fakeTx) WithTenant(ctx context.Context, fn func(context.Context) error) error {
	id, _ := ptenancy.TenantID(ctx)
	f.tenants = append(f.tenants, id)
	if f.fail != nil {
		return f.fail
	}
	return fn(ctx)
}

type fakeRepo struct {
	mu       sync.Mutex
	rows     map[uuid.UUID]*app.Receipt
	seen     map[string]bool
	finished map[uuid.UUID][2]string
	// retention
	tenantIDs []uuid.UUID
	purgeLeft int64
	purges    []time.Time
}

func newRepo() *fakeRepo {
	return &fakeRepo{rows: map[uuid.UUID]*app.Receipt{}, seen: map[string]bool{}, finished: map[uuid.UUID][2]string{}}
}

func (r *fakeRepo) InsertReceipt(_ context.Context, n app.NewReceipt) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.seen[n.EventID] {
		return false, nil
	}
	r.seen[n.EventID] = true
	var ev domain.InboundEvent
	_ = json.Unmarshal(n.Event, &ev)
	r.rows[n.ID] = &app.Receipt{ID: n.ID, ConnectionID: n.ConnectionID, Kind: n.Kind, Event: ev, Status: domain.ReceiptPending}
	return true, nil
}
func (r *fakeRepo) LockReceipt(_ context.Context, id uuid.UUID) (app.Receipt, error) {
	if x, ok := r.rows[id]; ok {
		return *x, nil
	}
	return app.Receipt{}, app.ErrNoReceipt
}
func (r *fakeRepo) TenantIDs(context.Context) ([]uuid.UUID, error) { return r.tenantIDs, nil }

func (r *fakeRepo) PurgeReceipts(_ context.Context, before time.Time, batch int) (int64, error) {
	r.purges = append(r.purges, before)
	n := min(r.purgeLeft, int64(batch))
	r.purgeLeft -= n
	return n, nil
}

func (r *fakeRepo) ScrubReceipts(context.Context, uuid.UUID, string, string) error { return nil }

func (r *fakeRepo) ReviewReceipts(context.Context, *uuid.UUID, int) ([]app.StoredReceipt, error) {
	return nil, nil
}

func (r *fakeRepo) SetReviewedReceipt(context.Context, uuid.UUID, []byte) error { return nil }

func (r *fakeRepo) FinishReceipt(_ context.Context, id uuid.UUID, status, outcome string, _ time.Time) error {
	r.rows[id].Status = status
	r.finished[id] = [2]string{status, outcome}
	return nil
}

type fakeEnq struct {
	ids []uuid.UUID
	err error
}

func (e *fakeEnq) EnqueueProcess(_ context.Context, _, id uuid.UUID) error {
	e.ids = append(e.ids, id)
	return e.err
}

type fakeContacts struct {
	blocked bool
	err     error
	calls   int
	inputs  []app.ResolveInput
}

func (c *fakeContacts) ResolveByIdentity(_ context.Context, in app.ResolveInput) (app.Resolved, error) {
	c.calls++
	c.inputs = append(c.inputs, in)
	return app.Resolved{ContactID: uuid.New(), Blocked: c.blocked}, c.err
}

type fakeSink struct {
	got []app.Accepted
	err error
}

func (s *fakeSink) Accept(_ context.Context, a app.Accepted) error {
	s.got = append(s.got, a)
	return s.err
}

type fakeLimiter struct{ allow bool }

func (l fakeLimiter) Allow(context.Context, string, string) (bool, time.Duration) {
	return l.allow, 7 * time.Second
}

type seqIDs struct{}

func (seqIDs) New() uuid.UUID { return uuid.New() }

type fixedClock struct{}

func (fixedClock) Now() time.Time { return t0 }

type env struct {
	svc      *app.Service
	repo     *fakeRepo
	enq      *fakeEnq
	tx       *fakeTx
	contacts *fakeContacts
	sink     *fakeSink
	adapter  *fakeAdapter
}

func msg(id string) domain.InboundEvent {
	return domain.InboundEvent{EventID: id, Kind: domain.KindMessage, ContactRef: "c1", MessageID: "m-" + id, OccurredAt: t0}
}

func newEnv(t *testing.T, evs ...domain.InboundEvent) *env {
	t.Helper()
	e := &env{repo: newRepo(), enq: &fakeEnq{}, tx: &fakeTx{}, contacts: &fakeContacts{}, sink: &fakeSink{}, adapter: &fakeAdapter{events: evs}}
	e.svc = app.NewService(app.Deps{
		Resolver: fakeResolver{prov: "fake"}, Tx: e.tx, Repo: e.repo, Enqueuer: e.enq, Contacts: e.contacts,
		Sink: e.sink, Clock: fixedClock{}, IDs: seqIDs{}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	require.NoError(t, e.svc.RegisterAdapter(e.adapter))
	return e
}

func (e *env) receive() (app.Received, error) {
	return e.svc.Receive(context.Background(), "fake", "good", http.Header{}, []byte("{}"))
}

func TestReceive_StoresOneReceiptAndOneJobPerEvent(t *testing.T) {
	e := newEnv(t, msg("e1"), msg("e2"))
	got, err := e.receive()
	require.NoError(t, err)
	require.Equal(t, app.Received{Events: 2}, got)
	require.Len(t, e.repo.rows, 2)
	require.Len(t, e.enq.ids, 2)
	require.Equal(t, []uuid.UUID{tenant}, e.tx.tenants, "one transaction, in the company of the token")
}

func TestReceive_RepeatedEventsAreCountedNotProcessed(t *testing.T) {
	e := newEnv(t, msg("e1"))
	_, err := e.receive()
	require.NoError(t, err)
	got, err := e.receive()
	require.NoError(t, err, "a duplicate is a success: the provider must not retry")
	require.Equal(t, app.Received{Events: 1, Duplicates: 1}, got)
	require.Len(t, e.enq.ids, 1, "no second job")
}

func TestReceive_Rejections(t *testing.T) {
	e := newEnv(t, msg("e1"))
	_, err := e.svc.Receive(context.Background(), "fake", "bad-token", nil, nil)
	require.ErrorIs(t, err, domain.ErrUnknownWebhook)
	_, err = e.svc.Receive(context.Background(), "other", "good", nil, nil)
	require.ErrorIs(t, err, domain.ErrUnknownWebhook, "the provider in the URL must be the connection's")

	for name, c := range map[string]struct{ in, want error }{
		"bad signature": {domain.ErrBadSignature, domain.ErrUnauthorized},
		"stale":         {domain.ErrStaleTimestamp, domain.ErrUnauthorized},
		"bad timestamp": {domain.ErrBadTimestamp, domain.ErrUnauthorized},
		"malformed":     {errors.New("boom"), domain.ErrMalformed},
	} {
		e.adapter.err = c.in
		_, err = e.receive()
		require.ErrorIs(t, err, c.want, name)
	}
	require.Empty(t, e.repo.rows, "nothing stored, no job")
	require.Empty(t, e.enq.ids)
}

func TestReceive_DependencyFailuresAskForRetry(t *testing.T) {
	e := newEnv(t, msg("e1"))
	e.svc = app.NewService(app.Deps{Resolver: fakeResolver{err: errors.New("cannot decrypt")}, Tx: e.tx, Repo: e.repo, Enqueuer: e.enq,
		IDs: seqIDs{}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	_, err := e.receive()
	require.ErrorIs(t, err, domain.ErrUnavailable)

	e = newEnv(t, msg("e1"))
	e.tx.fail = errors.New("db down")
	_, err = e.receive()
	require.ErrorIs(t, err, domain.ErrUnavailable)

	e = newEnv(t, msg("e1"))
	e.enq.err = errors.New("queue down")
	_, err = e.receive()
	require.ErrorIs(t, err, domain.ErrUnavailable)
}

func TestReceive_RateLimitPerConnectionIsCheckedBeforeVerifying(t *testing.T) {
	e := newEnv(t, msg("e1"))
	e.svc = app.NewService(app.Deps{Resolver: fakeResolver{prov: "fake"}, Tx: e.tx, Repo: e.repo, Enqueuer: e.enq,
		Limiter: fakeLimiter{allow: false}, IDs: seqIDs{}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	require.NoError(t, e.svc.RegisterAdapter(e.adapter))
	_, err := e.receive()
	var rl *domain.RateLimitedError
	require.ErrorAs(t, err, &rl)
	require.Equal(t, 7*time.Second, rl.RetryAfter)
	require.Empty(t, e.tx.tenants, "no transaction for a limited webhook")
}

func ctxOf(t uuid.UUID) context.Context { return ptenancy.WithTenantID(context.Background(), t) }

func receipt(t *testing.T, e *env, ev domain.InboundEvent) uuid.UUID {
	t.Helper()
	e.adapter.events = []domain.InboundEvent{ev}
	_, err := e.receive()
	require.NoError(t, err)
	return e.enq.ids[len(e.enq.ids)-1]
}

func TestProcess_AcceptedGoesToTheSinkInTheSameTransaction(t *testing.T) {
	e := newEnv(t)
	id := receipt(t, e, msg("e1"))
	require.NoError(t, e.svc.Process(ctxOf(tenant), tenant, id))
	require.Equal(t, [2]string{domain.ReceiptProcessed, domain.OutcomeAccepted}, e.repo.finished[id])
	require.Len(t, e.sink.got, 1)
	require.Equal(t, "m-e1", e.sink.got[0].Event.MessageID)
}

func TestProcess_IsIdempotent(t *testing.T) {
	e := newEnv(t)
	id := receipt(t, e, msg("e1"))
	for range 3 {
		require.NoError(t, e.svc.Process(ctxOf(tenant), tenant, id))
	}
	require.Equal(t, 1, e.contacts.calls)
	require.Len(t, e.sink.got, 1)
}

func TestProcess_BlockedContactIsDiscarded(t *testing.T) {
	e := newEnv(t)
	e.contacts.blocked = true
	id := receipt(t, e, msg("e1"))
	require.NoError(t, e.svc.Process(ctxOf(tenant), tenant, id))
	require.Equal(t, [2]string{domain.ReceiptDiscarded, domain.OutcomeContactBlocked}, e.repo.finished[id])
	require.Empty(t, e.sink.got)
}

// Spec 0051 §5.4: an echo reaches the Sink, which says whether it is omni's own, without
// opening the reply window of the contact.
func TestProcess_EchoesReachTheSinkWithoutOpeningTheWindow(t *testing.T) {
	e := newEnv(t)
	echo := msg("e1")
	echo.Kind = domain.KindEcho
	id := receipt(t, e, echo)
	require.NoError(t, e.svc.Process(ctxOf(tenant), tenant, id))
	require.Equal(t, [2]string{domain.ReceiptProcessed, domain.OutcomeAccepted}, e.repo.finished[id])
	require.Len(t, e.sink.got, 1)
	require.Equal(t, domain.KindEcho, e.sink.got[0].Event.Kind)
	require.True(t, e.contacts.inputs[0].InboundAt.IsZero(), "an echo is not the contact writing")

	e.sink.err = domain.ErrOwnEcho
	id = receipt(t, e, msg("e2"))
	require.NoError(t, e.svc.Process(ctxOf(tenant), tenant, id))
	require.Equal(t, [2]string{domain.ReceiptDiscarded, domain.OutcomeOwnEcho}, e.repo.finished[id])
}

// Spec 0045: a reaction of the contact reaches conversations like a message.
func TestProcess_ReactionsReachTheSink(t *testing.T) {
	e := newEnv(t)
	re := msg("e2")
	re.Kind, re.Text = domain.KindReaction, "👍"
	id := receipt(t, e, re)
	require.NoError(t, e.svc.Process(ctxOf(tenant), tenant, id))
	require.Equal(t, [2]string{domain.ReceiptProcessed, domain.OutcomeAccepted}, e.repo.finished[id])
	require.Len(t, e.sink.got, 1)
}

func TestProcess_FailureLeavesTheReceiptPendingForRetry(t *testing.T) {
	e := newEnv(t)
	e.contacts.err = errors.New("conflict")
	id := receipt(t, e, msg("e1"))
	require.Error(t, e.svc.Process(ctxOf(tenant), tenant, id))
	require.Empty(t, e.repo.finished)

	e.contacts.err = nil
	require.NoError(t, e.svc.Process(ctxOf(tenant), tenant, id))
	require.Equal(t, domain.ReceiptProcessed, e.repo.rows[id].Status)

	e.sink.err = errors.New("sink down")
	id = receipt(t, e, msg("e2"))
	require.Error(t, e.svc.Process(ctxOf(tenant), tenant, id))
}

func TestProcess_TenantMismatchAndMissingReceipt(t *testing.T) {
	e := newEnv(t)
	id := receipt(t, e, msg("e1"))
	require.ErrorIs(t, e.svc.Process(ctxOf(uuid.New()), tenant, id), domain.ErrJobTenantMismatch)
	require.ErrorIs(t, e.svc.Process(context.Background(), tenant, id), domain.ErrJobTenantMismatch)
	require.NoError(t, e.svc.Process(ctxOf(tenant), tenant, uuid.New()), "a receipt of nobody: nothing to do")
}

func TestGiveUp(t *testing.T) {
	e := newEnv(t)
	id := receipt(t, e, msg("e1"))
	require.NoError(t, e.svc.GiveUp(ctxOf(tenant), tenant, id))
	require.Equal(t, [2]string{domain.ReceiptFailed, domain.OutcomeRetriesOut}, e.repo.finished[id])

	done := receipt(t, e, msg("e2"))
	require.NoError(t, e.svc.Process(ctxOf(tenant), tenant, done))
	require.NoError(t, e.svc.GiveUp(ctxOf(tenant), tenant, done))
	require.Equal(t, domain.ReceiptProcessed, e.repo.rows[done].Status, "a processed receipt is never marked failed")
}

func TestRegisterAdapter_DuplicateKey(t *testing.T) {
	e := newEnv(t)
	require.ErrorIs(t, e.svc.RegisterAdapter(&fakeAdapter{}), app.ErrDuplicateAdapter)
}

// Retention: every company is visited, in batches until one comes back short, with the
// cut-off 30 days before now.
func TestPurgeReceipts_VisitsEveryCompanyInBatches(t *testing.T) {
	e := newEnv(t)
	e.repo.tenantIDs = []uuid.UUID{uuid.New(), uuid.New()}
	e.repo.purgeLeft = 2500 // per company is shared by the fake: 1000 + 1000 + 500, then 0, 0
	n, err := e.svc.PurgeReceipts(context.Background())
	require.NoError(t, err)
	require.EqualValues(t, 2500, n)
	require.Len(t, e.tx.tenants, 4, "company one: 3 batches (1000, 1000, 500); company two: 1 empty batch")
	for _, cut := range e.repo.purges {
		require.Equal(t, t0.Add(-app.ReceiptRetention), cut)
	}
	require.Equal(t, 30*24*time.Hour, app.ReceiptRetention)
}

func TestReceive_DropsEventsOfAnotherAccount(t *testing.T) {
	mine, foreign, unnamed := msg("e1"), msg("e2"), msg("e3")
	mine.AccountRef, foreign.AccountRef = "acct-1", "acct-2"
	e := newEnv(t, mine, foreign, unnamed)
	e.svc = app.NewService(app.Deps{
		Resolver: fakeResolver{prov: "fake", ext: "acct-1"}, Tx: e.tx, Repo: e.repo, Enqueuer: e.enq, Contacts: e.contacts,
		Sink: e.sink, Clock: fixedClock{}, IDs: seqIDs{}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	require.NoError(t, e.svc.RegisterAdapter(e.adapter))
	got, err := e.receive()
	require.NoError(t, err)
	require.Equal(t, 2, got.Events, "the event for acct-2 never gets a receipt")
	require.False(t, e.repo.seen["e2"])
	require.True(t, e.repo.seen["e1"] && e.repo.seen["e3"])
}

func processOne(t *testing.T, e *env) (uuid.UUID, error) {
	t.Helper()
	_, err := e.receive()
	require.NoError(t, err)
	require.Len(t, e.enq.ids, 1)
	id := e.enq.ids[0]
	return id, e.svc.Process(ptenancy.WithTenantID(context.Background(), tenant), tenant, id)
}

func TestProcess_StatusOfAnUnknownMessageIsSnoozedThenDiscarded(t *testing.T) {
	st := domain.InboundEvent{EventID: "w1:read", Kind: domain.KindStatus, ContactRef: "c1", MessageID: "w1", Status: domain.StatusRead,
		OccurredAt: t0.Add(-time.Minute)}
	e := newEnv(t, st)
	e.sink.err = fmt.Errorf("wrapped: %w", domain.ErrNotYet)
	id, err := processOne(t, e)
	var snooze *domain.SnoozeError
	require.ErrorAs(t, err, &snooze)
	require.Equal(t, domain.NotYetRetry, snooze.After)
	require.Equal(t, domain.ReceiptPending, e.repo.rows[id].Status, "kept for the next try")

	old := st
	old.EventID, old.OccurredAt = "w2:read", t0.Add(-domain.NotYetWindow-time.Second)
	e = newEnv(t, old)
	e.sink.err = domain.ErrNotYet
	id, err = processOne(t, e)
	require.NoError(t, err)
	require.Equal(t, [2]string{domain.ReceiptDiscarded, domain.OutcomeUnknownMessage}, e.repo.finished[id])
}

func TestProcess_MessageCarriesWhenTheContactWrote(t *testing.T) {
	m := msg("e1")
	m.OccurredAt = t0.Add(-time.Hour)
	st := domain.InboundEvent{EventID: "w1:read", Kind: domain.KindStatus, ContactRef: "c1", MessageID: "w1", Status: domain.StatusRead, OccurredAt: t0}
	e := newEnv(t, m, st)
	_, err := e.receive()
	require.NoError(t, err)
	for _, id := range e.enq.ids {
		require.NoError(t, e.svc.Process(ptenancy.WithTenantID(context.Background(), tenant), tenant, id))
	}
	require.Len(t, e.contacts.inputs, 2)
	var times []time.Time
	for _, in := range e.contacts.inputs {
		times = append(times, in.InboundAt)
	}
	require.ElementsMatch(t, []time.Time{t0.Add(-time.Hour), {}}, times, "only a message opens the window")
}
