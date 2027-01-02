// Package bootstrap is the composition root: it wires platform pieces and modules into
// one HTTP handler. It is the only package that knows every module.
package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/Olmedo1996/omni/internal/modules/ai"
	"github.com/Olmedo1996/omni/internal/modules/analytics"
	"github.com/Olmedo1996/omni/internal/modules/apikeys"
	"github.com/Olmedo1996/omni/internal/modules/assignments"
	"github.com/Olmedo1996/omni/internal/modules/attachments"
	"github.com/Olmedo1996/omni/internal/modules/attributes"
	"github.com/Olmedo1996/omni/internal/modules/audit"
	"github.com/Olmedo1996/omni/internal/modules/automations"
	"github.com/Olmedo1996/omni/internal/modules/calls"
	"github.com/Olmedo1996/omni/internal/modules/campaigns"
	"github.com/Olmedo1996/omni/internal/modules/catalog"
	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/email"
	"github.com/Olmedo1996/omni/internal/modules/channels/email/oauth"
	"github.com/Olmedo1996/omni/internal/modules/channels/meta"
	"github.com/Olmedo1996/omni/internal/modules/channels/meta/metajobs"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp"
	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/csat"
	"github.com/Olmedo1996/omni/internal/modules/deals"
	"github.com/Olmedo1996/omni/internal/modules/flows"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/modules/integrations/devprovider"
	"github.com/Olmedo1996/omni/internal/modules/knowledge"
	"github.com/Olmedo1996/omni/internal/modules/notifications"
	"github.com/Olmedo1996/omni/internal/modules/ops"
	"github.com/Olmedo1996/omni/internal/modules/privacy"
	"github.com/Olmedo1996/omni/internal/modules/realtime"
	"github.com/Olmedo1996/omni/internal/modules/replies"
	"github.com/Olmedo1996/omni/internal/modules/search"
	"github.com/Olmedo1996/omni/internal/modules/sla"
	"github.com/Olmedo1996/omni/internal/modules/sso"
	"github.com/Olmedo1996/omni/internal/modules/teams"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/modules/views"
	"github.com/Olmedo1996/omni/internal/modules/webchat"
	outhooks "github.com/Olmedo1996/omni/internal/modules/webhooks"
	paudit "github.com/Olmedo1996/omni/internal/platform/audit"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/csrf"
	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/httpx/health"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/mail"
	"github.com/Olmedo1996/omni/internal/platform/observability"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
)

// Infra are the shared clients the API needs.
type Infra struct {
	// Valkey holds the rate limit counters; nil disables the rate limits (development
	// without VALKEY_URL).
	Valkey *redis.Client
	// Jobs enqueues jobs in the use case transactions (insert-only in the api role).
	Jobs *jobs.Client
	// Providers are channel providers to register besides the built in ones: the
	// channels of later specs, and fakes in tests (spec 0008).
	Providers []integrations.Provider
}

