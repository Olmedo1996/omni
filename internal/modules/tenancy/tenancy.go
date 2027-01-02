// Package tenancy is the public API of the tenancy module: companies, memberships with
// roles, the active company of each request, invitations and the first-admin setup (spec
// 0004). Other packages import only this package, never domain/, app/ or adapters/.
//
// Inside the module the platform package of the same name is imported as ptenancy.
package tenancy

import (
	"context"
	"crypto/rand"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Olmedo1996/omni/internal/modules/identity"
	tenancyhttp "github.com/Olmedo1996/omni/internal/modules/tenancy/adapters/http"
	tenancyjobs "github.com/Olmedo1996/omni/internal/modules/tenancy/adapters/jobs"
	tenancymail "github.com/Olmedo1996/omni/internal/modules/tenancy/adapters/mail"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/app"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/mail"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Role is the fixed role of a member in a company.
type Role = domain.Role

// Roles.
const (
	RoleAdmin      = domain.RoleAdmin
	RoleSupervisor = domain.RoleSupervisor
	RoleAgent      = domain.RoleAgent
)

// Permission is something a role may do. Later specs add theirs to the domain list.
type Permission = domain.Permission

// Permissions of spec 0004 §3.
const (
	PermTenantRead        = domain.PermTenantRead
	PermMembersRead       = domain.PermMembersRead
	PermTenantUpdate      = domain.PermTenantUpdate
	PermMembersManage     = domain.PermMembersManage
	PermInvitationsManage = domain.PermInvitationsManage
)

// Permissions of spec 0008 §3 (inboxes).
const (
	PermInboxesRead   = domain.PermInboxesRead
	PermInboxesManage = domain.PermInboxesManage
)

// Permissions of spec 0011 §3 (conversations).
const (
	PermConversationsRead  = domain.PermConversationsRead
	PermConversationsWrite = domain.PermConversationsWrite
)

// Permissions of spec 0019 §3 (teams).
const (
	PermTeamsRead   = domain.PermTeamsRead
	PermTeamsManage = domain.PermTeamsManage
)

// Permissions of spec 0007 §3 (contacts).
const (
	PermContactsRead   = domain.PermContactsRead
	PermContactsWrite  = domain.PermContactsWrite
	PermContactsBlock  = domain.PermContactsBlock
	PermContactsDelete = domain.PermContactsDelete
	PermContactsErase  = domain.PermContactsErase
	PermContactsMerge  = domain.PermContactsMerge
)

// Permissions of spec 0024 §3 (canned replies and macros).
const (
	PermRepliesRead     = domain.PermRepliesRead
	PermRepliesWriteOwn = domain.PermRepliesWriteOwn
	PermRepliesManage   = domain.PermRepliesManage
	// PermAIManage: spec 0040, admins only.
	PermAIManage = domain.PermAIManage
	// PermKnowledgeManage: spec 0041, admins and supervisors.
	PermKnowledgeManage = domain.PermKnowledgeManage
	// PermIntegrationsManage: spec 0043, admins only (API keys and webhooks).
	PermIntegrationsManage = domain.PermIntegrationsManage
	// PermAuditRead: spec 0050, admins only.
	PermAuditRead = domain.PermAuditRead
	// PermPrivacyManage: spec 0066, admins only.
	PermPrivacyManage = domain.PermPrivacyManage
	// PermMessagesRedact: spec 0066 §4.5, admins and supervisors; grantable.
	PermMessagesRedact = domain.PermMessagesRedact
	// PermCatalogManage: spec 0067, admins only. PermOrdersManage: admins and supervisors; grantable.
	PermCatalogManage = domain.PermCatalogManage
	PermOrdersManage  = domain.PermOrdersManage
)

// PermAuthSettingsManage lets a role manage how people sign in to the company (spec 0022).
const PermAuthSettingsManage = domain.PermAuthSettingsManage

// PermAutomationsManage lets a role manage automation rules and the business hours and
// automatic replies of inboxes (spec 0031).
const PermAutomationsManage = domain.PermAutomationsManage

// PermReportsRead lets a role read the reports of the whole company (spec 0033).
const PermReportsRead = domain.PermReportsRead

// PermCampaignsManage lets a role write, schedule and cancel campaigns (spec 0059).
const PermCampaignsManage = domain.PermCampaignsManage

// PermCampaignsRead lets a role see campaigns and their report (spec 0059).
const PermCampaignsRead = domain.PermCampaignsRead

// Permissions of the sales pipeline (spec 0060).
const (
	PermDealsRead   = domain.PermDealsRead
	PermDealsWrite  = domain.PermDealsWrite
	PermDealsManage = domain.PermDealsManage
)

// PermSLAManage lets a role manage SLA policies (spec 0034).
const PermSLAManage = domain.PermSLAManage

// PermAttributesManage lets a role manage custom attribute definitions and share saved views
// with the company (spec 0038).
const PermAttributesManage = domain.PermAttributesManage

// PermSLAApply lets a role apply or remove the SLA of a conversation by hand (spec 0034).
const PermSLAApply = domain.PermSLAApply

// PermConversationsReassign lets a member hand someone else's conversation over (spec 0056).
const PermConversationsReassign = domain.PermConversationsReassign

// ParseRole validates a role name.
func ParseRole(s string) (Role, error) { return domain.ParseRole(s) }

// WithAccessDenied makes every action on the active company of ctx answer err (spec
// 0022: a company that requires its own provider). Requests that do not act on the
// company still work.
func WithAccessDenied(ctx context.Context, err *httpx.Error) context.Context {
	return app.WithAccessDenied(ctx, err)
}

// SSOProvisionInput is what a login through the company's provider asks for (spec 0022).
type SSOProvisionInput = app.SSOProvisionInput

// SSOMembership is the membership that such a login ends with.
type SSOMembership = app.SSOMembership

// SSOProvisioning says how that membership came about.
type SSOProvisioning = app.SSOProvisioning

// Provisioning results of a login through the company's provider.
const (
	SSOMember          = app.SSOMember
	SSOInvited         = app.SSOInvited
	SSOAutoProvisioned = app.SSOAutoProvisioned
	SSONotProvisioned  = app.SSONotProvisioned
)

// ProvisionSSOMemberTx makes sure the person is a member: membership, invitation or
// automatic, then the mapped role. Runs in the company's transaction of ctx.
func (m *Module) ProvisionSSOMemberTx(ctx context.Context, in SSOProvisionInput) (SSOMembership, error) {
	return m.svc.ProvisionSSOMemberTx(ctx, in)
}

// MemberRoleTx returns the role of userID in tenantID; ok=false if not a member.
func (m *Module) MemberRoleTx(ctx context.Context, tenantID, userID uuid.UUID) (Role, bool, error) {
	return m.svc.MemberRoleTx(ctx, tenantID, userID)
}

// ActAs looks up the member user of the company tenant and returns what makes a context
// act as them, with the rights of their role today; ok=false when they are no longer a
// member. Only a job that does what the person asked for at a later time uses it: the
// scheduled messages of spec 0083.
func (m *Module) ActAs(ctx context.Context, tenantID, userID uuid.UUID) (func(context.Context) context.Context, bool, error) {
	mem, ok, err := m.svc.ResolveMember(ctx, userID, tenantID)
	if err != nil || !ok {
		return nil, false, err
	}
	return func(ctx context.Context) context.Context { return app.WithMember(ctx, mem) }, true, nil
}

// TenantNameTx returns the name of the company.
func (m *Module) TenantNameTx(ctx context.Context, tenantID uuid.UUID) (string, error) {
	return m.svc.TenantNameTx(ctx, tenantID)
}

// TenantTimeZoneTx returns the time zone of the company, in the transaction of ctx.
func (m *Module) TenantTimeZoneTx(ctx context.Context, tenantID uuid.UUID) (string, error) {
	return m.svc.TenantTimeZoneTx(ctx, tenantID)
}

// Member is the validated membership of a request: active company, user and role.
type Member = app.Member

// Authorize returns the membership of the request if its role has p. Otherwise it returns
// an *httpx.Error: 401 without a session, 403 no_active_tenant without an active company,
// 409 active_tenant_changed if the tab expected another one and 403 forbidden without the
// permission. Handlers of every module return it as is.
func Authorize(ctx context.Context, p Permission) (Member, error) {
	m, err := app.Authorize(ctx, p)
	if err != nil {
		return Member{}, tenancyhttp.ToHTTP(err)
	}
	return m, nil
}

// ActiveMember returns the membership of the request for what every role may do on the
// active company, or the *httpx.Error of Authorize (unauthorized, no_active_tenant,
// active_tenant_changed, or the access-denied hook's error).
func ActiveMember(ctx context.Context) (Member, error) {
	m, err := app.ActiveMember(ctx)
	if err != nil {
		return Member{}, tenancyhttp.ToHTTP(err)
	}
	return m, nil
}

// MemberFrom returns the validated membership of the request, if any.
func MemberFrom(ctx context.Context) (Member, bool) { return app.MemberFrom(ctx) }

// LockTenantTx takes the row lock of the company of ctx until the transaction of ctx ends,
// so another module can count and insert without racing (spec 0008). Take it after any
// network call and before locking rows of your own.
func (m *Module) LockTenantTx(ctx context.Context) error { return m.svc.LockTenantTx(ctx) }

// MemberIDsTx returns the user ids of the company's members (the sso module counts who lacks
// two-step sign-in, spec 0036).
func (m *Module) MemberIDsTx(ctx context.Context, tenantID uuid.UUID) ([]uuid.UUID, error) {
	return m.svc.MemberIDsTx(ctx, tenantID)
}

// RolesByUsersTx returns the role of each of ids that is a member of the company of ctx;
// people who are not members are absent from the map.
func (m *Module) RolesByUsersTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Role, error) {
	return m.svc.RolesByUsersTx(ctx, ids)
}

