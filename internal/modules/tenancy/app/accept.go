package app

import (
	"cmp"
	"context"
	"net/netip"
	"strings"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// InvitationPreview is what the invitation page shows before accepting.
type InvitationPreview struct {
	TenantName   string
	InviterName  string
	Email        string
	Role         domain.Role
	AccountState AccountState
}

// openToken reads the company of a raw token and spends one event of the client IP under
// tenancy.invitation_ip. A malformed token is domain.ErrInvalidToken, like a used,
// revoked or expired one: the answer never says which.
func (s *Service) openToken(ctx context.Context, raw string, ip netip.Addr) (domain.InvitationToken, error) {
	if err := s.limit(ctx, [2]string{PolicyInvitationIP, ipValue(ip)}); err != nil {
		return domain.InvitationToken{}, err
	}
	return domain.ParseInvitationToken(raw)
}

func ipValue(ip netip.Addr) string {
	if !ip.IsValid() {
		return ""
	}
	return ip.Unmap().String()
}

// PreviewInvitation returns the company, inviter, email, role and account state of an
// open invitation (spec 0004 §4 "Aceptar una invitación"). The company comes from the
// token and only says in which company's transaction to look for its hash.
//
// Errors: domain.ErrInvalidToken, *domain.RateLimitedError.
func (s *Service) PreviewInvitation(ctx context.Context, raw string, ip netip.Addr) (InvitationPreview, error) {
	tok, err := s.openToken(ctx, raw, ip)
	if err != nil {
		return InvitationPreview{}, err
	}
	var out InvitationPreview
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, tok.TenantID), func(ctx context.Context) error {
		inv, err := s.d.Invitations.GetPendingByTokenHash(ctx, tok.TenantID, tok.Hash(), s.now())
		if err != nil {
			return err
		}
		t, err := s.d.Tenants.Get(ctx, tok.TenantID)
		if err != nil {
			return err
		}
		out = InvitationPreview{TenantName: t.Name, Email: inv.Email, Role: inv.Role}
		views, err := s.withInviters(ctx, []Invitation{inv})
		if err == nil {
			out.InviterName = views[0].InviterName
		}
		return err
	})
	if err != nil {
		return InvitationPreview{}, err
	}
	out.AccountState, err = s.d.Identity.AccountState(ctx, out.Email)
	if err != nil {
		return InvitationPreview{}, err
	}
	return out, nil
}

// AcceptInvitation accepts an invitation with the session of a: in the company's
// transaction it consumes the token, checks that the invited email is the user's (else
// rollback and domain.ErrEmailMismatch: the invitation stays open), creates the
// membership with the invited role (an existing one keeps its role) and makes the
// company the active one of the session.
//
// Errors: domain.ErrInvalidToken, domain.ErrEmailMismatch, *domain.RateLimitedError.
func (s *Service) AcceptInvitation(ctx context.Context, a Actor, raw string, ip netip.Addr) (ActiveTenant, error) {
	tok, err := s.openToken(ctx, raw, ip)
	if err != nil {
		return ActiveTenant{}, err
	}
	var out ActiveTenant
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, tok.TenantID), func(ctx context.Context) error {
		now := s.now()
		inv, err := s.d.Invitations.Consume(ctx, tok.TenantID, tok.Hash(), a.UserID, now)
		if err != nil {
			return err
		}
		users, err := s.d.Identity.UsersByIDsTx(ctx, []uuid.UUID{a.UserID})
		if err != nil {
			return err
		}
		if u, ok := users[a.UserID]; !ok || !strings.EqualFold(u.Email, inv.Email) {
			return domain.ErrEmailMismatch
		}
		if _, err := s.d.Memberships.Insert(ctx, Membership{TenantID: tok.TenantID, UserID: a.UserID, Role: inv.Role, CreatedAt: now}, now); err != nil {
			return err
		}
		m, err := s.d.Memberships.Get(ctx, tok.TenantID, a.UserID)
		if err != nil {
			return err
		}
		if err := s.d.Memberships.TouchLastUsed(ctx, tok.TenantID, a.UserID, now); err != nil {
			return err
		}
		t, err := s.d.Tenants.Get(ctx, tok.TenantID)
		if err != nil {
			return err
		}
		out = ActiveTenant{ID: t.ID, Name: t.Name, Role: string(m.Role)}
		return s.d.Identity.SetActiveTenantTx(ctx, a.SessionID, a.UserID, tok.TenantID)
	})
	s.accepted(ctx, err, tok.TenantID, a.UserID, ip)
	return out, err
}

