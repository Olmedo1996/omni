package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/channels/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Pulling (spec 0035): a provider whose events omni reads from it on a schedule (email by
// IMAP) instead of receiving webhooks. The poll job leases the due mailboxes of a company;
// each one gets a pull job that reads outside any transaction and then stores the receipts,
// their processing jobs and the new cursor in one transaction, so a crash in between reads
// the same mail again and the unique receipt key drops it.

// Pull timing.
const (
	PullLease      = 5 * time.Minute // a leased mailbox is not leased again before this
	PullBatch      = 50              // mailboxes leased per company and poll
	PullLimit      = 100             // messages read per mailbox and pull
	MaxPullBackoff = time.Hour
	// PullLoginStrikes is how many refused logins in a row mark the credentials invalid, so
	// omni stops before the provider locks the account (spec 0035 §4).
	PullLoginStrikes = 3
)

// ErrPullLogin is a Puller's error when the provider refused the credentials.
var ErrPullLogin = errors.New("channels: the provider refused the login")

// PullState is where the reading of a mailbox stands. A zero UIDValidity means never read.
type PullState struct {
	UIDValidity, NextUID int64
	LastMessageAt        *time.Time
	LoginFailures        int
}

// PullInput is what a Puller gets.
type PullInput struct {
	Connection  Connection
	Config      map[string]string
	Credentials map[string]string
	State       PullState
	Now         time.Time
	Limit       int
}

// PullResult is what a Puller read: the events, in order, and the cursor after them.
type PullResult struct {
	Events []domain.InboundEvent
	State  PullState
	// More: the provider has more to read now (the limit was reached).
	More bool
}

// Puller is the port of a provider omni reads from. Pull uses the network and is never
// called inside a transaction; it returns ErrPullLogin or another error (retried later).
type Puller interface {
	Key() string
	Pull(ctx context.Context, in PullInput) (PullResult, error)
}

// PullConnection is a connection with its decrypted settings (integrations, adapted by
// bootstrap). It opens its own short transaction: ctx has none.
type PullConnection struct {
	Connection         Connection
	Config             map[string]string
	Credentials        map[string]string
	CredentialsVersion int32
}

// PullSource reads connections and marks credentials invalid (integrations).
type PullSource interface {
	PullConnection(ctx context.Context, id uuid.UUID) (PullConnection, error)
	MarkCredentialsInvalid(ctx context.Context, id uuid.UUID, version int32) error
}

// PullRepository is the persistence of pull states, in the transaction of ctx.
type PullRepository interface {
	EnsurePullStates(ctx context.Context, providers []string) error
	ClaimPullStates(ctx context.Context, now, leaseUntil time.Time, limit int) ([]uuid.UUID, error)
	GetPullState(ctx context.Context, connection uuid.UUID) (PullState, error)
	SavePullState(ctx context.Context, connection uuid.UUID, s PullState, lastError string, now, next time.Time) error
}

// PullEnqueuer queues the pull job of a mailbox in the transaction of ctx.
type PullEnqueuer interface {
	EnqueuePull(ctx context.Context, tenantID, connection uuid.UUID) error
}

// PullDeps are the optional dependencies of pulling.
type PullDeps struct {
	Repo     PullRepository
	Source   PullSource
	Enqueuer PullEnqueuer
	Interval time.Duration
}

// UsePull turns pulling on (bootstrap, with at least one Puller registered).
func (s *Service) UsePull(d PullDeps) {
	if d.Interval <= 0 {
		d.Interval = time.Minute
	}
	s.pull = &d
}

// RegisterPuller adds a provider omni reads from. Register before serving.
func (s *Service) RegisterPuller(p Puller) error {
	if _, dup := s.pullers[p.Key()]; dup {
		return ErrDuplicateAdapter
	}
	s.pullers[p.Key()] = p
	return nil
}

// Poll leases the due mailboxes of every company and queues a pull job for each. It is
// the global periodic job; each company runs in a transaction of its own.
func (s *Service) Poll(ctx context.Context) (int, error) {
	if s.pull == nil || len(s.pullers) == 0 {
		return 0, nil
	}
	var tenants []uuid.UUID
	if err := s.d.Tx.WithoutTenant(ctx, "channels.poll.tenants", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	}); err != nil {
		return 0, fmt.Errorf("channels: list companies: %w", err)
	}
	providers := make([]string, 0, len(s.pullers))
	for k := range s.pullers {
		providers = append(providers, k)
	}
	total := 0
	for _, t := range tenants {
		err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
			if err := s.pull.Repo.EnsurePullStates(ctx, providers); err != nil {
				return err
			}
			now := s.d.Clock.Now()
			ids, err := s.pull.Repo.ClaimPullStates(ctx, now, now.Add(PullLease), PullBatch)
			if err != nil {
				return err
			}
			for _, id := range ids {
				if err := s.pull.Enqueuer.EnqueuePull(ctx, t, id); err != nil {
					return err
				}
			}
			total += len(ids)
			return nil
		})
		if err != nil {
			return total, fmt.Errorf("channels: poll company: %w", err)
		}
	}
	return total, nil
}

