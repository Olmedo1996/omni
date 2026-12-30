// Package isolation is the suite that proves one company cannot see or change another's
// data (spec 0005). It is a generic engine plus one registry file per module: what can be
// discovered (operations from the OpenAPI contract, jobs from the workers, tables from
// the database catalog) is never written by hand; the registry only says what each thing
// is and which example data it needs.
//
// A new operation or job fails `make check` until its module declares it here.
//
// The registry has no build tag so that `make check` can verify it without Docker.
package isolation

import (
	"testing"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/tests/testkit"
)

// Class says on whom an API operation acts. The zero value is invalid, so forgetting it
// is detected.
type Class int

// Classes of operation (spec 0005 §5.1).
const (
	Tenant Class = iota + 1 // the active company of the session
	User                    // the person, with or without an active company
	Public                  // works without a session
)

// CompanyRef says whether a User or Public operation receives a reference to a company:
// its id, or a token that carries it. The zero value means "not decided" and is invalid.
type CompanyRef int

// Values of CompanyRef.
const (
	NoCompanyRef CompanyRef = iota + 1
	HasCompanyRef
)

// Rejection is how an operation answers a reference to an object of another company (or
// to one that does not exist: the two must look the same). The default is 404 not_found.
// An operation may declare something else, for example a body id that must be a member
// of the company (422 invalid_member), or a delete that is idempotent: a 2xx Status with
// no Code means the request does nothing and says nothing about the object.
type Rejection struct {
	Status int
	Code   string
	// Volatile are top level fields of a 2xx answer that differ on every request (the id of
	// an operation that was not stored): they are left out when the answers for B's id and
	// for a missing one are compared.
	Volatile []string
}

// Ref picks one object of a company, to send its id in a request.
type Ref func(Company) uuid.UUID

// Operation declares one operation of the contract.
type Operation struct {
	ID    string // operationId of the contract
	Class Class
	// Body is an example request body. Required when the contract has a request body.
	Body func(Company) map[string]any
	// BodyFor replaces Body when one body property is attacked, for a body whose ids are
	// read only with some values of another property (the id of an action of one type).
	BodyFor map[string]func(Company) map[string]any

	// Upload, instead of Body, sends one file as multipart/form-data in the part named
	// file: the name and the bytes of the example file.
	Upload func(Company) (filename string, data []byte)
	// Raw, instead of Body, sends bytes as application/octet-stream (a part of a call's
	// recording, spec 0069 part 3).
	Raw func(Company) []byte

	// Headers are extra request headers of the example request (for example If-Match).
	Headers func(Company) map[string]string

	// Only User and Public:
	CompanyRef CompanyRef
	Attack     func(*testing.T, *World) // required with HasCompanyRef
	// NotACompany explains why none of the ids of the request is a company. Required
	// with NoCompanyRef when the contract has path, query or body ids.
	NotACompany string

	// ReadOnly explains why a Tenant operation that is not a GET changes nothing (a
	// connection check): the suite then does not expect its control to change the company.
	ReadOnly string

	// Only Tenant: which object goes in each path or query parameter and in each body
	// property with an id.
	PathIDs map[string]Ref
	BodyIDs map[string]Ref
	// Plain are the path or query parameters that are not ids (flags, paging), with an
	// example value. Every other parameter must be in PathIDs: a new parameter that holds
	// an id must not slip through as "just a filter".
	Plain map[string]string
	// Rejections overrides, by parameter or body property name, how a foreign id is
	// answered. Anything not listed is 404 not_found.
	Rejections map[string]Rejection
}

// JobClass says whether a job works on the data of one company.
type JobClass int

// Classes of job. The zero value is invalid.
const (
	TenantJob JobClass = iota + 1
	SystemJob
)

// Job declares one job kind.
type Job struct {
	Kind  string
	Class JobClass
	// NoEmail says the job sends no email, so the suite does not look for one. Its effect
	// is on the data of the company.
	NoEmail bool
	// Args builds the args of a TenantJob: argsTenant is the company written in them and
	// object the company that owns the object they point to.
	Args func(argsTenant uuid.UUID, object Company) river.JobArgs
}

// Module is the registry of one module.
type Module struct {
	Name       string
	Operations []Operation
	Jobs       []Job
	// Seed adds to a company of the test world the rows of the module's tables.
	Seed func(*testkit.Env, *Company)
}

// Modules are the registries of every module. A new module adds its file here.
func Modules() []Module {
	return []Module{platformModule(), identityModule(), tenancyModule(), inboxesModule(), teamsModule(), contactsModule(), channelsModule(), conversationsModule(), repliesModule(), assignmentsModule(), ssoModule(), webchatModule(), attachmentsModule(), notificationsModule(), automationsModule(), searchModule(), reportsModule(), slaModule(), attributesModule(), aiModule(), knowledgeModule(), csatModule(), campaignsModule(), dealsModule(), catalogModule(), callsModule(), flowsModule(), apikeysModule(), webhooksModule(), opsModule(), auditModule(), privacyModule()}
}