// AcceptNewInput is an invitation accepted with a new (or unconfirmed) account.
type AcceptNewInput struct {
	Token       string
	DisplayName string
	Password    string
	// Locale is the language the person was seeing (es or en); empty takes the company's.
	Locale string
	IP     netip.Addr
}

// AcceptInvitationNew accepts an invitation without a session: it creates the account of
// the invited email, confirmed, or claims an unconfirmed one (the link proved the
// inbox), and its membership, in one transaction of the company. It works with sign-up
// disabled and opens no session: the person logs in next.
//
// The token is checked before hashing the password, so invalid links cost no Argon2.
//
// Errors: domain.ErrInvalidToken, domain.ErrAccountExists (confirmed account: the
// invitation stays open), *domain.ValidationError, *domain.RateLimitedError,
// domain.ErrBusy.
func (s *Service) AcceptInvitationNew(ctx context.Context, in AcceptNewInput) error {
	tok, err := s.openToken(ctx, in.Token, in.IP)
	if err != nil {
		return err
	}
	tctx := ptenancy.WithTenantID(ctx, tok.TenantID)
	var email string
	err = s.d.Tx.WithTenant(tctx, func(ctx context.Context) error {
		inv, err := s.d.Invitations.GetPendingByTokenHash(ctx, tok.TenantID, tok.Hash(), s.now())
		email = inv.Email
		return err
	})
	if err != nil {
		return err
	}
	p, err := s.d.Identity.PreparePassword(ctx, email, in.Password)
	if err != nil {
		return err
	}
	var uid uuid.UUID
	err = s.d.Tx.WithTenant(tctx, func(ctx context.Context) error {
		now := s.now()
		inv, err := s.d.Invitations.Consume(ctx, tok.TenantID, tok.Hash(), uuid.Nil, now)
		if err != nil {
			return err
		}
		t, err := s.d.Tenants.Get(ctx, tok.TenantID)
		if err != nil {
			return err
		}
		// The new account speaks the language the person was seeing, or the company's
		// (the one of the invitation email), and takes the company's time zone. A claimed
		// account keeps its own.
		uid, err = s.d.Identity.CreateOrClaimUserTx(ctx, NewUser{
			Email: inv.Email, DisplayName: in.DisplayName, Locale: cmp.Or(in.Locale, t.DefaultLocale), TimeZone: t.TimeZone,
		}, p)
		if err != nil {
			return err
		}
		if err := s.d.Invitations.SetAcceptedBy(ctx, tok.TenantID, inv.ID, uid); err != nil {
			return err
		}
		_, err = s.d.Memberships.Insert(ctx, Membership{TenantID: tok.TenantID, UserID: uid, Role: inv.Role, CreatedAt: now}, now)
		return err
	})
	s.accepted(ctx, err, tok.TenantID, uid, in.IP)
	return err
}

func (s *Service) accepted(ctx context.Context, err error, tenantID, userID uuid.UUID, ip netip.Addr) {
	s.securityEvent(ctx, Event{
		Name: "tenant.invitation_accepted", Result: result(err), TenantID: tenantID, Target: userID,
		IPKey: IPKey(s.d.LogKey, ip),
	})
	if err == nil {
		count(ctx, invitationsTotal, attribute.String("event", "accepted"))
	}
}
