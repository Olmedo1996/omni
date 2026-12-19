// Package jobs runs background jobs with River on PostgreSQL (ADR-0016).
//
// Jobs are enqueued only inside a transaction (Client.InsertTx), in the same
// transaction as the change that needs them: both commit or neither does (ADR-0008).
// A job enqueued inside tx.WithTenant carries its tenant in its metadata
// ({"tenant_id": "<uuid>"}) and the worker gets it back in its context, so it can open
// tx.WithTenant like any use case.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"
	"github.com/riverqueue/rivercontrib/otelriver"

	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// StopTimeout is how long Stop waits for running jobs before cancelling them; cancelled
// jobs go back to the queue.
const StopTimeout = 10 * time.Second

// metadataTenantKey is the job metadata key that carries the tenant.
const metadataTenantKey = "tenant_id"

// Errors of InsertTx.
var (
	// ErrTenantInMetadata means a job enqueued in a global transaction carried a
	// tenant_id in its metadata: only InsertTx sets it, from the transaction scope.
	ErrTenantInMetadata = errors.New("jobs: tenant_id in metadata of a global job")
	// ErrUniqueWithoutTenant means a unique job of a tenant has args without that tenant
	// (see TenantArgs).
	ErrUniqueWithoutTenant = errors.New("jobs: unique job args must carry the transaction's tenant (TenantArgs)")
)

// TenantArgs is implemented by the args of unique jobs of a tenant. River computes
// uniqueness from the args, not the metadata, so the tenant must be part of them or
// identical jobs of two tenants would collide.
type TenantArgs interface {
	river.JobArgs
	TenantID() uuid.UUID
}

// Config configures a Client.
type Config struct {
	Logger *slog.Logger
	// Workers registers the job kinds this process can work. Nil or empty with Queues:
	// the client starts nothing (River refuses to work without workers).
	Workers *Workers
	// Queues to work. Nil makes an insert-only client (the api role).
	Queues map[string]river.QueueConfig
	// PeriodicJobs are enqueued on a schedule by the elected leader of the working
	// clients (only one process enqueues each run). Ignored by insert-only clients.
	PeriodicJobs []*river.PeriodicJob
	// StopTimeout overrides StopTimeout (tests).
	StopTimeout time.Duration
}

// FetchCooldown is the shortest time between two fetches of a queue.
const FetchCooldown = 10 * time.Millisecond

// QueueEmail is the queue of outgoing email (spec 0003): its own workers, so a slow
// SMTP server does not hold the default queue.
const QueueEmail = "email"

// QueueNotifications is the queue of notifications (spec 0030): fan-out and browser pushes
// on their own workers, so a slow push service does not hold the default queue.
const QueueNotifications = "notifications"

// QueueAutomations is the queue of automation rules (spec 0031): their own workers, so slow
// rules do not hold the ingestion of messages.
const QueueAutomations = "automations"

// DefaultQueues are the queues every worker process works. Specs add their own queues.
// A job kind chooses its queue and its MaxAttempts with InsertOpts() on its args.
func DefaultQueues() map[string]river.QueueConfig {
	return map[string]river.QueueConfig{
		river.QueueDefault: {MaxWorkers: 10},
		QueueEmail:         {MaxWorkers: 5},
		QueueNotifications: {MaxWorkers: 5},
		QueueAutomations:   {MaxWorkers: 5},
	}
}

// Workers is the registry of job workers of a process. Modules add theirs with
// AddWorker from bootstrap.
type Workers struct {
	river *river.Workers
	kinds []KindInfo
}

// KindInfo describes a registered job kind.
type KindInfo struct {
	Kind string
	// TenantScoped means its args carry a company (TenantArgs).
	TenantScoped bool
}

// NewWorkers returns an empty registry.
func NewWorkers() *Workers { return &Workers{river: river.NewWorkers()} }

// Len is the number of registered workers.
func (w *Workers) Len() int { return len(w.kinds) }

// Registered lists the registered kinds, in the order they were added. The isolation
// suite uses it so that no job goes without saying how it is isolated (spec 0005).
func (w *Workers) Registered() []KindInfo { return slices.Clone(w.kinds) }

// AddWorker registers the worker of one job kind. It panics if the kind is already
// registered (a programming error found at startup).
func AddWorker[T river.JobArgs](ws *Workers, w river.Worker[T]) {
	river.AddWorker(ws.river, w)
	var args T // the zero value is enough to ask for the kind, as River itself does
	_, scoped := any(args).(TenantArgs)
	ws.kinds = append(ws.kinds, KindInfo{Kind: args.Kind(), TenantScoped: scoped})
}

// Client enqueues jobs and, when it has queues and workers, works them.
type Client struct {
	river       *river.Client[pgx.Tx]
	working     bool
	stopTimeout time.Duration
}

// New returns a client over pool (the application user). It traces inserts and work
// with OpenTelemetry (otelriver: the traceparent of the enqueuer travels in the job
// metadata and the work span links to it) and puts the job's tenant in the worker's
// context.
func New(pool *pgxpool.Pool, cfg Config) (*Client, error) {
	rc := &river.Config{
		Logger: cfg.Logger,
		Plugins: []rivertype.Plugin{
			otelriver.NewMiddleware(&otelriver.MiddlewareConfig{
				EnableTracePropagation:      true,
				EnableWorkSpanJobKindSuffix: true,
			}),
		},
		Middleware: []rivertype.Middleware{&tenantMiddleware{}},
		// River fetches at most MaxWorkers jobs per cooldown: at its default of 100 ms a queue
		// of 10 workers cannot start more than ~100 jobs per second however short they are
		// (found by the load baseline, spec 0016). Idle queues are not polled faster.
		FetchCooldown: FetchCooldown,
	}
	working := cfg.Queues != nil && cfg.Workers != nil && cfg.Workers.Len() > 0
	if working {
		rc.Queues = cfg.Queues
		rc.Workers = cfg.Workers.river
		rc.PeriodicJobs = cfg.PeriodicJobs
	}
	c, err := river.NewClient(riverpgxv5.New(pool), rc)
	if err != nil {
		return nil, fmt.Errorf("jobs: new client: %w", err)
	}
	stop := cfg.StopTimeout
	if stop <= 0 {
		stop = StopTimeout
	}
	return &Client{river: c, working: working, stopTimeout: stop}, nil
}