// Build returns the API handler for cfg. In development it creates or completes the
// development user (dev@omni.local, DEV_USER_PASSWORD), admin of "Empresa demo". If no
// company exists yet it logs the installation code of /setup (spec 0004).
func Build(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, infra Infra, logger *slog.Logger) (http.Handler, error) {
	rdb := infra.Valkey
	limiter := ratelimit.NewKeyedLimiter(rdb, cfg.RateLimitKey, rateLimits(), logger)
	paudit.KeepFullIP(cfg.Audit.FullIP)
	adt := audit.New(audit.Deps{Pool: pool, Logger: logger, Limiter: limiter, RetentionDays: cfg.Audit.RetentionDays})
	deps := identity.Deps{
		Pool: pool, Logger: logger, Auth: cfg.Auth, TrustedProxies: cfg.TrustedProxies, LogKey: cfg.RateLimitKey,
		Limiter: limiter,
	}
	if cfg.Keyring != nil {
		deps.Keyring = cfg.Keyring
	}
	if infra.Jobs != nil {
		deps.Jobs = infra.Jobs
	}
	ident := identity.New(deps)
	tdeps := tenancy.Deps{
		Pool: pool, Logger: logger, Auth: cfg.Auth, Identity: ident, TrustedProxies: cfg.TrustedProxies,
		LogKey: cfg.RateLimitKey, Limiter: limiter,
	}
	if infra.Jobs != nil {
		tdeps.Jobs = infra.Jobs
	}
	ten := tenancy.New(tdeps)
	keys := apikeys.New(apikeys.Deps{Pool: pool, Logger: logger, Identity: ident, Limiter: limiter})
	if cfg.IsDevelopment() {
		devID, err := ident.EnsureDevUser(ctx)
		if err != nil {
			return nil, fmt.Errorf("bootstrap: %w", err)
		}
		if err := ten.EnsureDevTenant(ctx, devID); err != nil {
			return nil, fmt.Errorf("bootstrap: %w", err)
		}
		logger.InfoContext(ctx, "development user ready", slog.String("email", identity.DevUserEmail))
	}
	if err := ten.LogSetupCodeIfPending(ctx); err != nil {
		return nil, fmt.Errorf("bootstrap: %w", err)
	}
	integ, err := buildIntegrations(cfg, pool, infra, logger)
	if err != nil {
		return nil, err
	}
	inb := inboxes.New(inboxes.Deps{
		Pool: pool, Logger: logger, Tenancy: ten, Identity: ident, Integrations: integ, Limiter: limiter,
	})
	if cfg.Email.Enabled {
		inb.UseEmailOAuth(emailOAuthApps{providers: emailOAuthProviders(cfg)}, cfg.Auth.PublicOrigin())
	}
	con := contacts.New(contacts.Deps{
		Pool: pool, Logger: logger, Identity: ident, Limiter: limiter,
		Connections: contactConnections{integrations: integ, inboxes: inb}, CursorSecret: cfg.Auth.Secret,
	})
	tms := teams.New(teams.Deps{Pool: pool, Logger: logger, Tenancy: ten, Identity: ident})
	sign := newSSO(cfg, pool, logger, ident, ten, limiter)
	ident.SetSignupGuard(sign.SignupNeedsSSO)
	ident.SetMFAPolicy(sign.MFARequiredBy)
	att, err := buildAttachments(cfg, pool, infra.Jobs, logger)
	if err != nil {
		return nil, err
	}
	dl := deliverers(cfg, integ, att)
	conv := conversations.New(conversations.Deps{
		Pool: pool, Logger: logger, Inboxes: conversationInboxes{inboxes: inb, integrations: integ, identity: ident}, Contacts: conversationContacts{contacts: con, integrations: integ},
		Teams: tms, Jobs: conversationJobs(infra.Jobs), Deliverer: dl, Reactor: dl, Changer: dl, Publisher: conversationPublisher{},
		Channels: conversationChannels{integrations: integ},
	})
	rep := replies.New(replies.Deps{
		Pool: pool, Logger: logger, Tenancy: ten, Identity: ident, Teams: tms, Contacts: con, Inboxes: inb, Conversations: conv,
	})
	conv.UseMacros(rep.BulkMacros())
	attr := attributes.New(attributes.Deps{
		Pool: pool, Logger: logger, Tenancy: ten, Values: attributeValues{contacts: con, conversations: conv, inboxes: inb}, Jobs: jobsInserter(infra.Jobs),
	})
	con.UseAttributes(attr.Checker(), attr.Types())
	if infra.Jobs != nil {
		con.UseJobs(infra.Jobs) // spec 0065: the merges omni makes on its own
	}
	vws := views.New(views.Deps{Pool: pool, Logger: logger, Tenancy: ten, Limiter: limiter})
	aim := ai.New(ai.Deps{
		Pool: pool, Logger: logger, Tenancy: ten, Conversations: conv, Contacts: con, Keyring: cfg.Keyring,
		AllowPrivateNetwork: cfg.AI.AllowPrivateNetwork, Timeout: cfg.AI.Timeout,
	})
	// The knowledge base (spec 0041) uses the embeddings of the AI module, whose suggested
	// replies read it back.
	kb := knowledge.New(knowledge.Deps{
		Pool: pool, Logger: logger, AI: aim, Jobs: knowledgeJobs(infra.Jobs), AllowPrivateNetwork: cfg.AI.AllowPrivateNetwork,
		ReaderKey: cfg.RateLimitKey,
	})
	aim.UseKnowledge(kb.ForAI())
	aim.UseAssistant(conv, aiJobs(infra.Jobs))                   // spec 0048: the assistant that answers customers
	aim.UseTeams(tms)                                            // spec 0064: the teams it may hand over to
	aim.UseTone(conv, aiJobs(infra.Jobs))                        // spec 0058: the customer's tone
	aim.UseMemories(conv, con, attr.Types(), aiJobs(infra.Jobs)) // spec 0064: what the AI remembers of contacts
	aim.UseFiles(att, conv, aiJobs(infra.Jobs))                  // spec 0054: the transcription of audios
	conv.UseAttributes(attr.Checker(), attr.Types(), limiter)
	srch := search.New(search.Deps{Pool: pool, Logger: logger, Inboxes: inb, Limiter: limiter, Timeout: cfg.SearchTimeout})
	rpt := analytics.New(analytics.Deps{Pool: pool, Logger: logger, Limiter: limiter})
	aut := automations.New(automations.Deps{
		Pool: pool, Logger: logger, Jobs: automationJobs(infra.Jobs), Tenancy: ten, Identity: ident, Teams: tms,
		Contacts: con, Inboxes: inb, Integrations: integ, Conversations: conv,
	})
	// Satisfaction surveys (spec 0042): a resolution queues its survey before rules hear it.
	csm := csat.New(csat.Deps{Pool: pool, Logger: logger, Conversations: conv, Jobs: csatJobs(infra.Jobs),
		PublicURL: cfg.Auth.PublicOrigin()})
	conv.UseAutomator(csm.Automator(aut.Automator()))
	// Campaigns (spec 0059): opt-out and opt-in words heard in the messages stored here.
	cmp := campaigns.New(campaigns.Deps{Pool: pool, Logger: logger, Contacts: con, Conversations: conv, Jobs: campaignJobs(infra.Jobs),
		PublicURL: cfg.Auth.PublicOrigin()})
	conv.UseConsent(cmp.Consent())
	// Flows (spec 0063): a rule starts one in a conversation, which then waits for it.
	flw := flows.New(flows.Deps{Pool: pool, Logger: logger, Conversations: conv, Contacts: con, Automations: aut, Teams: tms, Tenancy: ten,
		Jobs: flowJobs(infra.Jobs)})
	conv.UseFlows(flw.Attention())
	aut.UseFlows(flw.Directory())
	// Sales pipeline (spec 0060): pipelines, stages and deals of the contacts.
	dls := deals.New(deals.Deps{Pool: pool, Logger: logger})
	// Outgoing webhooks (spec 0043): conversations, contacts and ratings publish their events
	// in the transaction of each change.
	whk := newWebhooks(cfg, pool, logger, infra.Jobs, ten, inb)
	// Spec 0067: the catalog and the orders a conversation sends.
	ctl := catalog.New(catalog.Deps{Pool: pool, Logger: logger, Conversations: conv, Contacts: con, Webhooks: whk.Publisher(),
		Keyring: cfg.Keyring, PublicBaseURL: cfg.WebhookBaseURL(),
		MercadoPagoBaseURL: cfg.Payments.MercadoPagoBaseURL, StripeBaseURL: cfg.Payments.StripeBaseURL,
		BancardBaseURL: cfg.Payments.BancardBaseURL, PagoparBaseURL: cfg.Payments.PagoparBaseURL,
		DlocalGoBaseURL: cfg.Payments.DlocalGoBaseURL})
	wireWebhooks(whk, conv, con, csm)
	// Spec 0077: deals publish their webhooks and tell the rules of their stage changes.
	dls.UseWebhooks(whk.Publisher())
	dls.UseAutomator(aut.Deals())
	aut.UseClassifier(aim) // spec 0040: the ai_classify action
	slas := wireSLA(pool, logger, aut, conv)
	wireAttachments(att, conv, integ, cfg)
	asg := assignments.New(assignments.Deps{
		Pool: pool, Logger: logger, Conversations: conv, Inboxes: inb, Teams: tms, Jobs: assignmentJobs(infra.Jobs),
	})
	conv.UseAssigner(asg)
	inb.UseAssignment(asg)
	wc := webchat.New(webchat.Deps{
		Pool: pool, Logger: logger, Integrations: integ, Inboxes: inb, Contacts: con, Conversations: conv,
		Identity: ident, Assignments: asg, Files: att,
	})
	dl[webchat.Key] = wc.Deliverer()
	wc.UseSurveys(csm.Widget()) // spec 0079: the survey as a card in the chat
	kb.UseWidgets(helpWidgets{webchat: wc})
	conv.UseVisitors(wc.Visitors())
	// Spec 0064 §4.3: the assistant's external actions, with the customer's identity on the
	// channel and the limit of calls of each company.
	aim.UseExternal(aiIdentities{conversations: conv, inboxes: inb, integrations: integ, contacts: con, webchat: wc}, limiter, cfg.AI.ActionsAllowPrivateNetwork)
	con.UseMergeParts(contactMergeConversations{conversations: conv, inboxes: inb}, contactMergeVisitors{webchat: wc})
	pusher, err := notificationPusher(cfg)
	if err != nil {
		return nil, err
	}
	ntf := buildNotifications(cfg, pool, infra.Jobs, logger, notificationModules{
		conversations: conv, contacts: con, inboxes: inb, tenancy: ten, identity: ident,
	}, nil, pusher)
	rt := realtime.New(realtime.Deps{
		Pool: pool, Logger: logger, Access: realtimeAccess{tenancy: ten, inboxes: inb}, PublicOrigin: cfg.Auth.PublicOrigin(),
		Presence: asg, VisitorPresence: wc,
	})
	go rt.Run(ctx) // ends with the process context
	// WhatsApp calls (spec 0069): a call rings the agents of its inbox who take calls.
	cls := newCalls(cfg, pool, logger, infra.Jobs, callModules{conversations: conv, contacts: con, inboxes: inb,
		integrations: integ, assignments: asg, automations: aut, attachments: att, ai: aim})
	chn := channels.New(channels.Deps{
		Pool: pool, Logger: logger, Jobs: jobsInserter(infra.Jobs), Resolver: channelResolver{integrations: integ},
		Contacts: channelContacts{contacts: con}, Sink: conversationSink{conversations: conv, inboxes: inb, attachments: att, integrations: integ, metaJobs: metaJobs(cfg, infra.Jobs), calls: cls}, Limiter: limiter,
		Inboxes: channelInboxes{inboxes: inb},
	})
	integ.UseHealth(healthSignals{inboxes: inb, channels: chn}, healthAlerts{tenancy: ten})
	// Sensitive data (spec 0066): hidden before a receipt, a message, a memory or a reading
	// is stored, and before what a person writes reaches the AI.
	prv := privacy.New(privacy.Deps{Pool: pool, Logger: logger, Limiter: limiter})
	useRedactor(prv, chn, conv, aim, con)
	useReview(prv, chn, conv, aim, infra.Jobs) // spec 0066 §4.6: the review of the history
	prv.UseRetention(conv)                     // spec 0085: the preview of the retention counts there
	conv.UseReceipts(chn)                      // spec 0066 §4.5: a text hidden by hand leaves the receipts too
	if cfg.SimulatorEnabled {
		if err := chn.RegisterAdapter(simulator.New()); err != nil {
			return nil, fmt.Errorf("bootstrap: %w", err)
		}
	}
	if cfg.WhatsApp.Enabled {
		if err := chn.RegisterAdapter(whatsapp.Adapter{}); err != nil {
			return nil, fmt.Errorf("bootstrap: %w", err)
		}
	}
	if cfg.Telegram.Enabled {
		if err := chn.RegisterAdapter(telegram.Adapter{}); err != nil {
			return nil, fmt.Errorf("bootstrap: %w", err)
		}
	}
	for _, c := range metaChannels(cfg) {
		if err := chn.RegisterAdapter(meta.Adapter{Channel: c}); err != nil {
			return nil, fmt.Errorf("bootstrap: %w", err)
		}
	}
	ping := func(ctx context.Context) error { return db.Ping(ctx, pool) }
	var rateLimit func(http.Handler) http.Handler
	if rdb != nil && cfg.RateLimitIPPerMinute > 0 {
		ipLimiter := ratelimit.NewIPLimiter(rdb, cfg.RateLimitKey, "ip", cfg.RateLimitIPPerMinute)
		rateLimit = httpx.RateLimit(ipLimiter, "ip", cfg.TrustedProxies, logger)
	}
	// Channel webhooks and the payment notices of spec 0067 share the per-IP limit.
	webhooks := func(r chi.Router) {
		chn.Mount(r)
		ctl.MountPublic(r)
	}
	if rdb != nil && cfg.RateLimitWebhookIPPerMinute > 0 {
		webhookLimiter := ratelimit.NewIPLimiter(rdb, cfg.RateLimitKey, "webhook_ip", cfg.RateLimitWebhookIPPerMinute)
		webhooks = limitedMount(webhooks, httpx.RateLimit(webhookLimiter, "webhook_ip", cfg.TrustedProxies, logger))
	}
	protect := csrf.Protect(cfg.Auth.Secret, cfg.Auth.PublicOrigin(), PublicAuthRoute, logger)
	return NewRouter(logger, ping, API{
		// Spec 0043: a company API key first, then the session cookie.
		Authn:     auth.First{keys.Authenticator(), ident.Authenticator()},
		RateLimit: rateLimit,
		AfterAuth: []func(http.Handler) http.Handler{ident.ClearInvalidSessionCookies, keys.Gate(), httpx.ClientInfo(cfg.TrustedProxies)},
		CSRF:      protect,
		AfterCSRF: []func(http.Handler) http.Handler{ten.Middleware(), sign.Middleware()},
		// Webhooks of providers: no session, no CSRF, no per-IP limit (a provider or the
		// simulator sends many from one address); the token, the signature, the limit per
		// connection and a generous limit per IP (it caps token probing) protect them.
		Public: []func(chi.Router){webhooks, att.SharedRoutes(limiter, cfg.TrustedProxies), widgetRoutes(cfg, wc, rt, att, limiter), csm.Public(limiter, cfg.TrustedProxies), cmp.Public(limiter, cfg.TrustedProxies),
			kb.Public(knowledge.PublicOptions{
				Limiter: limiter, TrustedProxies: cfg.TrustedProxies, PublicURL: cfg.Auth.PublicOrigin(), WidgetOrigin: cfg.Widget.Origin(),
			})},
	}, ident.Mount, ten.Mount, keys.Mount, adt.Mount, inb.Mount, chn.MountAPI, con.Mount, conv.Mount, tms.Mount, rep.Mount, attr.Mount, vws.Mount, prv.Mount, aim.Mount, kb.Mount, aut.Mount, flw.Mount, srch.Mount, rpt.Mount, slas.Mount, csm.Mount, cmp.Mount, dls.Mount, ctl.Mount, cls.Mount, whk.Mount, asg.Mount, wc.Panel(cfg.Widget.Origin()), sign.Mount, rt.Mount, ntf.Mount,
		att.Routes(attachmentAccess{conversations: conv}, limiter, cfg.Storage.MapTilesURL)), nil
}