// SendInvitationArgs are the args of the invitation email job, exported so that the
// isolation suite can enqueue it with a mismatched company (spec 0005).
type SendInvitationArgs = tenancyjobs.SendInvitationArgs

// SendHealthAlertArgs are the args of the email about an inbox's health (spec 0023),
// exported for the isolation suite.
type SendHealthAlertArgs = tenancyjobs.SendHealthAlertArgs

// RateLimits are the rate limit policies of the module (spec 0004 §4 and §7).
func RateLimits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{
		app.PolicyCreatePerUser:   {Rate: 5, Period: 24 * time.Hour},
		app.PolicyInvitePerTenant: {Rate: 50, Period: time.Hour},
		app.PolicyInvitationIP:    {Rate: 20, Period: 15 * time.Minute},
		app.PolicySetupIP:         {Rate: 10, Period: 15 * time.Minute},
	}
}

// RateLimiter is the keyed limiter of the module's policies (*ratelimit.KeyedLimiter).
type RateLimiter = app.RateLimiter

// Deps are what the module needs from the process.
type Deps struct {
	Pool     *pgxpool.Pool
	Logger   *slog.Logger
	Auth     config.Auth
	Identity *identity.Module
	// TrustedProxies are the proxies whose X-Forwarded-For is believed.
	TrustedProxies []netip.Prefix
	// Limiter applies RateLimits().
	Limiter RateLimiter
	// LogKey is the HMAC key of client IPs in security logs (RATE_LIMIT_KEY).
	LogKey []byte
	// Jobs enqueues the invitation emails in the use case transaction (an insert-only
	// client in the api role). Required by the api and all roles.
	Jobs tenancyjobs.Inserter
	// Mail sends the invitation emails. Required by the worker and all roles.
	Mail mail.Sender
	// Clock defaults to the system clock.
	Clock clock.Clock
}

