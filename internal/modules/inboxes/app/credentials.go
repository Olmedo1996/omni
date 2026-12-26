package app

import (
	"context"
	"errors"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

// ReplaceCredentials stores new credentials of the same account for a connected inbox
// (permission inboxes.manage), such as a new token after the old one expired (spec 0020
// §7). The webhook URL stays; a provider where omni registers the webhook gets it again
// with the new secret (spec 0021 §4). Same steps as
// Reconnect: a check with no network, the provider's answer outside any transaction, and
// the change under the inbox lock.
func (s *Service) ReplaceCredentials(ctx context.Context, id uuid.UUID, credentials map[string]string) (InboxView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return InboxView{}, err
	}
	if err := s.limit(ctx, a.TenantID); err != nil {
		return InboxView{}, err
	}

	var conn uuid.UUID
	var provider string
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		inbox, err := s.d.Repo.Get(ctx, a.TenantID, id)
		if err != nil {
			return err
		}
		if inbox.Archived() {
			return domain.ErrArchived
		}
		c, err := s.d.Connections.Get(ctx, inbox.ConnectionID)
		if err != nil {
			return translate(err)
		}
		if c.Status != integrations.StatusActive {
			return domain.ErrNotConnected
		}
		conn, provider = inbox.ConnectionID, c.Provider
		return nil
	})
	if err != nil {
		return InboxView{}, err
	}

	prepared, err := s.d.Connections.PrepareReplacement(ctx, conn, credentials)
	if err != nil {
		return InboxView{}, translateReplace(err)
	}
	prepared, err = s.verify(ctx, provider, "credentials_replaced", prepared)
	if err != nil {
		return InboxView{}, err
	}

	var out InboxView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		inbox, err := s.d.Repo.GetForUpdate(ctx, a.TenantID, id)
		if err != nil {
			return err
		}
		if inbox.Archived() {
			return domain.ErrArchived
		}
		if _, err := s.d.Connections.ReplaceCredentialsTx(ctx, inbox.ConnectionID, prepared); err != nil {
			return translateReplace(err)
		}
		if err := audit.Record(ctx, audit.Event{Action: "inbox.credentials_changed", TargetType: audit.TargetInbox, TargetID: id, TargetLabel: inbox.Name,
			Changes: []audit.Change{{Field: "credentials", Secret: true}}}); err != nil {
			return err
		}
		out, err = s.view(ctx, a, id)
		return err
	})
	if err != nil {
		return InboxView{}, err
	}
	s.d.Connections.Record(ctx, provider, "credentials_replaced", "ok")
	s.event(ctx, "connection.credentials_replaced", "ok", a, id, conn, provider)
	s.afterConnect(ctx, a, provider, &out)
	return out, nil
}

// translateReplace is translate for the replacement of credentials: a connection that
// stopped being active meanwhile is "not connected".
func translateReplace(err error) error {
	if errors.Is(err, integrations.ErrNotActive) {
		return domain.ErrNotConnected
	}
	return translate(err)
}

// TemplatePage is one page of the approved templates of an inbox's account.
type TemplatePage = integrations.TemplatePage

// Templates returns a page of the approved templates of the inbox's account, for the
// composer (spec 0020 §5.3). Anybody who can see the inbox may read them. The provider is
// called after the transaction ends.
func (s *Service) Templates(ctx context.Context, id uuid.UUID, cursor string) (TemplatePage, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return TemplatePage{}, err
	}
	var conn uuid.UUID
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		in, err := s.visible(ctx, a, id)
		if err != nil {
			return err
		}
		if in.Archived() {
			return domain.ErrArchived
		}
		conn = in.ConnectionID
		return nil
	})
	if err != nil {
		return TemplatePage{}, err
	}
	page, err := s.d.Connections.Templates(ctx, conn, cursor)
	if err != nil {
		return TemplatePage{}, translateTemplates(err)
	}
	return page, nil
}

func translateTemplates(err error) error {
	switch {
	case errors.Is(err, integrations.ErrNotFound):
		return domain.ErrNotConnected
	case errors.Is(err, integrations.ErrUnsupported):
		return domain.ErrCapabilityUnsupported
	case errors.Is(err, integrations.ErrCredentialsInvalid):
		return domain.ErrCredentialsInvalid
	case errors.Is(err, integrations.ErrUnavailable):
		return domain.ErrProviderUnavailable
	}
	return translate(err)
}