// newSSO builds the company sign-in module (spec 0022). A nil keyring or limiter stays a
// nil interface, so the module sees "not configured" and not a nil pointer.
func newSSO(cfg config.Config, pool *pgxpool.Pool, logger *slog.Logger, ident *identity.Module, ten *tenancy.Module, limiter *ratelimit.KeyedLimiter) *sso.Module {
	d := sso.Deps{
		Pool: pool, Logger: logger, Identity: ident, Tenancy: ten, PublicURL: cfg.Auth.PublicOrigin(),
		Enabled: cfg.SSO.Enabled, Development: cfg.IsDevelopment() || (cfg.SSO.DevelopmentRules && cfg.Env != config.Production), AllowPrivateNetwork: cfg.SSO.AllowPrivateNetwork,
	}
	if cfg.Keyring != nil {
		d.Keyring = cfg.Keyring
	}
	if limiter != nil {
		d.Limiter = limiter
	}
	return sso.New(d)
}

// buildIntegrations creates the integrations module and registers the providers. The
// development fake (dev_fake) is registered outside production only, so a production
// process cannot connect a fake account; until a channel spec (0009 onward) adds real
// providers, production has none. The registry is closed before serving requests.
func buildIntegrations(cfg config.Config, pool *pgxpool.Pool, infra Infra, logger *slog.Logger) (*integrations.Module, error) {
	m := integrations.New(integrations.Deps{
		Pool: pool, Logger: logger, Keyring: cfg.Keyring, PublicURL: cfg.WebhookBaseURL(),
		Cache: providerCache(infra.Valkey), Jobs: integrationJobs(infra.Jobs),
	})
	if cfg.Env != config.Production {
		if err := devprovider.Register(m); err != nil {
			return nil, fmt.Errorf("bootstrap: %w", err)
		}
	}
	if cfg.SimulatorEnabled {
		if err := simulator.Register(m); err != nil {
			return nil, fmt.Errorf("bootstrap: %w", err)
		}
	}
	if cfg.WhatsApp.Enabled {
		if err := m.Register(whatsapp.Provider{Graph: graphClient(cfg)}); err != nil {
			return nil, fmt.Errorf("bootstrap: %w", err)
		}
	}
	if cfg.Telegram.Enabled {
		if err := m.Register(telegram.Provider{API: telegramClient(cfg)}); err != nil {
			return nil, fmt.Errorf("bootstrap: %w", err)
		}
	}
	for _, c := range metaChannels(cfg) {
		if err := m.Register(meta.Provider{Channel: c, Client: metaClient(cfg), Renew: m}); err != nil {
			return nil, fmt.Errorf("bootstrap: %w", err)
		}
	}
	if cfg.Email.Enabled {
		ps := emailOAuthProviders(cfg)
		if err := m.Register(email.Provider{Net: emailNetwork(cfg), OAuth: oauth.Servers(ps), Tokens: newEmailTokens(cfg, m)}); err != nil {
			return nil, fmt.Errorf("bootstrap: %w", err)
		}
	}
	// The web widget calls no provider (spec 0028), so it is always on.
	if err := m.Register(webchat.Provider{}); err != nil {
		return nil, fmt.Errorf("bootstrap: %w", err)
	}
	for _, p := range infra.Providers {
		if err := m.Register(p); err != nil {
			return nil, fmt.Errorf("bootstrap: %w", err)
		}
	}
	m.Freeze()
	return m, nil
}

