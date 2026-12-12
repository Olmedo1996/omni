package isolation_test

import (
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/bootstrap"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/tests/isolation"
	"github.com/Olmedo1996/omni/tests/testkit"
)

func realContract(t *testing.T) []isolation.ContractOperation {
	t.Helper()
	data, err := os.ReadFile("../../contracts/openapi/dist/openapi.yaml")
	require.NoError(t, err)
	ops, err := isolation.ParseContract(data)
	require.NoError(t, err)
	return ops
}

// realJobs are the kinds of the real workers. Building the modules touches neither the
// database nor the SMTP server, so no pool is needed.
func realJobs(t *testing.T) []jobs.KindInfo {
	t.Helper()
	cfg, err := bootstrap.Workers(testkit.Config(), nil, testkit.Discard)
	require.NoError(t, err)
	return cfg.Workers.Registered()
}

// Acceptance criterion 1: nothing of the API and no job goes without declaration. This
// runs in `make check`, without Docker.
func TestDeclarations_EverythingIsDeclared(t *testing.T) {
	contract, kinds := realContract(t), realJobs(t)
	require.NotEmpty(t, contract)
	require.NotEmpty(t, kinds)
	for _, op := range contract {
		if op.ID == "setActiveTenant" {
			require.Equal(t, []string{"tenant_id"}, op.BodyUUIDs, "the reader follows the $ref of real bodies")
		}
	}
	require.Empty(t, isolation.Declarations(contract, kinds, isolation.Modules()),
		"declare it in the registry file of its module (tests/isolation/<module>.go)")
}

// The fake contract uses every shape the reader must follow: parameters of the path,
// referenced bodies, allOf, nested objects and arrays.
const fakeContract = `
openapi: 3.0.3
paths:
  /api/v1/things/{thing_id}:
    parameters:
      - {name: thing_id, in: path}
    patch:
      operationId: patchThing
      parameters:
        - {name: dry_run, in: query}
        - {name: X-Trace, in: header}
      requestBody: {$ref: '#/components/requestBodies/Thing'}
      responses:
        '403': {$ref: '#/components/responses/TenantForbidden'}
  /api/v1/tenant/things:
    get:
      operationId: listThings
      responses: {}
  /api/v1/undeclared:
    get:
      operationId: undeclared
      responses: {}
  /api/v1/public:
    post:
      operationId: noClass
      requestBody:
        content:
          application/json:
            schema: {type: object}
      responses: {}
  /api/v1/ref:
    post:
      operationId: undecided
      responses: {}
  /api/v1/attack:
    post:
      operationId: noAttack
      responses: {}
  /api/v1/ids/{some_id}:
    parameters:
      - {name: some_id, in: path}
    post:
      operationId: unexplainedIDs
      requestBody:
        content:
          application/json:
            schema: {type: object, properties: {company: {type: string, format: uuid}}}
      responses: {}
  /api/v1/twice:
    get:
      operationId: twice
      responses: {}
components:
  requestBodies:
    Thing:
      content:
        application/json:
          schema: {$ref: '#/components/schemas/Thing'}
  schemas:
    Thing:
      allOf:
        - $ref: '#/components/schemas/Base'
        - type: object
          properties:
            owner:
              type: object
              properties:
                id: {type: string, format: uuid}
            watcher_ids:
              type: array
              items: {$ref: '#/components/schemas/ID'}
    Base:
      type: object
      properties:
        parent_id: {$ref: '#/components/schemas/ID'}
        children:
          type: array
          items: {$ref: '#/components/schemas/Child'}
    Child:
      type: object
      properties:
        parent_id: {$ref: '#/components/schemas/ID'}
        next: {$ref: '#/components/schemas/Child'} # recursive: the reader must stop
    ID: {type: string, format: uuid}
`

type argsOfNothing struct{}

func (argsOfNothing) Kind() string { return "fake.nothing" }

// The check checks itself: every kind of omission is reported by name.
func TestDeclarations_DetectsOmissions(t *testing.T) {
	contract, err := isolation.ParseContract([]byte(fakeContract))
	require.NoError(t, err)
	kinds := []jobs.KindInfo{
		{Kind: "job.undeclared"},
		{Kind: "job.misclassified", TenantScoped: true},
		{Kind: "job.noclass"},
		{Kind: "job.noargs", TenantScoped: true},
		{Kind: "job.twice"},
	}
	args := func(uuid.UUID, isolation.Company) river.JobArgs { return argsOfNothing{} }
	public := func(id string) isolation.Operation {
		return isolation.Operation{ID: id, Class: isolation.Public, CompanyRef: isolation.NoCompanyRef}
	}
	modules := []isolation.Module{{
		Name: "fake",
		Operations: []isolation.Operation{
			{ID: "patchThing", Class: isolation.Tenant, Plain: map[string]string{"dry_run": "true", "ghost": "x"}},
			{ID: "listThings", Class: isolation.User, CompanyRef: isolation.NoCompanyRef},
			{ID: "noClass"},
			{ID: "undecided", Class: isolation.User},
			{ID: "noAttack", Class: isolation.Public, CompanyRef: isolation.HasCompanyRef},
			{ID: "unexplainedIDs", Class: isolation.Public, CompanyRef: isolation.NoCompanyRef,
				Body: func(isolation.Company) map[string]any { return nil }},
			public("twice"),
			public("removed"),
		},
		Jobs: []isolation.Job{
			{Kind: "job.misclassified", Class: isolation.SystemJob},
			{Kind: "job.noclass"},
			{Kind: "job.noargs", Class: isolation.TenantJob},
			{Kind: "job.twice", Class: isolation.SystemJob},
			{Kind: "job.removed", Class: isolation.SystemJob},
		},
	}, {
		Name:       "other",
		Operations: []isolation.Operation{public("twice")},
		Jobs:       []isolation.Job{{Kind: "job.twice", Class: isolation.TenantJob, Args: args}},
	}}

	require.Equal(t, []string{
		"job job.misclassified: its args carry a company, so it must be TenantJob",
		"job job.noargs: TenantJob without Args",
		"job job.noclass: no class",
		"job job.removed: declared by fake but not registered",
		"job job.twice: declared twice (fake and other)",
		"job job.undeclared: not declared",
		"operation listThings: acts on the active company, so it must be Tenant",
		"operation noAttack: receives a company and has no Attack",
		"operation noClass: no class",
		"operation noClass: the contract has a request body and there is no example Body",
		"operation patchThing: Plain parameter ghost is not in the contract",
		"operation patchThing: body property children[].parent_id has no BodyIDs",
		"operation patchThing: body property owner.id has no BodyIDs",
		"operation patchThing: body property parent_id has no BodyIDs",
		"operation patchThing: body property watcher_ids[] has no BodyIDs",
		"operation patchThing: parameter thing_id has no PathIDs",
		"operation patchThing: the contract has a request body and there is no example Body",
		"operation removed: declared by fake but not in the contract",
		"operation twice: declared twice (fake and other)",
		"operation undecided: CompanyRef not decided",
		"operation undeclared: not declared",
		"operation unexplainedIDs: NoCompanyRef with ids (some_id, company): say in NotACompany why none is a company",
	}, isolation.Declarations(contract, kinds, modules))
}
