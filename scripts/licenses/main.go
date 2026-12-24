// Command licenses checks that every dependency linked into the binaries and every
// production web package uses a license allowed by ADR-0027. It reads the module
// cache and node_modules only: no network.
//
//	go run ./scripts/licenses            # Go modules and, with web/node_modules, web packages
//	go run ./scripts/licenses -report    # also prints every dependency and its license
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	report := flag.Bool("report", false, "print every dependency and its license")
	allowedPath := flag.String("allowed", "scripts/licenses/allowed.txt", "allowed licenses file")
	webDir := flag.String("web", "web", "pnpm workspace; skipped when it has no node_modules")
	flag.Parse()

	allow, overrides, err := readAllowed(*allowedPath)
	if err != nil {
		fail(err)
	}
	var problems []string

	mods, err := goModules()
	if err != nil {
		fail(err)
	}
	for _, m := range mods {
		lic := overrides[m.Path]
		if lic == "" {
			lic = detectDir(m.Dir)
		}
		if *report {
			fmt.Printf("go   %-60s %s\n", m.Path, lic)
		}
		if !allowedExpr(lic, allow) {
			problems = append(problems, fmt.Sprintf("go %s@%s: %s", m.Path, m.Version, orUnknown(lic)))
		}
	}

	if _, err := os.Stat(filepath.Join(*webDir, "node_modules")); err == nil {
		pkgs, err := webPackages(*webDir)
		if err != nil {
			fail(err)
		}
		for _, p := range pkgs {
			lic := p.License
			if o := overrides[p.Name]; o != "" {
				lic = o
			}
			if *report {
				fmt.Printf("web  %-60s %s\n", p.Name, lic)
			}
			if !allowedExpr(lic, allow) {
				problems = append(problems, fmt.Sprintf("web %s: %s", p.Name, orUnknown(lic)))
			}
		}
	}

	if len(problems) > 0 {
		sort.Strings(problems)
		fmt.Fprintln(os.Stderr, "licencias no permitidas o sin detectar (ADR-0027; revisa y, si corresponde, agrégalas a "+*allowedPath+"):")
		for _, p := range problems {
			fmt.Fprintln(os.Stderr, "  "+p)
		}
		os.Exit(1)
	}
	fmt.Printf("licencias: ok (%d módulos Go)\n", len(mods))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "licenses:", err)
	os.Exit(2)
}

func orUnknown(s string) string {
	if s == "" {
		return "sin detectar"
	}
	return s
}

// readAllowed returns the allowed license IDs and the per-module overrides.
func readAllowed(path string) (map[string]bool, map[string]string, error) {
	f, err := os.Open(path) //nolint:gosec // path comes from the command line of a dev tool
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = f.Close() }()
	allow := map[string]bool{}
	overrides := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		fields := strings.Fields(line)
		switch {
		case len(fields) == 0:
		case fields[0] == "module" && len(fields) == 3:
			overrides[fields[1]] = fields[2]
		case len(fields) == 1:
			allow[fields[0]] = true
		default:
			return nil, nil, fmt.Errorf("%s: línea no válida: %q", path, sc.Text())
		}
	}
	return allow, overrides, sc.Err()
}

// allowedExpr accepts a license ID or a simple SPDX expression: with OR one allowed
// side is enough, with AND every side must be allowed.
func allowedExpr(expr string, allow map[string]bool) bool {
	expr = strings.TrimSpace(strings.Trim(strings.TrimSpace(expr), "()"))
	if expr == "" {
		return false
	}
	if parts := splitOp(expr, " OR "); len(parts) > 1 {
		for _, p := range parts {
			if allowedExpr(p, allow) {
				return true
			}
		}
		return false
	}
	if parts := splitOp(expr, " AND "); len(parts) > 1 {
		for _, p := range parts {
			if !allowedExpr(p, allow) {
				return false
			}
		}
		return true
	}
	return allow[expr]
}