// graphClient is the Cloud API client of the installation (one Graph API version).
func graphClient(cfg config.Config) *whatsapp.Client {
	return whatsapp.NewClient(cfg.WhatsApp.GraphBaseURL, cfg.WhatsApp.GraphAPIVersion)
}

// deliverers are the outbound adapters of the enabled providers, by provider key.
func deliverers(cfg config.Config, integ *integrations.Module, att *attachments.Module) providerDeliverer {
	d := providerDeliverer{}
	if cfg.SimulatorEnabled {
		d[simulator.Key] = simulatorDeliverer{}
	}
	if cfg.WhatsApp.Enabled {
		d[whatsapp.Key] = whatsappDeliverer{integrations: integ, graph: graphClient(cfg), files: att}
	}
	if cfg.Telegram.Enabled {
		d[telegram.Key] = telegramDeliverer{integrations: integ, api: telegramClient(cfg), files: att}
	}
	for _, c := range metaChannels(cfg) {
		d[c] = metaDeliverer{channel: c, integrations: integ, client: metaClient(cfg), files: att}
	}
	if cfg.Email.Enabled {
		d[email.Key] = emailDeliverer{integrations: integ, net: emailNetwork(cfg), files: att, tokens: newEmailTokens(cfg, integ)}
	}
	return d
}

