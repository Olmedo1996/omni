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
	"time"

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

// Config configures a Client.
type Config struct {
	Logger *slog.Logger
	// Workers registers the job kinds this process can work. Nil (with Queues) is
	// valid: an empty registry.
	Workers *river.Workers
	// Queues to work. Nil makes an insert-only client (the api role).
	Queues map[string]river.QueueConfig
}

// DefaultQueues is the only queue of spec 0002. Specs add their own queues.
func DefaultQueues() map[string]river.QueueConfig {
	return map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 10}}
}

// Client enqueues jobs and, when it has queues, works them.
type Client struct {
	river *river.Client[pgx.Tx]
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
	}
	if cfg.Queues != nil {
		rc.Queues = cfg.Queues
		rc.Workers = cfg.Workers
		if rc.Workers == nil {
			rc.Workers = river.NewWorkers()
		}
	}
	c, err := river.NewClient(riverpgxv5.New(pool), rc)
	if err != nil {
		return nil, fmt.Errorf("jobs: new client: %w", err)
	}
	return &Client{river: c}, nil
}

// Start starts working the queues. It returns at once; jobs run in the background.
func (c *Client) Start(ctx context.Context) error {
	if err := c.river.Start(ctx); err != nil {
		return fmt.Errorf("jobs: start: %w", err)
	}
	return nil
}

// Stop stops fetching jobs and waits up to StopTimeout for running ones; then it
// cancels them, and River makes them available again.
func (c *Client) Stop(ctx context.Context) error {
	ctx = context.WithoutCancel(ctx)
	soft, cancel := context.WithTimeout(ctx, StopTimeout)
	defer cancel()
	err := c.river.Stop(soft)
	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	hard, cancelHard := context.WithTimeout(ctx, 5*time.Second)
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
	if tenant, _, global := tx.Scope(ctx); !global {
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
