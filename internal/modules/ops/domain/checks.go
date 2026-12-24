// Package domain holds the rules of the operator checks of spec 0047: what each check looks
// at, when it fails and when an alert email goes out. It knows nothing about any company:
// the checks read only tables and statistics of the whole installation.
package domain

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// Names of the checks.
const (
	CheckJobsDiscarded = "jobs_discarded"
	CheckJobsStuck     = "jobs_stuck"
	CheckWALArchive    = "wal_archive"
	CheckBackupAge     = "backup_age"
)

// Thresholds of spec 0047 §5.
const (
	DiscardedWindow = time.Hour
	StuckAfter      = 10 * time.Minute
	BackupMaxAge    = 26 * time.Hour
	RemindEvery     = 24 * time.Hour
)

// State of a check.
type State string

// States.
const (
	StateOK      State = "ok"
	StateFailing State = "failing"
)

// Result is one check now: its state and a short detail without data of any company.
type Result struct {
	Name   string
	State  State
	Detail string
}

// Facts are what the checks look at, read in one go.
type Facts struct {
	// Discarded counts the jobs discarded in the last hour, by kind.
	Discarded map[string]int
	// Stuck counts the jobs available for more than StuckAfter without starting.
	Stuck int
	// Archiving is whether Postgres archives the WAL (archive_mode on).
	Archiving bool
	// LastArchived and LastFailed are the times of the last archived segment and of the
	// last failure (pg_stat_archiver); zero when there was none.
	LastArchived, LastFailed time.Time
	// Backup is the last backup.sh run, nil when none was recorded.
	Backup *Backup
}

// Backup is the result of a backup.sh run.
type Backup struct {
	At    time.Time
	OK    bool
	Bytes int64
}

// Evaluate returns the result of every check. firstSeen is when the backup check first ran
// on this installation: with no backup recorded, it fails only BackupMaxAge after that, so a
// new installation has a day to set up the cron.
func Evaluate(f Facts, firstSeen, now time.Time) []Result {
	return []Result{discarded(f.Discarded), stuck(f.Stuck), wal(f), backupAge(f.Backup, firstSeen, now)}
}

func discarded(by map[string]int) Result {
	r := Result{Name: CheckJobsDiscarded, State: StateOK}
	if len(by) == 0 {
		return r
	}
	kinds := slices.Sorted(maps.Keys(by))
	parts := make([]string, 0, len(kinds))
	total := 0
	for _, k := range kinds {
		parts = append(parts, fmt.Sprintf("%s: %d", k, by[k]))
		total += by[k]
	}
	r.State = StateFailing
	r.Detail = fmt.Sprintf("%d en la última hora (%s)", total, strings.Join(parts, ", "))
	return r
}

func stuck(n int) Result {
	if n == 0 {
		return Result{Name: CheckJobsStuck, State: StateOK}
	}
	return Result{Name: CheckJobsStuck, State: StateFailing,
		Detail: fmt.Sprintf("%d esperan hace más de %d minutos: el worker no da abasto o una cola no se atiende", n, int(StuckAfter.Minutes()))}
}

func wal(f Facts) Result {
	r := Result{Name: CheckWALArchive, State: StateOK}
	if !f.Archiving {
		r.Detail = "Postgres no archiva el WAL"
		return r
	}
	if !f.LastFailed.IsZero() && f.LastFailed.After(f.LastArchived) {
		r.State = StateFailing
		r.Detail = "el último intento de archivar falló el " + f.LastFailed.UTC().Format("2006-01-02 15:04 UTC")
	}
	return r
}

func backupAge(b *Backup, firstSeen, now time.Time) Result {
	r := Result{Name: CheckBackupAge, State: StateOK}
	switch {
	case b == nil && now.Sub(firstSeen) > BackupMaxAge:
		r.State = StateFailing
		r.Detail = "no hay ninguna copia registrada: programa ./scripts/backup.sh con cron"
	case b == nil:
		r.Detail = "todavía no hay copias registradas"
	case !b.OK:
		r.State = StateFailing
		r.Detail = "la última copia falló el " + b.At.UTC().Format("2006-01-02 15:04 UTC")
	case now.Sub(b.At) > BackupMaxAge:
		r.State = StateFailing
		r.Detail = "la última copia correcta es del " + b.At.UTC().Format("2006-01-02 15:04 UTC")
	default:
		r.Detail = "última copia el " + b.At.UTC().Format("2006-01-02 15:04 UTC")
	}
	return r
}

// Alert is the saved state of one check.
type Alert struct {
	Name       string
	State      State
	Detail     string
	Since      time.Time
	LastSentAt *time.Time
}

// Kind of alert email.
type Kind string

// Kinds.
const (
	KindFailing  Kind = "failing"
	KindResolved Kind = "resolved"
	KindReminder Kind = "reminder"
)

// Decide returns the new saved state of a check and which email goes out, if any ("" for
// none). prev is nil the first time the check runs. A first result that is ok sends nothing.
func Decide(prev *Alert, cur Result, now time.Time) (Alert, Kind) {
	next := Alert{Name: cur.Name, State: cur.State, Detail: cur.Detail, Since: now}
	if prev == nil {
		if cur.State == StateFailing {
			return next, KindFailing
		}
		return next, ""
	}
	next.LastSentAt = prev.LastSentAt
	if prev.State != cur.State {
		if cur.State == StateFailing {
			return next, KindFailing
		}
		if prev.LastSentAt == nil {
			// Never told it was failing (no address then): nothing to resolve.
			return next, ""
		}
		return next, KindResolved
	}
	next.Since = prev.Since
	if cur.State == StateFailing && (prev.LastSentAt == nil || now.Sub(*prev.LastSentAt) >= RemindEvery) {
		return next, KindReminder
	}
	return next, ""
}
