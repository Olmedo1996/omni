package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

// Providers lists the channels that can be connected (permission inboxes.manage).
func (s *Service) Providers(ctx context.Context) ([]integrations.ProviderInfo, error) {
	if _, err := s.d.Auth.Authorize(ctx, PermManage); err != nil {
		return nil, err
	}
	return s.d.Connections.Providers(), nil
}

func access(a Actor) string {
	if a.Admin {
		return AccessAdmin
	}
	return AccessMember
}

// visible returns the inbox if the person may see it, domain.ErrNotFound if it does not
// exist or is not theirs (the same answer: nothing is revealed). Call it in the
// transaction of ctx.
func (s *Service) visible(ctx context.Context, a Actor, id uuid.UUID) (domain.Inbox, error) {
	in, err := s.d.Repo.Get(ctx, a.TenantID, id)
	if err != nil {
		return domain.Inbox{}, err
	}
	if a.Admin {
		return in, nil
	}
	ok, err := s.d.Repo.IsMember(ctx, a.TenantID, id, a.UserID)
	if err != nil {
		return domain.Inbox{}, err
	}
	if !ok || in.Archived() {
		return domain.Inbox{}, domain.ErrNotFound
	}
	return in, nil
}

// List returns the inboxes of the person: all of them for an administrator (archived ones
// only with includeArchived), only the ones they belong to otherwise. Connections carry
// no webhook URL here. Permission inboxes.read.
func (s *Service) List(ctx context.Context, includeArchived bool) ([]InboxView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return nil, err
	}
	var out []InboxView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var list []domain.Inbox
		var err error
		if a.Admin {
			list, err = s.d.Repo.ListAll(ctx, a.TenantID, includeArchived)
		} else {
			list, err = s.d.Repo.ListForUser(ctx, a.TenantID, a.UserID)
		}
		if err != nil {
			return err
		}
		ids := make([]uuid.UUID, len(list))
		for i, in := range list {
			ids[i] = in.ConnectionID
		}
		conns, err := s.d.Connections.List(ctx, ids)
		if err != nil {
			return err
		}
		states, err := s.d.Connections.HealthStates(ctx, ids)
		if err != nil {
			return err
		}
		out = make([]InboxView, 0, len(list))
		for _, in := range list {
			c := conns[in.ConnectionID]
			out = append(out, InboxView{Inbox: in, MyAccess: access(a),
				Connection:  connectionView(c, a.Admin, integrations.Details{}, s.d.Connections.Capabilities(c.Provider)),
				HealthState: healthState(c, states)})
		}
		return nil
	})
	return out, err
}

// Get returns one inbox. Administrators also get the webhook URL. Permission inboxes.read;
// an inbox that is not theirs is domain.ErrNotFound.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (InboxView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return InboxView{}, err
	}
	var out InboxView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.view(ctx, a, id)
		return err
	})
	return out, err
}

// view builds the full view of an inbox the person may see, with the webhook URL for
// administrators. Call it in the transaction of ctx.
func (s *Service) view(ctx context.Context, a Actor, id uuid.UUID) (InboxView, error) {
	in, err := s.visible(ctx, a, id)
	if err != nil {
		return InboxView{}, err
	}
	var cv ConnectionView
	if a.Admin {
		d, err := s.d.Connections.Details(ctx, in.ConnectionID)
		if err != nil {
			return InboxView{}, err
		}
		cv = connectionView(d.Connection, true, d, s.d.Connections.Capabilities(d.Provider))
	} else {
		c, err := s.d.Connections.Get(ctx, in.ConnectionID)
		if err != nil {
			return InboxView{}, err
		}
		cv = connectionView(c, false, integrations.Details{}, integrations.Capabilities{})
	}
	out := InboxView{Inbox: in, MyAccess: access(a), Connection: cv}
	if cv.Status == string(integrations.StatusActive) {
		states, err := s.d.Connections.HealthStates(ctx, []uuid.UUID{in.ConnectionID})
		if err != nil {
			return InboxView{}, err
		}
		out.HealthState = string(states[in.ConnectionID])
	}
	return out, nil
}

// healthState is the health of an active connection for a list: "" for a disconnected one,
// unknown for one never evaluated.
func healthState(c integrations.Connection, states map[uuid.UUID]integrations.HealthState) string {
	if c.Status != integrations.StatusActive {
		return ""
	}
	if st, ok := states[c.ID]; ok {
		return string(st)
	}
	return string(integrations.HealthUnknown)
}