// Working reports whether Start works queues (there are queues and workers).
func (c *Client) Working() bool { return c.working }

// Start starts working the queues. It returns at once; jobs run in the background.
// Without workers it does nothing. Cancelling ctx does not stop the client (River would
// cancel running jobs at once): call Stop, which gives them StopTimeout.
func (c *Client) Start(ctx context.Context) error {
	if !c.working {
		return nil
	}
	if err := c.river.Start(context.WithoutCancel(ctx)); err != nil {
		return fmt.Errorf("jobs: start: %w", err)
	}
	return nil
}

// Stop stops fetching jobs and lets running ones finish; within StopTimeout in total it
// cancels those still running, and River makes them available again.
func (c *Client) Stop(ctx context.Context) error {
	if !c.working {
		return nil
	}
	ctx = context.WithoutCancel(ctx)
	hardBudget := min(2*time.Second, c.stopTimeout/4)
	soft, cancel := context.WithTimeout(ctx, c.stopTimeout-hardBudget)
	defer cancel()
	err := c.river.Stop(soft)
	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	hard, cancelHard := context.WithTimeout(ctx, hardBudget)
	defer cancelHard()
	if err := c.river.StopAndCancel(hard); err != nil {
		return fmt.Errorf("jobs: stop and cancel: %w", err)
	}
	return nil
}

// InsertTx enqueues args in the transaction of ctx (tx.WithTenant or tx.WithoutTenant).
// Without a transaction it returns tx.ErrNoTx: enqueueing outside one is not allowed.
// The tenant comes from the transaction scope, not from the bare context, so a job
// enqueued inside WithoutTenant never carries a tenant.
func (c *Client) InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return nil, err
	}
	o := river.InsertOpts{}
	if opts != nil {
		o = *opts
	}
	tenant, _, global := tx.Scope(ctx)
	if global {
		// Only InsertTx writes the tenant of a job: a caller cannot smuggle one in.
		if hasMetadataKey(o.Metadata, metadataTenantKey) {
			return nil, ErrTenantInMetadata
		}
	} else {
		// River's uniqueness ignores metadata: without the tenant in the args, a job of
		// tenant B would be dropped as a duplicate of the same job of tenant A.
		if isUnique(args, o) {
			ta, ok := args.(TenantArgs)
			if !ok || ta.TenantID() != tenant {
				return nil, ErrUniqueWithoutTenant
			}
		}
		meta, err := withMetadata(o.Metadata, metadataTenantKey, tenant.String())
		if err != nil {
			return nil, err
		}
		o.Metadata = meta
	}
	res, err := c.river.InsertTx(ctx, t, args, &o)
	if err != nil {
		return nil, fmt.Errorf("jobs: insert %s: %w", args.Kind(), err)
	}
	return res, nil
}

// CompleteTx marks job completed in the transaction of ctx, so a job whose effect is
// written to the database completes exactly when the effect commits (spec 0002 §6). Call
// it from a worker inside tx.WithTenant / tx.WithoutTenant.
func CompleteTx[T river.JobArgs](ctx context.Context, job *river.Job[T]) (*river.Job[T], error) {
	t, err := tx.From(ctx)
	if err != nil {
		return nil, err
	}
	done, err := river.JobCompleteTx[*riverpgxv5.Driver](ctx, t, job)
	if err != nil {
		return nil, fmt.Errorf("jobs: complete: %w", err)
	}
	return done, nil
}

func hasMetadataKey(meta []byte, key string) bool {
	if len(meta) == 0 {
		return false
	}
	m := map[string]json.RawMessage{}
	if err := json.Unmarshal(meta, &m); err != nil {
		return false // InsertTx rejects it later as not an object, or River does
	}
	_, ok := m[key]
	return ok
}

// withMetadata sets key in a JSON object, keeping the other keys.
func withMetadata(meta []byte, key, value string) ([]byte, error) {
	m := map[string]any{}
	if len(meta) > 0 {
		if err := json.Unmarshal(meta, &m); err != nil {
			return nil, fmt.Errorf("jobs: metadata is not a JSON object: %w", err)
		}
	}
	m[key] = value
	out, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("jobs: metadata: %w", err)
	}
	return out, nil
}

// isUnique reports whether River will apply uniqueness to the insert: through opts or
// through the args' own InsertOpts (river.JobArgsWithInsertOpts).
func isUnique(args river.JobArgs, o river.InsertOpts) bool {
	if !uniqueEmpty(o.UniqueOpts) {
		return true
	}
	if a, ok := args.(river.JobArgsWithInsertOpts); ok {
		return !uniqueEmpty(a.InsertOpts().UniqueOpts)
	}
	return false
}

// uniqueEmpty mirrors River's UniqueOpts.isEmpty (UniqueOpts holds a slice, so it is not
// comparable with ==).
func uniqueEmpty(u river.UniqueOpts) bool {
	return !u.ByArgs && u.ByPeriod == 0 && !u.ByQueue && u.ByState == nil && !u.ExcludeKind
}