// Module wires the tenancy use cases and adapters.
type Module struct {
	svc  *app.Service
	deps Deps
}

// New builds the module.
func New(d Deps) *Module {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Limiter == nil {
		d.Limiter = ratelimit.NewKeyedLimiter(nil, nil, RateLimits(), d.Logger) // allows everything
	}
	svc := app.NewService(app.Deps{
		Tx:                    tx.NewRunner(d.Pool, d.Logger),
		Tenants:               postgres.Tenants{},
		Memberships:           postgres.Memberships{},
		CustomRoles:           postgres.CustomRoles{},
		Invitations:           postgres.Invitations{},
		Installation:          postgres.Installation{},
		Identity:              identityAdapter{m: d.Identity},
		Limiter:               d.Limiter,
		Enqueuer:              tenancyjobs.Enqueuer{Jobs: d.Jobs},
		Mailer:                tenancymail.Mailer{Sender: d.Mail},
		HealthEnqueuer:        tenancyjobs.Enqueuer{Jobs: d.Jobs},
		HealthMailer:          tenancymail.Mailer{Sender: d.Mail},
		Secrets:               randomSecrets{},
		Clock:                 d.Clock,
		IDs:                   id.Random{},
		Logger:                d.Logger,
		TenantCreationEnabled: d.Auth.TenantCreationEnabled,
		SetupSecret:           d.Auth.Secret,
		PublicURL:             strings.TrimSuffix(d.Auth.PublicOrigin(), "/"),
		LogKey:                d.LogKey,
	})
	return &Module{svc: svc, deps: d}
}