// widgetRoutes are the public routes of the web chat widget (spec 0028): its API, its
// visitor socket and its files. Without WIDGET_PUBLIC_URL the widget is not served.
func widgetRoutes(cfg config.Config, wc *webchat.Module, rt *realtime.Module, att *attachments.Module, limiter *ratelimit.KeyedLimiter) func(chi.Router) {
	origin := cfg.Widget.Origin()
	if origin == "" {
		return func(chi.Router) {}
	}
	return wc.Public(webchat.PublicDeps{
		Origin: origin, AssetsDir: cfg.Widget.AssetsDir, Limiter: limiter, TrustedProxies: cfg.TrustedProxies,
		Files: widgetFiles{attachments: att},
	}, rt.VisitorHandler(wc.VisitorAuth(), origin))
}

// rateLimits are the policies of every module, for one keyed limiter.
func rateLimits() map[string]ratelimit.Limit {
	all := identity.RateLimits()
	for _, m := range []map[string]ratelimit.Limit{tenancy.RateLimits(), inboxes.RateLimits(), contacts.RateLimits(), ai.RateLimits(), attributes.RateLimits(), views.RateLimits(), privacy.RateLimits(), channels.RateLimits(), sso.RateLimits(), webchat.RateLimits(), attachments.RateLimits(), search.RateLimits(), analytics.RateLimits(), apikeys.RateLimits(), audit.RateLimits(), csat.RateLimits(), knowledge.RateLimits(), campaigns.RateLimits()} {
		for k, v := range m {
			all[k] = v
		}
	}
	return all
}

// publicAuthRoutes work without a session (sign-up, login, the email links, the
// invitation page, the first-admin setup): the CSRF check only verifies their Origin. An
// explicit list, not a prefix, so a new route under /api/v1/auth/ or /api/v1/invitations/
// (logout, accepting with a session…) keeps the full check unless added here.
// TestPublicAuthRoute_CoversTheContract fails when the contract gains such a route.
var publicAuthRoutes = map[string]bool{
	"/api/v1/auth/signup":                    true,
	"/api/v1/auth/email-verification":        true,
	"/api/v1/auth/email-verification/resend": true,
	"/api/v1/auth/login":                     true,
	"/api/v1/auth/login/mfa":                 true, // spec 0036: the second step
	"/api/v1/auth/login/mfa/enroll":          true,
	// Spec 0046: signing in with a passkey.
	"/api/v1/auth/passkey":         true,
	"/api/v1/auth/passkey/options": true,
	"/api/v1/auth/password/forgot": true,
	"/api/v1/auth/password/reset":  true,
	// Spec 0004: the invitation page without a session and the first-admin setup.
	"/api/v1/invitations/preview":    true,
	"/api/v1/invitations/accept-new": true,
	"/api/v1/setup":                  true,
	// Spec 0022: finding the single sign-on of a work email.
	"/api/v1/auth/sso/discover": true,
}

// PublicAuthRoute reports whether r is a POST to one of publicAuthRoutes.
func PublicAuthRoute(r *http.Request) bool {
	return r.Method == http.MethodPost && publicAuthRoutes[r.URL.Path]
}

