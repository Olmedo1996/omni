package isolation

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// Declarations compares what exists (operations of the contract, registered jobs) with
// what the modules declare, and returns every problem by name, sorted.
//
// It also rejects a classification that would dodge the attacks: an operation of the
// active company declared as something else, or a job with a company in its args
// declared as SystemJob.
func Declarations(contract []ContractOperation, kinds []jobs.KindInfo, modules []Module) []string {
	var out []string
	report := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }

	operations, opOwner := map[string]Operation{}, map[string]string{}
	jobsByKind, jobOwner := map[string]Job{}, map[string]string{}
	for _, m := range modules {
		for _, op := range m.Operations {
			if first, ok := opOwner[op.ID]; ok {
				report("operation %s: declared twice (%s and %s)", op.ID, first, m.Name)
				continue
			}
			operations[op.ID], opOwner[op.ID] = op, m.Name
		}
		for _, j := range m.Jobs {
			if first, ok := jobOwner[j.Kind]; ok {
				report("job %s: declared twice (%s and %s)", j.Kind, first, m.Name)
				continue
			}
			jobsByKind[j.Kind], jobOwner[j.Kind] = j, m.Name
		}
	}

	inContract := map[string]bool{}
	for _, c := range contract {
		inContract[c.ID] = true
		op, ok := operations[c.ID]
		if !ok {
			report("operation %s: not declared", c.ID)
			continue
		}
		checkOperation(c, op, report)
	}
	for id, owner := range opOwner {
		if !inContract[id] {
			report("operation %s: declared by %s but not in the contract", id, owner)
		}
	}

	registered := map[string]bool{}
	for _, k := range kinds {
		registered[k.Kind] = true
		j, ok := jobsByKind[k.Kind]
		switch {
		case !ok:
			report("job %s: not declared", k.Kind)
		case j.Class != TenantJob && j.Class != SystemJob:
			report("job %s: no class", k.Kind)
		case k.TenantScoped && j.Class != TenantJob:
			report("job %s: its args carry a company, so it must be TenantJob", k.Kind)
		case j.Class == TenantJob && j.Args == nil:
			report("job %s: TenantJob without Args", k.Kind)
		}
	}
	for kind, owner := range jobOwner {
		if !registered[kind] {
			report("job %s: declared by %s but not registered", kind, owner)
		}
	}

	slices.Sort(out)
	return out
}

func checkOperation(c ContractOperation, op Operation, report func(string, ...any)) {
	for name := range op.Plain {
		if !slices.Contains(c.Params, name) {
			report("operation %s: Plain parameter %s is not in the contract", c.ID, name)
		}
	}
	if c.HasBody && op.Body == nil && op.Upload == nil && op.Raw == nil {
		report("operation %s: the contract has a request body and there is no example Body", c.ID)
	}
	ofActiveCompany := c.Path == "/api/v1/tenant" || strings.HasPrefix(c.Path, "/api/v1/tenant/") ||
		c.Forbidden == "TenantForbidden"
	switch {
	case op.Class != Tenant && op.Class != User && op.Class != Public:
		report("operation %s: no class", c.ID)
	case ofActiveCompany && op.Class != Tenant:
		report("operation %s: acts on the active company, so it must be Tenant", c.ID)
	case op.Class == Tenant:
		for _, p := range c.Params {
			if _, plain := op.Plain[p]; !plain && op.PathIDs[p] == nil {
				report("operation %s: parameter %s has no PathIDs", c.ID, p)
			}
		}
		for _, p := range c.BodyUUIDs {
			if op.BodyIDs[p] == nil {
				report("operation %s: body property %s has no BodyIDs", c.ID, p)
			}
		}
	case op.CompanyRef != NoCompanyRef && op.CompanyRef != HasCompanyRef:
		report("operation %s: CompanyRef not decided", c.ID)
	case op.CompanyRef == HasCompanyRef && op.Attack == nil:
		report("operation %s: receives a company and has no Attack", c.ID)
	case op.CompanyRef == NoCompanyRef && op.NotACompany == "":
		if ids := slices.Concat(c.Params, c.BodyUUIDs); len(ids) > 0 {
			report("operation %s: NoCompanyRef with ids (%s): say in NotACompany why none is a company",
				c.ID, strings.Join(ids, ", "))
		}
	}
}