func splitOp(s, op string) []string {
	if !strings.Contains(s, op) {
		return []string{s}
	}
	return strings.Split(s, op)
}

type goModule struct {
	Path, Version, Dir string
}

// goModules lists the modules whose packages are linked into ./cmd/..., not test-only
// or tool modules.
func goModules() ([]goModule, error) {
	out, err := exec.CommandContext(context.Background(), "go", "list", "-deps", "-f",
		"{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}", "./cmd/...").Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w", errOutput(err))
	}
	seen := map[string]bool{}
	var mods []goModule
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 3 || seen[f[0]] {
			continue
		}
		seen[f[0]] = true
		mods = append(mods, goModule{Path: f[0], Version: f[1], Dir: f[2]})
	}
	sort.Slice(mods, func(i, j int) bool { return mods[i].Path < mods[j].Path })
	return mods, nil
}

type webPackage struct {
	Name, License string
}

// webPackages lists the production packages of every workspace project.
func webPackages(dir string) ([]webPackage, error) {
	//nolint:gosec // dir is the -web flag of this dev tool
	out, err := exec.CommandContext(context.Background(), "pnpm", "-C", dir, "-r", "licenses", "list", "--prod", "--json").Output()
	if err != nil {
		return nil, fmt.Errorf("pnpm licenses: %w", errOutput(err))
	}
	var byLicense map[string][]struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(out, &byLicense); err != nil {
		return nil, fmt.Errorf("pnpm licenses: %w", err)
	}
	var pkgs []webPackage
	for lic, list := range byLicense {
		for _, p := range list {
			pkgs = append(pkgs, webPackage{Name: p.Name, License: lic})
		}
	}
	sort.Slice(pkgs, func(i, j int) bool { return pkgs[i].Name < pkgs[j].Name })
	return pkgs, nil
}

func errOutput(err error) error {
	var ee *exec.ExitError
	if errors.As(err, &ee) && len(ee.Stderr) > 0 {
		return fmt.Errorf("%w: %s", err, bytes.TrimSpace(ee.Stderr))
	}
	return err
}

// detectDir reads the module's license file and names the license it holds.
func detectDir(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		name := strings.ToUpper(e.Name())
		isLicense := strings.HasPrefix(name, "LICENSE") || strings.HasPrefix(name, "LICENCE") || strings.HasPrefix(name, "COPYING")
		if e.IsDir() || !isLicense {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name())) //nolint:gosec // file inside the module cache
		if err != nil {
			continue
		}
		if lic := Detect(string(b)); lic != "" {
			return lic
		}
	}
	return ""
}

// Detect names the license of a license text by its distinctive wording.
func Detect(text string) string {
	t := strings.Join(strings.Fields(strings.ToLower(text)), " ")
	has := func(s ...string) bool {
		for _, x := range s {
			if !strings.Contains(t, x) {
				return false
			}
		}
		return true
	}
	switch {
	// MPL first: its text names the GNU licenses as secondary licenses.
	case has("mozilla public license version 2.0"), has("mozilla public license, version 2.0"):
		return "MPL-2.0"
	case has("gnu affero general public license"):
		return "AGPL-3.0"
	case has("gnu lesser general public license"):
		return "LGPL"
	case has("gnu general public license"):
		return "GPL"
	case has("apache license", "version 2.0"):
		return "Apache-2.0"
	case has("permission is hereby granted, free of charge", "the above copyright notice and this permission notice shall be included"):
		return "MIT"
	case has("permission to use, copy, modify, and/or distribute this software for any purpose with or without fee is hereby granted"),
		has("permission to use, copy, modify, and distribute this software for any purpose with or without fee is hereby granted"):
		return "ISC"
	case has("redistribution and use in source and binary forms"):
		if has("neither the name") || has("names of its contributors may not be used") || has("name of the copyright holder nor") {
			return "BSD-3-Clause"
		}
		return "BSD-2-Clause"
	case has("this is free and unencumbered software released into the public domain"):
		return "Unlicense"
	}
	return ""
}