// Workers returns the jobs configuration of the worker and all roles: the workers and
// periodic jobs of every module, on the default queues. identity and tenancy send their
// emails with SMTP (cfg.SMTP).
func Workers(cfg config.Config, pool *pgxpool.Pool, logger *slog.Logger) (jobs.Config, error) {
	paudit.KeepFullIP(cfg.Audit.FullIP)
	sender, err := mail.NewSMTPSender(cfg.SMTP)
	if err != nil {
		return jobs.Config{}, fmt.Errorf("bootstrap: %w", err)
	}
	// The health checks (spec 0023) enqueue jobs from inside jobs: an insert-only client.
	inserter, err := jobs.New(pool, jobs.Config{Logger: logger})
	if err != nil {
		return jobs.Config{}, fmt.Errorf("bootstrap: %w", err)
	}
	ws := jobs.NewWorkers()
	identDeps := identity.Deps{Pool: pool, Logger: logger, Auth: cfg.Auth, LogKey: cfg.RateLimitKey, Mail: sender}
	if cfg.Keyring != nil {
		identDeps.Keyring = cfg.Keyring // re-seals two-step secrets of old keys (spec 0036)
	}
	ident := identity.New(identDeps)
	ident.AddWorkers(ws)
	ten := tenancy.New(tenancy.Deps{Pool: pool, Logger: logger, Auth: cfg.Auth, Identity: ident, LogKey: cfg.RateLimitKey, Mail: sender, Jobs: inserter})
	ten.AddWorkers(ws)
	integ, err := buildIntegrations(cfg, pool, Infra{Jobs: inserter}, logger)
	if err != nil {
		return jobs.Config{}, err
	}
	inb := inboxes.New(inboxes.Deps{Pool: pool, Logger: logger, Tenancy: ten, Identity: ident, Integrations: integ})
	inb.AddWorkers(ws) // spec 0044: the daily purge of mailbox sign-in attempts
	con := contacts.New(contacts.Deps{
		Pool: pool, Logger: logger, Identity: ident,
		Connections: contactConnections{integrations: integ, inboxes: inb}, CursorSecret: cfg.Auth.Secret,
	})
	tms := teams.New(teams.Deps{Pool: pool, Logger: logger, Tenancy: ten, Identity: ident})
	att, err := buildAttachments(cfg, pool, inserter, logger)
	if err != nil {
		return jobs.Config{}, err
	}
	dl := deliverers(cfg, integ, att)
	conv := conversations.New(conversations.Deps{
		Pool: pool, Logger: logger, Inboxes: conversationInboxes{inboxes: inb, integrations: integ, identity: ident}, Contacts: conversationContacts{contacts: con, integrations: integ},
		// Channels: the receipts processed here need each provider's download limit (spec 0029).
		// Jobs: automation rules (spec 0031) send messages from here, queued for delivery.
		Teams: tms, Jobs: conversationJobs(inserter), Deliverer: dl, Reactor: dl, Changer: dl, Publisher: conversationPublisher{}, Channels: conversationChannels{integrations: integ},
	})
	conv.AddWorkers(ws)
	// Spec 0083: the scheduled messages go from here, as the people who wrote them.
	conv.UseActAs(ten.ActAs)
	// Attachments (spec 0029): the downloads of customers' files and the sweep of uploads
	// never sent; incoming files are recorded by the receipts processed here.
	wireAttachments(att, conv, integ, cfg)
	att.AddWorkers(ws)
	// Automatic assignment (spec 0027): the job, the sweep, and the triggers of the incoming
	// messages and inbox changes processed here.
	asg := assignments.New(assignments.Deps{
		Pool: pool, Logger: logger, Conversations: conv, Inboxes: inb, Teams: tms, Jobs: inserter,
	})
	conv.UseAssigner(asg)
	inb.UseAssignment(asg)
	asg.AddWorkers(ws)
	// The web widget (spec 0028): its deliveries schedule the email notice, sent here.
	wc := webchat.New(webchat.Deps{
		Pool: pool, Logger: logger, Integrations: integ, Inboxes: inb, Contacts: con, Conversations: conv,
		Identity: ident, Assignments: asg, Jobs: inserter, Mail: sender,
	})
	dl[webchat.Key] = wc.Deliverer()
	wc.AddWorkers(ws)
	// Spec 0065: the merges omni makes on its own run here and move what the API's merges move.
	con.UseMergeParts(contactMergeConversations{conversations: conv, inboxes: inb}, contactMergeVisitors{webchat: wc})
	// Notifications (spec 0030): the fan-out of what happened in conversations, the delayed
	// email and the browser push.
	pusher, err := notificationPusher(cfg)
	if err != nil {
		return jobs.Config{}, err
	}
	buildNotifications(cfg, pool, inserter, logger, notificationModules{
		conversations: conv, contacts: con, inboxes: inb, tenancy: ten, identity: ident,
	}, notifications.NewMailer(sender), pusher).AddWorkers(ws)
	newSSO(cfg, pool, logger, ident, ten, nil).AddWorkers(ws)
	replies.New(replies.Deps{Pool: pool, Logger: logger}).AddWorkers(ws) // the purge needs only the database
	con.AddWorkers(ws)                                                   // spec 0037: the daily purge of merge undo data
	con.UseJobs(inserter)                                                // spec 0065: the merges omni makes on its own
	// AI (spec 0040): the daily purge of old usage, the classifications of rules below, and the
	// embeddings of the knowledge base (spec 0041), whose jobs cut sources into pieces, fetch
	// pages and embed the pieces.
	aiw := ai.New(ai.Deps{
		Pool: pool, Logger: logger, Tenancy: ten, Conversations: conv, Contacts: con, Keyring: cfg.Keyring,
		AllowPrivateNetwork: cfg.AI.AllowPrivateNetwork, Timeout: cfg.AI.Timeout,
	})
	aiw.AddWorkers(ws)
	kbw := knowledge.New(knowledge.Deps{
		Pool: pool, Logger: logger, AI: aiw, Jobs: inserter, AllowPrivateNetwork: cfg.AI.AllowPrivateNetwork,
	})
	kbw.AddWorkers(ws)
	// The assistant (spec 0048) answers here, with the knowledge base; conversations
	// processed here hand it messages too.
	aiw.UseKnowledge(kbw.ForAI())
	aiw.UseAssistant(conv, aiJobs(inserter))
	aiw.UseTeams(tms)
	aiw.UseExternal(aiIdentities{conversations: conv, inboxes: inb, integrations: integ, contacts: con, webchat: wc}, workerLimiter(cfg, logger), cfg.AI.ActionsAllowPrivateNetwork)
	aiw.UseTone(conv, aiJobs(inserter)) // spec 0058: the tone of the messages received here
	// Spec 0054: the audios downloaded here are transcribed, and the transcriptions run here.
	aiw.UseFiles(att, conv, aiJobs(inserter))
	// Custom attributes (spec 0038): the cleaning of the values of deleted attributes, and
	// the attributes required to resolve (spec 0053), which rules and macros run here respect.
	attrw := attributes.New(attributes.Deps{
		Pool: pool, Logger: logger, Tenancy: ten, Values: attributeValues{contacts: con, conversations: conv, inboxes: inb},
	})
	attrw.AddWorkers(ws)
	conv.UseAttributes(attrw.Checker(), attrw.Types(), nil)
	// Spec 0064: what the AI remembers of contacts; resolutions processed here queue the
	// memory job, and the assistant answering here reads the memories.
	aiw.UseMemories(conv, con, attrw.Types(), aiJobs(inserter))
	// Automation rules (spec 0031): the evaluation of each event and the purge of the
	// history; the changes of the conversations processed here queue evaluations too.
	aut := automations.New(automations.Deps{
		Pool: pool, Logger: logger, Jobs: inserter, Tenancy: ten, Identity: ident, Teams: tms,
		Contacts: con, Inboxes: inb, Integrations: integ, Conversations: conv,
	})
	// Satisfaction surveys (spec 0042): resolutions processed here queue surveys too, and the
	// jobs send them and purge the unanswered ones.
	csw := csat.New(csat.Deps{Pool: pool, Logger: logger, Conversations: conv, Jobs: csatJobs(inserter),
		PublicURL: cfg.Auth.PublicOrigin()})
	conv.UseAutomator(csw.Automator(aut.Automator()))
	csw.AddWorkers(ws)
	// Campaigns (spec 0059): the tick, the advance of each campaign, its sends and the replies
	// to opt-out words; words heard in the messages stored here change consent too.
	cmw := campaigns.New(campaigns.Deps{Pool: pool, Logger: logger, Contacts: con, Conversations: conv, Jobs: campaignJobs(inserter),
		PublicURL: cfg.Auth.PublicOrigin()})
	conv.UseConsent(cmw.Consent())
	cmw.AddWorkers(ws)
	// Flows (spec 0063): the advance of each run, the sweep of runs whose time came and the
	// purge; rules evaluated here start flows too.
	flww := flows.New(flows.Deps{Pool: pool, Logger: logger, Conversations: conv, Contacts: con, Automations: aut, Teams: tms, Tenancy: ten,
		Jobs: flowJobs(inserter)})
	conv.UseFlows(flww.Attention())
	aut.UseFlows(flww.Directory())
	flww.AddWorkers(ws)
	// Outgoing webhooks (spec 0043): changes processed here publish events too, and the jobs
	// send the deliveries, retry them and purge the old ones.
	whw := newWebhooks(cfg, pool, logger, inserter, ten, inb)
	wireWebhooks(whw, conv, con, csw)
	whw.AddWorkers(ws)
	// Spec 0078: the sweep that expires the sent orders whose payment link's time is over, and
	// closes the links at the providers.
	catalog.New(catalog.Deps{Pool: pool, Logger: logger, Conversations: conv, Contacts: con, Webhooks: whw.Publisher(),
		Keyring: cfg.Keyring, PublicBaseURL: cfg.WebhookBaseURL(),
		MercadoPagoBaseURL: cfg.Payments.MercadoPagoBaseURL, StripeBaseURL: cfg.Payments.StripeBaseURL,
		BancardBaseURL: cfg.Payments.BancardBaseURL, PagoparBaseURL: cfg.Payments.PagoparBaseURL,
		DlocalGoBaseURL: cfg.Payments.DlocalGoBaseURL}).AddWorkers(ws)
	aut.UseClassifier(aiw) // spec 0040: the AI classification job of rules
	aut.AddWorkers(ws)
	// Reports (spec 0033): the rollup recomputes the daily aggregates, with the business
	// hours of each inbox.
	analytics.New(analytics.Deps{Pool: pool, Logger: logger, Hours: aut}).AddWorkers(ws)
	// SLA (spec 0034): the check of deadlines, which records misses, notifies and lets rules
	// react; rules evaluated here apply policies too.
	wireSLA(pool, logger, aut, conv).AddWorkers(ws)
	// Jobs: the pull of a mailbox (spec 0035) stores receipts and queues their processing.
	// WhatsApp calls (spec 0069): the provider actions, the missed-call messages and the sweep;
	// the call notices of the receipts processed here ring the agents.
	clw := newCalls(cfg, pool, logger, inserter, callModules{conversations: conv, contacts: con, inboxes: inb,
		integrations: integ, assignments: asg, automations: aut, attachments: att, ai: aiw})
	clw.AddWorkers(ws)
	chn := channels.New(channels.Deps{
		Pool: pool, Logger: logger, Contacts: channelContacts{contacts: con}, Jobs: jobsInserter(inserter),
		Sink: conversationSink{conversations: conv, inboxes: inb, attachments: att, integrations: integ, metaJobs: metaJobs(cfg, inserter), calls: clw},
	})
	// Sensitive data (spec 0066): pulled mail, the messages, memories and readings stored here.
	prvw := privacy.New(privacy.Deps{Pool: pool, Logger: logger})
	useRedactor(prvw, chn, conv, aiw, con)
	useReview(prvw, chn, conv, aiw, inserter)
	prvw.UseRetention(conv) // spec 0085: the daily retention deletes through conversations
	prvw.AddWorkers(ws)     // spec 0066 §4.6: the review of the history, batch by batch
	if len(metaChannels(cfg)) > 0 {
		// Spec 0051: the name of a new Messenger or Instagram contact, read from Meta.
		metajobs.AddWorkers(ws, newMetaProfiles(pool, logger, integ, con, cfg))
	}
	if err := wirePull(cfg, chn, integ, jobsInserter(inserter)); err != nil {
		return jobs.Config{}, fmt.Errorf("bootstrap: %w", err)
	}
	chn.AddWorkers(ws)
	integ.UseHealth(healthSignals{inboxes: inb, channels: chn}, healthAlerts{tenancy: ten})
	integ.AddWorkers(ws)
	// Audit log (spec 0050): the daily retention purge.
	audit.New(audit.Deps{Pool: pool, Logger: logger, RetentionDays: cfg.Audit.RetentionDays}).AddWorkers(ws)
	// Operator checks (spec 0047): jobs, WAL archive and backups, with an email to
	// OPS_ALERT_EMAIL when one changes.
	ops.New(ops.Deps{
		Pool: pool, Logger: logger, Jobs: opsJobs(inserter), Mail: sender,
		AlertEmail: cfg.Ops.AlertEmail, AlertLocale: cfg.Ops.AlertLocale,
	}).AddWorkers(ws)
	periodic := slices.Concat(identity.PeriodicJobs(), channels.PeriodicJobs(), sso.PeriodicJobs(), replies.PeriodicJobs(), contacts.PeriodicJobs(),
		conversations.PeriodicJobs(), assignments.PeriodicJobs(), webchat.PeriodicJobs(), attachments.PeriodicJobs(),
		notifications.PeriodicJobs(), automations.PeriodicJobs(), analytics.PeriodicJobs(), sla.PeriodicJobs(), ai.PeriodicJobs(),
		knowledge.PeriodicJobs(), csat.PeriodicJobs(), campaigns.PeriodicJobs(), flows.PeriodicJobs(), calls.PeriodicJobs(), catalog.PeriodicJobs(), audit.PeriodicJobs(), outhooks.PeriodicJobs(), inboxes.PeriodicJobs(), ops.PeriodicJobs(), privacy.PeriodicJobs())
	if cfg.HealthChecksEnabled {
		periodic = slices.Concat(periodic, integrations.PeriodicJobs())
	}
	if cfg.Email.Enabled {
		periodic = append(periodic, channels.PullPeriodicJob(cfg.Email.PollInterval))
	}
	return jobs.Config{Logger: logger, Workers: ws, Queues: jobs.DefaultQueues(), PeriodicJobs: periodic}, nil
}

