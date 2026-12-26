package app

import (
	"context"
	"errors"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

func (s *Service) tenantOf(ctx context.Context) uuid.UUID {
	t, _ := ptenancy.TenantID(ctx)
	return t
}

// Disconnect stops the inbox from receiving and sending (permission inboxes.manage) and
// erases the credentials. It is idempotent: disconnecting a disconnected inbox is not an
// error. An inbox the person cannot see does not exist.
func (s *Service) Disconnect(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		in, err := s.d.Repo.Get(ctx, a.TenantID, id)
		if err != nil {
			return err
		}
		if err := s.d.Connections.DisconnectTx(ctx, in.ConnectionID); err != nil {
			return translate(err)
		}
		return audit.Record(ctx, audit.Event{Action: "inbox.disconnected", TargetType: audit.TargetInbox, TargetID: id, TargetLabel: in.Name})
	})
}

// ReconnectInput carries the new credentials of an inbox.
type ReconnectInput struct {
	Config      map[string]string
	Credentials map[string]string
}

// Reconnect connects a disconnected inbox again with new credentials of the same account
// (permission inboxes.manage). Same steps as Create, with the inbox lock first.
func (s *Service) Reconnect(ctx context.Context, id uuid.UUID, in ReconnectInput) (InboxView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return InboxView{}, err
	}
	if err := s.limit(ctx, a.TenantID); err != nil {
		return InboxView{}, err
	}

	// A short read to learn the provider; the checks are repeated under the lock below.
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
		if c.Status == integrations.StatusActive {
			return domain.ErrAlreadyActive
		}
		provider = c.Provider
		return nil
	})
	if err != nil {
		return InboxView{}, err
	}

	prepared, err := s.prepare(ctx, a, provider, in.Config, in.Credentials)
	if err != nil {
		// Another request reconnected this same inbox after our read: the account is
		// "already connected" to this very inbox, which is what already_active says.
		var already *domain.AlreadyConnectedError
		if errors.As(err, &already) && already.InboxID == id {
			err = domain.ErrAlreadyActive
		}
		return InboxView{}, s.fail(ctx, provider, "reconnected", err)
	}
	prepared, err = s.verify(ctx, provider, "reconnected", prepared)
	if err != nil {
		return InboxView{}, err
	}

	var out InboxView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		// The inbox lock comes first, as in Archive: both order company, inbox,
		// connection, so they cannot deadlock, and the checks below hold until commit.
		inbox, err := s.d.Repo.GetForUpdate(ctx, a.TenantID, id)
		if err != nil {
			return err
		}
		if inbox.Archived() {
			return domain.ErrArchived
		}
		if _, err := s.d.Connections.ReconnectTx(ctx, inbox.ConnectionID, prepared); err != nil {
			return s.mapConnectError(ctx, a, err)
		}
		if err := audit.Record(ctx, audit.Event{Action: "inbox.reconnected", TargetType: audit.TargetInbox, TargetID: id, TargetLabel: inbox.Name,
			Changes: []audit.Change{{Field: "credentials", Secret: true}}}); err != nil {
			return err
		}
		out, err = s.view(ctx, a, id)
		return err
	})
	if err != nil {
		return InboxView{}, s.fail(ctx, provider, "reconnected", err)
	}
	s.event(ctx, "connection.reconnected", "ok", a, id, out.ConnectionID, provider)
	s.afterConnect(ctx, a, provider, &out)
	return out, nil
}

// Archive disconnects the inbox and hides it (permission inboxes.manage). The data stays,
// the account and the name are free again. It is idempotent.
func (s *Service) Archive(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return err
	}
	var archived bool
	var conn, provider = uuid.Nil, ""
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		inbox, err := s.d.Repo.GetForUpdate(ctx, a.TenantID, id)
		if err != nil {
			return err
		}
		if inbox.Archived() {
			return nil
		}
		c, err := s.d.Connections.Get(ctx, inbox.ConnectionID)
		if err != nil && !errors.Is(err, integrations.ErrNotFound) {
			return translate(err)
		}
		conn, provider = inbox.ConnectionID, c.Provider
		if err := s.d.Connections.DisconnectTx(ctx, inbox.ConnectionID); err != nil {
			return translate(err)
		}
		archived, err = s.d.Repo.Archive(ctx, a.TenantID, id, s.now())
		if err != nil || !archived {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "inbox.archived", TargetType: audit.TargetInbox, TargetID: id, TargetLabel: inbox.Name})
	})
	if err != nil {
		return err
	}
	if archived {
		s.d.Connections.Record(ctx, provider, "archived", "ok")
		s.event(ctx, "inbox.archived", "ok", a, id, conn, provider)
	}
	return nil
}
