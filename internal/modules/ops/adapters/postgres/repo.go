// Package postgres reads the facts of the operator checks (spec 0047) and keeps their state
// in ops_alerts and ops_status, in the transaction of the context (tx.From). The tables are
// global: none has a company.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Olmedo1996/omni/internal/modules/ops/app"
	"github.com/Olmedo1996/omni/internal/modules/ops/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Repo implements app.Repo.
type Repo struct{}

var _ app.Repo = Repo{}

// lockKey is the advisory lock that serializes the checks of the installation.
const lockKey = "omni.ops.check"

// Lock takes a transaction advisory lock.
func (Repo) Lock(ctx context.Context) error {
	t, err := tx.From(ctx)
	if err != nil {
		return err
	}
	_, err = t.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, lockKey)
	return wrap("lock", err)
}

// factsSQL reads the jobs discarded in the window, the jobs waiting too long, whether the
// WAL is archived and the archiver's last success and failure, and the last backup.
const factsSQL = `
SELECT
  (SELECT coalesce(jsonb_object_agg(kind, n), '{}'::jsonb)
     FROM (SELECT kind, count(*) AS n FROM river_job
            WHERE state = 'discarded' AND finalized_at > $1 GROUP BY kind) d),
  (SELECT count(*) FROM river_job WHERE state = 'available' AND scheduled_at < $2),
  current_setting('archive_mode') IN ('on', 'always'),
  a.last_archived_time,
  a.last_failed_time,
  (SELECT value FROM ops_status WHERE key = 'backup')
FROM pg_stat_archiver a`

// Facts reads everything the checks look at in one query.
func (Repo) Facts(ctx context.Context, now time.Time) (domain.Facts, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return domain.Facts{}, err
	}
	var (
		discarded                []byte
		stuck                    int64
		f                        domain.Facts
		lastArchived, lastFailed *time.Time
		backup                   []byte
	)
	err = t.QueryRow(ctx, factsSQL, now.Add(-domain.DiscardedWindow), now.Add(-domain.StuckAfter)).
		Scan(&discarded, &stuck, &f.Archiving, &lastArchived, &lastFailed, &backup)
	if err != nil {
		return domain.Facts{}, wrap("facts", err)
	}
	if err := json.Unmarshal(discarded, &f.Discarded); err != nil {
		return domain.Facts{}, wrap("facts", err)
	}
	f.Stuck = int(stuck)
	if lastArchived != nil {
		f.LastArchived = *lastArchived
	}
	if lastFailed != nil {
		f.LastFailed = *lastFailed
	}
	if backup != nil {
		var b backupJSON
		if err := json.Unmarshal(backup, &b); err != nil {
			return domain.Facts{}, wrap("facts", err)
		}
		f.Backup = &domain.Backup{At: b.At, OK: b.OK, Bytes: b.Bytes}
	}
	return f, nil
}

type backupJSON struct {
	At    time.Time `json:"at"`
	OK    bool      `json:"ok"`
	Bytes int64     `json:"bytes"`
}

// Alerts returns the saved state of every check.
func (Repo) Alerts(ctx context.Context) (map[string]domain.Alert, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := t.Query(ctx, `SELECT name, state, detail, since, last_sent_at FROM ops_alerts`)
	if err != nil {
		return nil, wrap("alerts", err)
	}
	alerts, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (domain.Alert, error) {
		var a domain.Alert
		var state string
		err := r.Scan(&a.Name, &state, &a.Detail, &a.Since, &a.LastSentAt)
		a.State = domain.State(state)
		return a, err
	})
	if err != nil {
		return nil, wrap("alerts", err)
	}
	m := make(map[string]domain.Alert, len(alerts))
	for _, a := range alerts {
		m[a.Name] = a
	}
	return m, nil
}

// SaveAlert inserts or replaces the state of one check.
func (Repo) SaveAlert(ctx context.Context, a domain.Alert) error {
	t, err := tx.From(ctx)
	if err != nil {
		return err
	}
	_, err = t.Exec(ctx, `
INSERT INTO ops_alerts (name, state, detail, since, last_sent_at) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (name) DO UPDATE SET state = excluded.state, detail = excluded.detail,
  since = excluded.since, last_sent_at = excluded.last_sent_at`,
		a.Name, string(a.State), truncate(a.Detail, 500), a.Since, a.LastSentAt)
	return wrap("save alert", err)
}

// SaveBackup records the last backup.sh run.
func (Repo) SaveBackup(ctx context.Context, b domain.Backup) error {
	t, err := tx.From(ctx)
	if err != nil {
		return err
	}
	v, err := json.Marshal(backupJSON{At: b.At, OK: b.OK, Bytes: b.Bytes})
	if err != nil {
		return wrap("save backup", err)
	}
	_, err = t.Exec(ctx, `
INSERT INTO ops_status (key, value, updated_at) VALUES ('backup', $1, $2)
ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, v, b.At)
	return wrap("save backup", err)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func wrap(what string, err error) error {
	if err == nil || errors.Is(err, context.Canceled) {
		return err
	}
	return fmt.Errorf("ops: %s: %w", what, err)
}