// API configures the middlewares of the API group, in the order they run:
// RateLimit (nil = none), authentication with Authn, then the others in AfterAuth order,
// CSRF (nil = none), which need the principal, and AfterCSRF (the company of the
// session: a request rejected by CSRF never reaches the database for it).
type API struct {
	Authn     auth.Authenticator
	RateLimit func(http.Handler) http.Handler
	AfterAuth []func(http.Handler) http.Handler
	CSRF      func(http.Handler) http.Handler
	AfterCSRF []func(http.Handler) http.Handler
	// Public routes are mounted outside the group above: no authentication, no CSRF, no
	// per-IP limit. Each one must authenticate the request itself (provider webhooks).
	Public []func(chi.Router)
}

// NewRouter assembles middlewares, the public probes and the authenticated API.
// mounts register module routes inside the API group, behind the API middlewares. The
// probes are never rate limited.
func NewRouter(logger *slog.Logger, ping health.Pinger, api API, mounts ...func(chi.Router)) http.Handler {
	r := chi.NewRouter()
	// The access log runs inside the request span, so its line carries trace_id.
	r.Use(httpx.RequestID, observability.HTTPMiddleware(), httpx.AccessLog(logger), httpx.Recoverer(logger),
		httpx.SecurityHeaders)
	r.NotFound(httpx.NotFoundHandler(logger))
	r.MethodNotAllowed(httpx.MethodNotAllowedHandler(logger))

	health.HandlerWithOptions(health.NewStrictHandlerWithOptions(health.NewProbes(ping), nil, health.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
		ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(logger),
	}), health.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})

	for _, mount := range api.Public {
		mount(r)
	}
	r.Group(func(r chi.Router) {
		if api.RateLimit != nil {
			r.Use(api.RateLimit)
		}
		r.Use(auth.Middleware(api.Authn, logger))
		r.Use(api.AfterAuth...)
		if api.CSRF != nil {
			r.Use(api.CSRF)
		}
		r.Use(api.AfterCSRF...)
		for _, mount := range mounts {
			mount(r)
		}
	})
	return r
}

