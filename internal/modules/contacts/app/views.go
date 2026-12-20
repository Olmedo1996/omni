package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
)

// ContactView is a contact as the API shows it: with the name of who blocked it and its
// identities, with the provider and label of each connection.
type ContactView struct {
	domain.Contact
	BlockedByName string
	Identities    []IdentityView
}

// IdentityView is an identity with what the connection says about itself.
type IdentityView struct {
	domain.Identity
	Provider string
	Label    string
}

// view completes a contact in the transaction of ctx.
func (s *Service) view(ctx context.Context, c domain.Contact) (ContactView, error) {
	v := ContactView{Contact: c, Identities: []IdentityView{}}
	ids, err := s.d.Repo.ListIdentities(ctx, c.ID)
	if err != nil {
		return ContactView{}, err
	}
	if len(ids) > 0 {
		var infos map[uuid.UUID]ConnectionInfo
		if s.d.Connections != nil {
			conns := make([]uuid.UUID, len(ids))
			for i, id := range ids {
				conns[i] = id.ConnectionID
			}
			if infos, err = s.d.Connections.Connections(ctx, conns); err != nil {
				return ContactView{}, err
			}
		}
		for _, id := range ids {
			info := infos[id.ConnectionID]
			v.Identities = append(v.Identities, IdentityView{Identity: id, Provider: info.Provider, Label: info.Label})
		}
	}
	if c.BlockedBy != nil {
		users, err := s.d.Users.UsersByIDsTx(ctx, []uuid.UUID{*c.BlockedBy})
		if err != nil {
			return ContactView{}, err
		}
		v.BlockedByName = users[*c.BlockedBy].DisplayName
	}
	return v, nil
}

// visible applies "a deleted contact does not exist" to whoever cannot see deleted ones.
func visible(a Actor, c domain.Contact) error {
	// A merged contact is shown to everyone: its page leads to the contact it joined
	// (spec 0037 §5.4).
	if c.IsDeleted() && !c.IsMerged() && !a.CanSeeDeleted {
		return domain.ErrNotFound
	}
	return nil
}