// Pull reads one mailbox (the pull job). The company of ctx must be the one of the args.
func (s *Service) Pull(ctx context.Context, tenantID, connection uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenantID {
		return domain.ErrJobTenantMismatch
	}
	if s.pull == nil {
		return nil
	}
	pc, err := s.pull.Source.PullConnection(ctx, connection)
	if errors.Is(err, domain.ErrUnknownWebhook) {
		return nil // disconnected since it was leased
	}
	if err != nil {
		return err
	}
	p, ok := s.pullers[pc.Connection.Provider]
	if !ok {
		return nil
	}
	var state PullState
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		state, err = s.pull.Repo.GetPullState(ctx, connection)
		return err
	}); err != nil {
		return err
	}
	now := s.d.Clock.Now()
	res, perr := p.Pull(ctx, PullInput{Connection: pc.Connection, Config: pc.Config, Credentials: pc.Credentials,
		State: state, Now: now, Limit: PullLimit})
	attrs := []slog.Attr{slog.String("tenant_id", tenantID.String()), slog.String("connection_id", connection.String()),
		slog.String("provider", pc.Connection.Provider)}
	if perr != nil {
		code := "unavailable"
		if errors.Is(perr, ErrPullLogin) {
			code = "login_refused"
			state.LoginFailures++
		}
		pulls.Add(ctx, 1, pullAttrs(pc.Connection.Provider, code))
		s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "channels: pull failed", append(attrs, slog.String("code", code))...)
		backoff := s.pull.Interval << min(state.LoginFailures, 6)
		if code == "unavailable" {
			backoff = 2 * s.pull.Interval
		}
		if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
			return s.pull.Repo.SavePullState(ctx, connection, state, code, now, now.Add(min(backoff, MaxPullBackoff)))
		}); err != nil {
			return err
		}
		if state.LoginFailures >= PullLoginStrikes {
			return s.pull.Source.MarkCredentialsInvalid(ctx, connection, pc.CredentialsVersion)
		}
		return nil
	}
	res.State.LoginFailures = 0
	next := now.Add(s.pull.Interval)
	if res.More {
		next = now // read the rest at the next poll
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		for i := range res.Events {
			e := &res.Events[i]
			// Spec 0066: the receipt never holds the sensitive data.
			if err := s.redact(ctx, e); err != nil {
				return err
			}
			raw, err := json.Marshal(e)
			if err != nil {
				return err
			}
			id := s.d.IDs.New()
			fresh, err := s.d.Repo.InsertReceipt(ctx, NewReceipt{ID: id, ConnectionID: connection, EventID: e.EventID, Kind: e.Kind, Event: raw, Now: now})
			if err != nil {
				return err
			}
			if fresh {
				if err := s.d.Enqueuer.EnqueueProcess(ctx, tenantID, id); err != nil {
					return err
				}
			}
		}
		return s.pull.Repo.SavePullState(ctx, connection, res.State, "", now, next)
	})
	if err != nil {
		return fmt.Errorf("channels: store pulled events: %w", err)
	}
	pulls.Add(ctx, 1, pullAttrs(pc.Connection.Provider, "ok"))
	pulledEvents.Add(ctx, int64(len(res.Events)), pullAttrs(pc.Connection.Provider, "ok"))
	return nil
}
