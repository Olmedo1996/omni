package domain

import (
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func byName(rs []Result) map[string]Result {
	m := map[string]Result{}
	for _, r := range rs {
		m[r.Name] = r
	}
	return m
}

func TestEvaluateAllOK(t *testing.T) {
	rs := byName(Evaluate(Facts{Archiving: true, LastArchived: t0, Backup: &Backup{At: t0.Add(-time.Hour), OK: true}}, t0, t0))
	for name, r := range rs {
		if r.State != StateOK {
			t.Errorf("%s = %s (%s), want ok", name, r.State, r.Detail)
		}
	}
	if len(rs) != 4 {
		t.Fatalf("got %d checks, want 4", len(rs))
	}
}

func TestEvaluateFailures(t *testing.T) {
	f := Facts{
		Discarded: map[string]int{"b.kind": 1, "a.kind": 2},
		Stuck:     3,
		Archiving: true, LastArchived: t0.Add(-time.Hour), LastFailed: t0.Add(-time.Minute),
		Backup: &Backup{At: t0.Add(-27 * time.Hour), OK: true},
	}
	rs := byName(Evaluate(f, t0.Add(-48*time.Hour), t0))
	for _, name := range []string{CheckJobsDiscarded, CheckJobsStuck, CheckWALArchive, CheckBackupAge} {
		if rs[name].State != StateFailing {
			t.Errorf("%s = ok, want failing", name)
		}
	}
	if d := rs[CheckJobsDiscarded].Detail; !strings.HasPrefix(d, "3 en la última hora (a.kind: 2, b.kind: 1)") {
		t.Errorf("discarded detail = %q", d)
	}
}

func TestBackupAge(t *testing.T) {
	cases := []struct {
		name      string
		b         *Backup
		firstSeen time.Time
		want      State
	}{
		{"new install without backups", nil, t0.Add(-time.Hour), StateOK},
		{"a day without any backup", nil, t0.Add(-27 * time.Hour), StateFailing},
		{"failed backup", &Backup{At: t0.Add(-time.Hour)}, t0, StateFailing},
		{"old backup", &Backup{At: t0.Add(-26*time.Hour - time.Minute), OK: true}, t0, StateFailing},
		{"recent backup", &Backup{At: t0.Add(-25 * time.Hour), OK: true}, t0, StateOK},
	}
	for _, c := range cases {
		if got := backupAge(c.b, c.firstSeen, t0).State; got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestWALWithoutArchiving(t *testing.T) {
	if r := wal(Facts{LastFailed: t0}); r.State != StateOK {
		t.Fatalf("archiving off: %s, want ok", r.State)
	}
	if r := wal(Facts{Archiving: true, LastFailed: t0.Add(-time.Hour), LastArchived: t0}); r.State != StateOK {
		t.Fatalf("archived after the failure: %s, want ok", r.State)
	}
}

func TestDecide(t *testing.T) {
	fail := Result{Name: "x", State: StateFailing, Detail: "d"}
	ok := Result{Name: "x", State: StateOK}
	sent := t0.Add(-time.Hour)
	old := t0.Add(-25 * time.Hour)
	cases := []struct {
		name string
		prev *Alert
		cur  Result
		want Kind
	}{
		{"first run ok", nil, ok, ""},
		{"first run failing", nil, fail, KindFailing},
		{"starts failing", &Alert{State: StateOK, Since: old}, fail, KindFailing},
		{"keeps failing", &Alert{State: StateFailing, Since: old, LastSentAt: &sent}, fail, ""},
		{"reminder after a day", &Alert{State: StateFailing, Since: old, LastSentAt: &old}, fail, KindReminder},
		{"failing never told", &Alert{State: StateFailing, Since: old}, fail, KindReminder},
		{"resolved", &Alert{State: StateFailing, Since: old, LastSentAt: &sent}, ok, KindResolved},
		{"resolved never told", &Alert{State: StateFailing, Since: old}, ok, ""},
		{"keeps ok", &Alert{State: StateOK, Since: old}, ok, ""},
	}
	for _, c := range cases {
		next, kind := Decide(c.prev, c.cur, t0)
		if kind != c.want {
			t.Errorf("%s: kind %q, want %q", c.name, kind, c.want)
		}
		if c.prev != nil && c.prev.State == c.cur.State && !next.Since.Equal(c.prev.Since) {
			t.Errorf("%s: since changed without a change of state", c.name)
		}
	}
}