// DevTenantID is the fixed id of the development company ("Empresa demo").
var DevTenantID = app.DevTenantID

// ErrAdminNotFound is returned when omni tenant create names a user that does not exist.
var ErrAdminNotFound = app.ErrAdminNotFound

// LogSetupCodeIfPending writes the installation code and the /setup URL in a warning if
// the installation is not configured (api and all roles, at startup).
func (m *Module) LogSetupCodeIfPending(ctx context.Context) error {
	return m.svc.LogSetupCodeIfPending(ctx)
}

// EnsureDevTenant makes the development user admin of "Empresa demo" (development only;
// idempotent).
func (m *Module) EnsureDevTenant(ctx context.Context, devUserID uuid.UUID) error {
	return m.svc.EnsureDevTenant(ctx, devUserID)
}

// CLITenant is a company created with omni tenant create.
type CLITenant = app.CLIInput

// CreateTenantCLI creates a company whose admin is an existing user (omni tenant create).
// Errors: ErrAdminNotFound, a validation error with the invalid fields.
func (m *Module) CreateTenantCLI(ctx context.Context, in CLITenant) (uuid.UUID, error) {
	return m.svc.CreateTenantCLI(ctx, in)
}

// randomSecrets makes the 32 random bytes of invitation tokens with crypto/rand.
type randomSecrets struct{}

func (randomSecrets) New() ([]byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return b, nil
}

// HealthAlert is a change of a connection's health the administrators hear about by email.
type HealthAlert = app.HealthAlert

// Kinds of health alert emails.
const (
	HealthAlertProblem   = app.HealthAlertProblem
	HealthAlertRecovered = app.HealthAlertRecovered
	// HealthAlertWebhookPaused: an outgoing webhook was paused (spec 0043); the alert's inbox
	// fields name the webhook.
	HealthAlertWebhookPaused = app.HealthAlertWebhookPaused
)

// EnqueueHealthAlertsTx enqueues one health alert email per administrator of the company,
// in the transaction of ctx (spec 0023).
func (m *Module) EnqueueHealthAlertsTx(ctx context.Context, a HealthAlert) error {
	return m.svc.EnqueueHealthAlertsTx(ctx, a)
}

// AddWorkers registers the invitation email worker (worker and all roles).
func (m *Module) AddWorkers(ws *jobs.Workers) { tenancyjobs.AddWorkers(ws, m.svc) }

// Middleware puts the active company and the role in the context of each request after
// checking the membership. Mount it after authentication and CSRF.
func (m *Module) Middleware() func(http.Handler) http.Handler {
	return tenancyhttp.TenantMiddleware(m.svc, m.deps.Logger)
}

// Mount registers the tenancy HTTP routes on r.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(tenancyhttp.RequestInfo(m.deps.TrustedProxies))
		tenancyhttp.HandlerWithOptions(tenancyhttp.NewStrictHandlerWithOptions(
			tenancyhttp.NewServer(m.svc), nil, tenancyhttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.deps.Logger),
			}), tenancyhttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}
