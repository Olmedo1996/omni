package app

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

// PolicyConnect is the rate limit of the calls that reach a provider: creating and
// reconnecting, per company (spec 0008 decision 13).
const PolicyConnect = "inboxes.connect"

// CreateInput is what a person sends to create an inbox and its connection.
type CreateInput struct {
	Provider    string
	Config      map[string]string
	Credentials map[string]string

	Name             string
	ReplyPolicy      *domain.ReplyPolicy
	ReopenWindowDays *int
	SenderNameStyle  *domain.SenderNameStyle
	BusinessName     *string

	// MemberIDs are added as members; the creator is not added automatically.
	MemberIDs []uuid.UUID
}

// Create connects an account and creates its inbox (permission inboxes.manage).
//
// The order matters, and it is the order of the locks too (company, inbox, connection):
//  1. validate and spend the rate limit: no database, no network;
//  2. Prepare: normalise and look for the account among the company's own connections,
//     in a short read of its own;
//  3. Verify: ask the provider. The network is slow and unreliable, so no transaction is
//     open and no lock is held while it answers;
//  4. one transaction: lock the company, count the inboxes, store the connection, create
//     the inbox and add the members. If anything fails, all of it is undone.
func (s *Service) Create(ctx context.Context, in CreateInput) (InboxView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return InboxView{}, err
	}
	settings, err := domain.NewSettings(in.Name, in.ReplyPolicy, in.ReopenWindowDays, in.SenderNameStyle, in.BusinessName)
	if err != nil {
		return InboxView{}, err
	}
	if err := domain.CheckMemberCount(len(in.MemberIDs)); err != nil {
		return InboxView{}, err
	}
	if err := s.limit(ctx, a.TenantID); err != nil {
		return InboxView{}, err
	}

	prepared, err := s.prepare(ctx, a, in.Provider, in.Config, in.Credentials)
	if err != nil {
		return InboxView{}, s.fail(ctx, in.Provider, "created", err)
	}
	prepared, err = s.verify(ctx, in.Provider, "created", prepared)
	if err != nil {
		return InboxView{}, err
	}

	var out InboxView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.d.Tenants.LockTenantTx(ctx); err != nil {
			return err
		}
		n, err := s.d.Repo.CountActive(ctx, a.TenantID)
		if err != nil {
			return err
		}
		if n >= domain.MaxInboxesPerTenant {
			return domain.ErrLimitReached
		}
		conn, err := s.d.Connections.ConnectTx(ctx, prepared, a.UserID)
		if err != nil {
			return s.mapConnectError(ctx, a, err)
		}
		inboxID := s.d.IDs.New()
		if err := s.d.Repo.Insert(ctx, a.TenantID, NewInbox{
			ID: inboxID, ConnectionID: conn.ID, CreatedBy: a.UserID, Settings: settings, Now: s.now(),
		}); err != nil {
			return err // a repeated name undoes the connection too: same transaction
		}
		if len(in.MemberIDs) > 0 {
			if _, err := s.d.Repo.AddMembers(ctx, a.TenantID, inboxID, dedupe(in.MemberIDs), s.now()); err != nil {
				return err
			}
		}
		if err := audit.Record(ctx, audit.Event{Action: "inbox.created", TargetType: audit.TargetInbox, TargetID: inboxID,
			TargetLabel: settings.Name, Changes: append(audit.DiffValues(domain.Settings{}, settings, nil),
				audit.Change{Field: "provider", New: in.Provider}, audit.Change{Field: "credentials", Secret: true})}); err != nil {
			return err
		}
		out, err = s.view(ctx, a, inboxID)
		return err
	})
	if err != nil {
		return InboxView{}, s.fail(ctx, in.Provider, "created", err)
	}
	s.event(ctx, "inbox.created", "ok", a, out.ID, out.ConnectionID, in.Provider)
	s.afterConnect(ctx, a, in.Provider, &out)
	return out, nil
}

// limit spends one event of the connect policy for the company.
func (s *Service) limit(ctx context.Context, tenant uuid.UUID) error {
	if ok, retry := s.d.Limiter.Allow(ctx, PolicyConnect, tenant.String()); !ok {
		return &domain.RateLimitedError{RetryAfter: retry}
	}
	return nil
}

// prepare is integrations.Prepare with its errors in this module's terms.
func (s *Service) prepare(ctx context.Context, a Actor, provider string, config, credentials map[string]string) (integrations.Prepared, error) {
	p, err := s.d.Connections.Prepare(ctx, provider, config, credentials)
	if err == nil {
		return p, nil
	}
	// The pre-check found the company's own connection: translate it to its inbox in a
	// short read (Prepare's own transaction has ended).
	var inUse *integrations.AccountInUseError
	if errors.As(err, &inUse) {
		var mapped error
		if terr := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
			mapped = s.mapConnectError(ctx, a, err)
			return nil
		}); terr != nil {
			return integrations.Prepared{}, terr
		}
		return integrations.Prepared{}, mapped
	}
	return integrations.Prepared{}, translate(err)
}

