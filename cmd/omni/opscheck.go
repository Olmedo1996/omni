package main

// omni ops (spec 0047): the state of the checks of the installation and the backup record
// that backup.sh writes. Runs with the cli role: only DATABASE_URL.

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/Olmedo1996/omni/internal/modules/ops"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/logging"
)

const opsUsage = `usage: omni ops status [--json]                     the checks of the installation now
       omni ops backup-done (--ok|--failed) [--bytes N]  record a backup.sh run (backup.sh calls it)
`

// errChecksFailing makes ops status exit with 1 when a check fails.
var errChecksFailing = errors.New("a check of the installation fails")

type opsArgs struct {
	status     bool
	json       bool
	ok, failed bool
	bytes      int64
}

func parseOps(args []string, stderr io.Writer) (opsArgs, error) {
	var a opsArgs
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, opsUsage)
		return a, errUsage
	}
	fs := flag.NewFlagSet("omni ops "+args[0], flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, opsUsage) }
	switch args[0] {
	case "status":
		a.status = true
		fs.BoolVar(&a.json, "json", false, "print JSON")
	case "backup-done":
		fs.BoolVar(&a.ok, "ok", false, "the backup worked")
		fs.BoolVar(&a.failed, "failed", false, "the backup failed")
		fs.Int64Var(&a.bytes, "bytes", 0, "size of the backup")
	default:
		fs.Usage()
		return a, errUsage
	}
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() > 0 || (!a.status && a.ok == a.failed) || a.bytes < 0 {
		if err == nil {
			fs.Usage()
		}
		return a, errUsage
	}
	return a, nil
}

func opsCmd(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	a, err := parseOps(args, stderr)
	if err != nil {
		return err
	}
	cfg, err := config.Load(config.RoleCLI)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return err
	}
	logger := logging.New(stderr, cfg.LogLevel).With("version", version, "role", string(config.RoleCLI))
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "open database:", err)
		return err
	}
	defer pool.Close()
	m := ops.New(ops.Deps{Pool: pool, Logger: logger})

	if !a.status {
		if err := m.RecordBackup(ctx, a.ok, a.bytes); err != nil {
			_, _ = fmt.Fprintln(stderr, "record backup:", err)
			return err
		}
		return nil
	}
	results, err := m.Status(ctx)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "ops status:", err)
		return err
	}
	return printStatus(results, a.json, stdout)
}

func printStatus(results []ops.Result, asJSON bool, out io.Writer) error {
	failing := false
	type row struct {
		Check  string `json:"check"`
		State  string `json:"state"`
		Detail string `json:"detail,omitempty"`
	}
	rows := make([]row, 0, len(results))
	for _, r := range results {
		failing = failing || r.State == ops.StateFailing
		rows = append(rows, row{Check: r.Name, State: string(r.State), Detail: r.Detail})
	}
	if asJSON {
		if err := json.NewEncoder(out).Encode(rows); err != nil {
			return err
		}
	} else {
		for _, r := range rows {
			mark := "ok  "
			if r.State == string(ops.StateFailing) {
				mark = "FAIL"
			}
			_, _ = fmt.Fprintf(out, "%s  %-16s %s\n", mark, r.Check, r.Detail)
		}
	}
	if failing {
		return errChecksFailing
	}
	return nil
}
