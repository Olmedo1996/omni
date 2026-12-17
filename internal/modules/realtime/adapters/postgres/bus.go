// Package postgres is the realtime bus over PostgreSQL LISTEN/NOTIFY: no new
// infrastructure, it works across replicas, and a NOTIFY sent inside a transaction is
// delivered only if the transaction commits and in commit order.
package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Olmedo1996/omni/internal/modules/realtime/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Channel is the NOTIFY channel. The payload is the event envelope (ids, no text), far
// below the 8000 byte limit of NOTIFY.
const Channel = "omni_realtime"

// Notify publishes e in the transaction of ctx (tx.WithTenant): it is sent when the
// transaction commits and never if it rolls back.
func Notify(ctx context.Context, e domain.Event) error {
	if err := e.Validate(); err != nil {
		return err
	}
	t, err := tx.From(ctx)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("realtime: marshal event: %w", err)
	}
	if _, err := t.Exec(ctx, `SELECT pg_notify($1, $2)`, Channel, string(payload)); err != nil {
		return fmt.Errorf("realtime: notify: %w", err)
	}
	return nil
}

// NotifyNow publishes e at once on the pool, outside any transaction (events that are never
// stored, such as "typing").
func NotifyNow(ctx context.Context, pool *pgxpool.Pool, e domain.Event) error {
	if err := e.Validate(); err != nil {
		return err
	}
	payload, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("realtime: marshal event: %w", err)
	}
	if _, err := pool.Exec(ctx, `SELECT pg_notify($1, $2)`, Channel, string(payload)); err != nil {
		return fmt.Errorf("realtime: notify: %w", err)
	}
	return nil
}

// Listener receives the events of every replica on one dedicated connection.
type Listener struct {
	Pool   *pgxpool.Pool
	Logger *slog.Logger
	// OnEvent gets each valid event; OnReconnect runs after the connection was lost and
	// came back (events may have been missed).
	OnEvent     func(domain.Event)
	OnReconnect func()
}

// Run listens until ctx ends, reconnecting with backoff. It returns ctx.Err().
func (l *Listener) Run(ctx context.Context) error {
	backoff := time.Second
	first := true
	for ctx.Err() == nil {
		started := time.Now()
		err := l.session(ctx, &first)
		if ctx.Err() != nil {
			break
		}
		if time.Since(started) > time.Minute {
			backoff = time.Second // it was healthy for a while: start again from the short wait
		}
		l.Logger.WarnContext(ctx, "realtime listener lost, reconnecting", slog.String("err", fmt.Sprint(err)))
		select {
		case <-ctx.Done():
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
	return ctx.Err()
}

func (l *Listener) session(ctx context.Context, first *bool) error {
	// A connection of its own, not one of the pool: a listener that holds a pool slot
	// forever starves small pools, and a broken one must never go back to the pool still
	// listening.
	conn, err := pgx.ConnectConfig(ctx, l.Pool.Config().ConnConfig.Copy())
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	if _, err := conn.Exec(ctx, `LISTEN `+Channel); err != nil {
		return err
	}
	if !*first && l.OnReconnect != nil {
		l.OnReconnect()
	}
	*first = false
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		var e domain.Event
		if err := json.Unmarshal([]byte(n.Payload), &e); err != nil || e.Validate() != nil {
			l.Logger.WarnContext(ctx, "realtime: dropped a malformed event")
			continue
		}
		l.OnEvent(e)
	}
}
