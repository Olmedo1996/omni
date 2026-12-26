package app

import (
	"context"
	"errors"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
)

// InvitationView is an open invitation with the inviter's name.
type InvitationView struct {
	Invitation
	Status      domain.InvitationStatus
	InviterName string
}

func (s *Service) withInviters(ctx context.Context, invs []Invitation) ([]InvitationView, error) {
	var ids []uuid.UUID
	for _, i := range invs {
		if i.InvitedBy != nil {
			ids = append(ids, *i.InvitedBy)
		}
	}
	users, err := s.d.Identity.UsersByIDsTx(ctx, ids)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := make([]InvitationView, len(invs))
	for i, inv := range invs {
		out[i] = InvitationView{Invitation: inv, Status: inv.Status(now)}
		if inv.InvitedBy != nil {
			out[i].InviterName = users[*inv.InvitedBy].DisplayName
		}
	}
	return out, nil
}

// Invite creates an invitation of email with role to the active company and enqueues its
// email in the same transaction (permission invitations.manage, spec 0004 §4 "Invitar").
//
// Errors: *domain.ValidationError, *domain.RateLimitedError, domain.ErrAlreadyMember,
// domain.ErrInvitationPending.
func (s *Service) Invite(ctx context.Context, rawEmail string, role domain.Role) (InvitationView, error) {
	m, err := Authorize(ctx, domain.PermInvitationsManage)
	if err != nil {
		return InvitationView{}, err
	}
	out, err := s.invite(ctx, m, rawEmail, role)
	s.securityEvent(ctx, Event{Name: "tenant.invitation_created", Result: result(err), TenantID: m.TenantID, Actor: m.UserID, NewRole: string(role)})
	if err == nil {
		count(ctx, invitationsTotal, attribute.String("event", "created"))
	}
	return out, err
}

func (s *Service) invite(ctx context.Context, m Member, rawEmail string, role domain.Role) (InvitationView, error) {
	email, err := domain.NormalizeEmail(rawEmail)
	if err != nil {
		return InvitationView{}, err
	}
	if err := s.limit(ctx, [2]string{PolicyInvitePerTenant, m.TenantID.String()}); err != nil {
		return InvitationView{}, err
	}
	var out InvitationView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.recheck(ctx, m, domain.PermInvitationsManage); err != nil {
			return err
		}
		uid, exists, err := s.d.Identity.UserIDByEmailTx(ctx, email)
		if err != nil {
			return err
		}
		if exists {
			_, err := s.d.Memberships.Get(ctx, m.TenantID, uid)
			switch {
			case err == nil:
				return domain.ErrAlreadyMember
			case !errors.Is(err, domain.ErrNotFound):
				return err
			}
		}
		now := s.now()
		if err := s.d.Invitations.RevokeExpiredOpen(ctx, m.TenantID, email, now); err != nil {
			return err
		}
		inviter := m.UserID
		inv := Invitation{
			ID: s.d.IDs.New(), TenantID: m.TenantID, Email: email, Role: role, InvitedBy: &inviter,
			ExpiresAt: now.Add(domain.InvitationTTL), CreatedAt: now,
		}
		created, err := s.d.Invitations.Insert(ctx, inv, now)
		switch {
		case err != nil:
			return err
		case !created:
			return domain.ErrInvitationPending
		}
		if err := s.d.Enqueuer.EnqueueInvitation(ctx, m.TenantID, inv.ID); err != nil {
			return err
		}
		if err := audit.Record(ctx, audit.Event{Action: "member.invited", TargetType: audit.TargetInvitation, TargetID: inv.ID,
			TargetLabel: email, Changes: []audit.Change{{Field: "role", New: string(role)}}}); err != nil {
			return err
		}
		views, err := s.withInviters(ctx, []Invitation{inv})
		if err == nil {
			out = views[0]
		}
		return err
	})
	return out, err
}

// ListInvitations returns the open invitations, pending and expired (permission
// invitations.manage).
func (s *Service) ListInvitations(ctx context.Context) ([]InvitationView, error) {
	m, err := Authorize(ctx, domain.PermInvitationsManage)
	if err != nil {
		return nil, err
	}
	var out []InvitationView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		invs, err := s.d.Invitations.ListOpen(ctx, m.TenantID)
		if err != nil {
			return err
		}
		out, err = s.withInviters(ctx, invs)
		return err
	})
	return out, err
}

// openInvitation returns the invitation id of the active company if it is open; an
// accepted or revoked one is domain.ErrInvitationNotPending.
func (s *Service) openInvitation(ctx context.Context, tenantID, id uuid.UUID) (Invitation, error) {
	inv, err := s.d.Invitations.Get(ctx, tenantID, id)
	if err != nil {
		return Invitation{}, err
	}
	if inv.AcceptedAt != nil || inv.RevokedAt != nil {
		return Invitation{}, domain.ErrInvitationNotPending
	}
	return inv, nil
}

// ResendInvitation gives an open invitation (pending or expired) 7 more days from now and
// enqueues a new email; the previous link stops working when the new one is stored by
// the worker. A job still pending is reused (one email).
func (s *Service) ResendInvitation(ctx context.Context, id uuid.UUID) error {
	m, err := Authorize(ctx, domain.PermInvitationsManage)
	if err != nil {
		return err
	}
	if err := s.limit(ctx, [2]string{PolicyInvitePerTenant, m.TenantID.String()}); err != nil {
		return err
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.recheck(ctx, m, domain.PermInvitationsManage); err != nil {
			return err
		}
		if _, err := s.openInvitation(ctx, m.TenantID, id); err != nil {
			return err
		}
		if _, err := s.d.Invitations.Extend(ctx, m.TenantID, id, s.now().Add(domain.InvitationTTL)); err != nil {
			return err
		}
		return s.d.Enqueuer.EnqueueInvitation(ctx, m.TenantID, id)
	})
	s.securityEvent(ctx, Event{Name: "tenant.invitation_resent", Result: result(err), TenantID: m.TenantID, Actor: m.UserID})
	if err == nil {
		count(ctx, invitationsTotal, attribute.String("event", "resent"))
	}
	return err
}

// RevokeInvitation revokes an invitation that was not accepted. Revoking twice is fine.
func (s *Service) RevokeInvitation(ctx context.Context, id uuid.UUID) error {
	m, err := Authorize(ctx, domain.PermInvitationsManage)
	if err != nil {
		return err
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.recheck(ctx, m, domain.PermInvitationsManage); err != nil {
			return err
		}
		inv, err := s.d.Invitations.Get(ctx, m.TenantID, id)
		switch {
		case err != nil:
			return err
		case inv.AcceptedAt != nil:
			return domain.ErrInvitationNotPending
		}
		ok, err := s.d.Invitations.Revoke(ctx, m.TenantID, id, s.now())
		if err == nil && !ok {
			return domain.ErrInvitationNotPending // accepted in between
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "member.invitation_revoked", TargetType: audit.TargetInvitation, TargetID: id, TargetLabel: inv.Email})
	})
	s.securityEvent(ctx, Event{Name: "tenant.invitation_revoked", Result: result(err), TenantID: m.TenantID, Actor: m.UserID})
	if err == nil {
		count(ctx, invitationsTotal, attribute.String("event", "revoked"))
	}
	return err
}