// verify asks the provider with no transaction open and cuts its answer down. It
// returns p with what the provider described of the account.
func (s *Service) verify(ctx context.Context, provider, action string, p integrations.Prepared) (integrations.Prepared, error) {
	p, err := s.d.Connections.Verify(ctx, p)
	var rej *integrations.RejectedError
	switch {
	case err == nil:
		return p, nil
	case errors.As(err, &rej):
		s.d.Connections.Record(ctx, provider, action, "rejected")
		if mapped, ok := rejectCodes[rej.Code]; ok {
			return integrations.Prepared{}, mapped
		}
		return integrations.Prepared{}, domain.ErrCredentialsRejected
	case errors.Is(err, integrations.ErrRejected):
		s.d.Connections.Record(ctx, provider, action, "rejected")
		return integrations.Prepared{}, domain.ErrCredentialsRejected
	default:
		s.d.Connections.Record(ctx, provider, action, "unavailable")
		return integrations.Prepared{}, domain.ErrProviderUnavailable
	}
}

// rejectCodes are the coded rejections this module turns into their own answer (spec
// 0020 §4). Any other code is a plain credentials_rejected.
var rejectCodes = map[string]error{
	"phone_not_in_business_account":  domain.ErrPhoneNotInAccount,
	"credentials_missing_permission": domain.ErrMissingPermission,
	// Spec 0035: the email provider says which server failed and why.
	"imap_login_failed":   domain.ErrEmailIMAPLogin,
	"smtp_login_failed":   domain.ErrEmailSMTPLogin,
	"imap_unreachable":    domain.ErrEmailUnreachable,
	"smtp_unreachable":    domain.ErrEmailUnreachable,
	"private_network":     domain.ErrEmailPrivateNetwork,
	"insecure_connection": domain.ErrEmailInsecure,
}

// mapConnectError turns the errors of integrations into this module's. It reads in the
// transaction of ctx. A connection of the company is translated to its inbox; one of
// another company is only "in use", with nothing about who has it.
func (s *Service) mapConnectError(ctx context.Context, _ Actor, err error) error {
	var inUse *integrations.AccountInUseError
	if !errors.As(err, &inUse) {
		return translate(err)
	}
	if inUse.ConnectionID != uuid.Nil {
		in, err := s.d.Repo.ByConnection(ctx, s.tenantOf(ctx), inUse.ConnectionID)
		switch {
		case err == nil:
			return &domain.AlreadyConnectedError{InboxID: in.ID}
		case !errors.Is(err, domain.ErrNotFound):
			// A database failure is not "the account is in use": let it be a 503.
			return err
		}
	}
	return domain.ErrExternalIDInUse
}

// translate maps the plain errors of integrations.
func translate(err error) error {
	var ve *integrations.ValidationError
	switch {
	case errors.As(err, &ve):
		out := &domain.ValidationError{}
		for _, f := range ve.Fields {
			out.Fields = append(out.Fields, domain.FieldError{Field: f.Field, Code: f.Code})
		}
		return out
	case errors.Is(err, integrations.ErrNotFound):
		return domain.ErrNotFound
	case errors.Is(err, integrations.ErrUnknownProvider):
		return domain.ErrUnknownProvider
	case errors.Is(err, integrations.ErrExternalIDMismatch):
		return domain.ErrExternalIDMismatch
	case errors.Is(err, integrations.ErrNotDisconnected):
		return domain.ErrAlreadyActive
	}
	return err
}

// fail counts a failed change and returns err. Only the known outcomes are counted, with
// the provider key as the only label that varies.
func (s *Service) fail(ctx context.Context, provider, action string, err error) error {
	var already *domain.AlreadyConnectedError
	if errors.As(err, &already) || errors.Is(err, domain.ErrExternalIDInUse) {
		s.d.Connections.Record(ctx, provider, action, "conflict")
	}
	return err
}

// event writes a security log entry of spec 0008 §10: ids and the provider key only.
func (s *Service) event(ctx context.Context, name, result string, a Actor, inbox, connection uuid.UUID, provider string) {
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "inboxes event",
		slog.String("event", name), slog.String("result", result),
		slog.String("tenant_id", a.TenantID.String()), slog.String("actor_user_id", a.UserID.String()),
		slog.String("inbox_id", inbox.String()), slog.String("connection_id", connection.String()),
		slog.String("provider", provider))
}