// jobsInserter turns a possibly nil *jobs.Client into the interface channels takes, so a
// nil client stays a nil interface (and the receiver fails with an error, not a panic).
func jobsInserter(c *jobs.Client) channels.JobInserter {
	if c == nil {
		return nil
	}
	return c
}

// conversationJobs is jobsInserter for the conversations module.
func conversationJobs(c *jobs.Client) conversations.JobInserter {
	if c == nil {
		return nil
	}
	return c
}

// assignmentJobs is jobsInserter for the assignments module (spec 0027).
func assignmentJobs(c *jobs.Client) assignments.Inserter {
	if c == nil {
		return nil
	}
	return c
}

// knowledgeJobs is jobsInserter for the knowledge module (spec 0041).
// aiJobs is jobsInserter for the assistant's replies (spec 0048).
func aiJobs(c *jobs.Client) ai.Inserter {
	if c == nil {
		return nil
	}
	return c
}

func knowledgeJobs(c *jobs.Client) knowledge.Inserter {
	if c == nil {
		return nil
	}
	return c
}

// newWebhooks builds the outgoing webhooks module (spec 0043). Without a keyring no webhook
// can be created; without a jobs client no event is published.
func newWebhooks(cfg config.Config, pool *pgxpool.Pool, logger *slog.Logger, j *jobs.Client, ten *tenancy.Module, inb *inboxes.Module) *outhooks.Module {
	d := outhooks.Deps{Pool: pool, Logger: logger, Alerts: webhookAlerts{tenancy: ten}, Inboxes: webhookInboxes{inb},
		AllowPrivateNetwork: cfg.Webhooks.AllowPrivateNetwork}
	if cfg.Keyring != nil {
		d.Keyring = cfg.Keyring
	}
	if j != nil {
		d.Jobs = j
	}
	return outhooks.New(d)
}

// wireWebhooks connects the modules whose events webhooks hear.
func wireWebhooks(w *outhooks.Module, conv *conversations.Module, con *contacts.Module, cs *csat.Module) {
	p := w.Publisher()
	conv.UseWebhooks(p)
	con.UseWebhooks(p.Contacts())
	cs.UseWebhooks(p)
}

// csatJobs is jobsInserter for the satisfaction surveys module (spec 0042).
func csatJobs(c *jobs.Client) csat.Inserter {
	if c == nil {
		return nil
	}
	return c
}

// campaignJobs is jobsInserter for the campaigns module (spec 0059).
func campaignJobs(c *jobs.Client) campaigns.Inserter {
	if c == nil {
		return nil
	}
	return c
}

// flowJobs is jobsInserter for the flows module (spec 0063).
func flowJobs(c *jobs.Client) flows.Inserter {
	if c == nil {
		return nil
	}
	return c
}

// opsJobs is jobsInserter for the operator checks (spec 0047).
func opsJobs(c *jobs.Client) ops.Inserter {
	if c == nil {
		return nil
	}
	return c
}

// automationJobs is jobsInserter for the automations module (spec 0031).
func automationJobs(c *jobs.Client) automations.Inserter {
	if c == nil {
		return nil
	}
	return c
}

// integrationJobs is jobsInserter for the integrations module (spec 0023).
func integrationJobs(c *jobs.Client) integrations.JobInserter {
	if c == nil {
		return nil
	}
	return c
}

// limitedMount mounts the routes of mount behind mw only.
func limitedMount(mount func(chi.Router), mw func(http.Handler) http.Handler) func(chi.Router) {
	return func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(mw)
			mount(r)
		})
	}
}
