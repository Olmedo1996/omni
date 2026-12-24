package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/Olmedo1996/omni/internal/modules/ops"
)

func TestParseOps(t *testing.T) {
	var stderr bytes.Buffer
	good := map[string]opsArgs{
		"status":                       {status: true},
		"status --json":                {status: true, json: true},
		"backup-done --ok --bytes 100": {ok: true, bytes: 100},
		"backup-done --failed":         {failed: true},
	}
	for in, want := range good {
		got, err := parseOps(strings.Fields(in), &stderr)
		if err != nil || got != want {
			t.Errorf("%q: %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "nope", "backup-done", "backup-done --ok --failed", "backup-done --ok --bytes -1", "status extra"} {
		if _, err := parseOps(strings.Fields(in), &stderr); !errors.Is(err, errUsage) {
			t.Errorf("%q: %v, want usage", in, err)
		}
	}
}

func TestPrintStatus(t *testing.T) {
	var out bytes.Buffer
	err := printStatus([]ops.Result{{Name: "jobs_stuck", State: ops.StateOK}, {Name: "backup_age", State: ops.StateFailing, Detail: "vieja"}}, false, &out)
	if !errors.Is(err, errChecksFailing) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out.String(), "FAIL  backup_age       vieja") || !strings.Contains(out.String(), "ok    jobs_stuck") {
		t.Errorf("out = %q", out.String())
	}
	out.Reset()
	if err := printStatus([]ops.Result{{Name: "x", State: ops.StateOK}}, true, &out); err != nil || !strings.Contains(out.String(), `"state":"ok"`) {
		t.Errorf("json: %q, %v", out.String(), err)
	}
}
