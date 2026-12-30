package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/calls/domain"
)

// KindPermission is the event of the customer's answer to a request to call them.
const KindPermission = "permission"

// The provider's states of a call the business started.
const (
	ProviderRinging  = "RINGING"
	ProviderAccepted = "ACCEPTED"
	ProviderRejected = "REJECTED"
)

// notYetFor is how long after it happened an event about an unknown call the business started
// is tried again: its answer can come before omni stored the call.
const notYetFor = 2 * time.Minute

// PermissionView is what the conversation shows of the customer's permission to be called.
type PermissionView struct {
	domain.Permission
	// CanRequest and CanCall say what the agent may do now.
	CanRequest, CanCall bool
	// Enabled is whether the inbox takes calls at all.
	Enabled bool
}

// target is what calling the customer of a conversation needs.
type target struct {
	conversation ConversationInfo
	connection   uuid.UUID
	address      string
	settings     domain.Settings
}

// target reads the conversation the person may see, its WhatsApp inbox and the customer's
// address, in the transaction of ctx.
func (s *Service) target(ctx context.Context, conversation uuid.UUID) (target, error) {
	ok, err := s.d.Conversations.CanSee(ctx, conversation)
	if err != nil {
		return target{}, err
	}
	if !ok {
		return target{}, domain.ErrNotFound
	}
	infos, err := s.d.Conversations.Infos(ctx, []uuid.UUID{conversation})
	if err != nil {
		return target{}, err
	}
	info, ok := infos[conversation]
	if !ok {
		return target{}, domain.ErrNotFound
	}
	in, err := s.d.Inboxes.Inbox(ctx, info.InboxID)
	if err != nil {
		return target{}, err
	}
	if in.Provider != domain.ProviderWhatsApp {
		return target{}, domain.ErrNotWhatsApp
	}
	set, _, err := s.d.Repo.Settings(ctx, info.InboxID)
	if err != nil {
		return target{}, err
	}
	address, err := s.d.Conversations.Address(ctx, info.ContactID, in.ConnectionID)
	if err != nil {
		return target{}, err
	}
	return target{conversation: info, connection: in.ConnectionID, address: address, settings: set}, nil
}

// Permission reads the customer's permission to be called from the conversation's inbox. It
// asks the provider and keeps what it says; when the provider does not answer, it shows the
// last state omni saw.
func (s *Service) Permission(ctx context.Context, conversation uuid.UUID) (PermissionView, error) {
	a, err := s.d.Auth.Agent(ctx)
	if err != nil {
		return PermissionView{}, err
	}
	var t target
	var p domain.Permission
	err = s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
		if t, err = s.target(ctx, conversation); err != nil {
			return err
		}
		p, err = s.d.Repo.Permission(ctx, t.conversation.InboxID, t.conversation.ContactID, false)
		return err
	})
	if err != nil {
		return PermissionView{}, err
	}
	now := s.d.Clock.Now()
	view := PermissionView{Permission: p, Enabled: t.settings.Enabled}
	if !t.settings.Enabled {
		return view, nil
	}
	pp, perr := s.d.Provider.Permission(ctx, a.TenantID, t.connection, t.address)
	if perr != nil {
		s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "calls: read the call permission at the provider",
			slog.String("conversation_id", conversation.String()), slog.String("error", perr.Error()))
		view.CanCall = p.Allows(now)
		view.CanRequest = !p.Allows(now) && !p.AskedRecently(now)
		return view, nil
	}
	// The provider decides; a request still unanswered stays shown as asked.
	next := p
	switch {
	case pp.Status == domain.PermissionTemporary || pp.Status == domain.PermissionPermanent:
		next.Status, next.ExpiresAt = pp.Status, pp.ExpiresAt
	case p.Status == domain.PermissionTemporary || p.Status == domain.PermissionPermanent:
		next.Status, next.ExpiresAt = domain.PermissionNone, nil // it expired or the customer took it back
	}
	if next.Status != p.Status || !sameTime(next.ExpiresAt, p.ExpiresAt) {
		err = s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
			next, err = s.d.Repo.SavePermission(ctx, next, now)
			return err
		})
		if err != nil {
			return PermissionView{}, err
		}
	}
	view.Permission = next
	view.CanCall = pp.CanCall && next.Allows(now)
	view.CanRequest = pp.CanRequest && !next.Allows(now) && !next.AskedRecently(now)
	return view, nil
}

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

// RequestPermission sends the customer WhatsApp's request to call them, with the inbox's text.
// omni asks at most once a day (domain.ErrRecentlyAsked); the conversation shows the request.
func (s *Service) RequestPermission(ctx context.Context, conversation uuid.UUID) (PermissionView, error) {
	a, err := s.d.Auth.Writer(ctx)
	if err != nil {
		return PermissionView{}, err
	}
	var t target
	err = s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
		if t, err = s.target(ctx, conversation); err != nil {
			return err
		}
		if !t.settings.Enabled {
			return domain.ErrCallsOff
		}
		// The row lock keeps two agents from asking at once.
		p, err := s.d.Repo.Permission(ctx, t.conversation.InboxID, t.conversation.ContactID, true)
		if err != nil {
			return err
		}
		now := s.d.Clock.Now()
		if p.AskedRecently(now) {
			return domain.ErrRecentlyAsked
		}
		p.RequestedAt, p.RequestedBy = &now, &a.UserID
		if !p.Allows(now) {
			p.Status = domain.PermissionRequested
		}
		_, err = s.d.Repo.SavePermission(ctx, p, now)
		return err
	})
	if err != nil {
		return PermissionView{}, err
	}
	if perr := s.d.Provider.AskPermission(ctx, a.TenantID, t.connection, t.address, t.settings.PermissionText); perr != nil {
		s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "calls: the provider refused the permission request",
			slog.String("conversation_id", conversation.String()), slog.String("error", perr.Error()))
		// Not sent: the agent may ask again.
		err = s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
			p, err := s.d.Repo.Permission(ctx, t.conversation.InboxID, t.conversation.ContactID, true)
			if err != nil {
				return err
			}
			p.RequestedAt, p.RequestedBy = nil, nil
			if p.Status == domain.PermissionRequested {
				p.Status = domain.PermissionNone
			}
			_, err = s.d.Repo.SavePermission(ctx, p, s.d.Clock.Now())
			return err
		})
		if err != nil {
			return PermissionView{}, err
		}
		return PermissionView{}, domain.ErrProviderRejected
	}
	err = s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
		return s.d.Conversations.CallEvent(ctx, CallLine{Conversation: conversation, Kind: EventCallPermission,
			Fields: []string{string(domain.PermissionRequested), "", ""}, Actor: &a.UserID, At: s.d.Clock.Now()})
	})
	if err != nil {
		return PermissionView{}, err
	}
	return s.Permission(ctx, conversation)
}

// permissionReply applies the customer's answer to a request to call them, in the
// transaction of the receipt (ctx): the permission changes, the conversation says so and the
// agent who asked is told.
func (s *Service) permissionReply(ctx context.Context, e Event) error {
	tenant, err := s.tenant(ctx)
	if err != nil {
		return err
	}
	p, err := s.d.Repo.Permission(ctx, e.Inbox, e.Contact, true)
	if err != nil {
		return err
	}
	reply := domain.Reply{Accept: e.Status == "accept", Permanent: e.Permanent, ExpiresAt: e.ExpiresAt}
	next := p.Apply(reply, e.At)
	if _, err := s.d.Repo.SavePermission(ctx, next, s.d.Clock.Now()); err != nil {
		return err
	}
	conversation, err := s.d.Conversations.FindOrCreate(ctx, e.Inbox, e.Contact)
	if err != nil {
		return err
	}
	fields := []string{"rejected", "", ""}
	if reply.Accept {
		fields[0] = "accepted"
		if next.ExpiresAt != nil {
			fields[1] = next.ExpiresAt.UTC().Format(time.RFC3339)
		}
		if next.Status == domain.PermissionPermanent {
			fields[2] = "permanent"
		}
	}
	if err := s.d.Conversations.CallEvent(ctx, CallLine{Conversation: conversation, Kind: EventCallPermission,
		Fields: fields, At: e.At}); err != nil {
		return err
	}
	if p.RequestedBy != nil {
		return s.d.Publish.CallsChanged(ctx, tenant, []uuid.UUID{*p.RequestedBy})
	}
	return nil
}

// Start calls the customer of a conversation with the offer of the person's browser. The
// call rings at the customer's phone; its answer reaches the browser through Live.
func (s *Service) Start(ctx context.Context, conversation uuid.UUID, sdp string) (View, error) {
	a, err := s.d.Auth.Writer(ctx)
	if err != nil {
		return View{}, err
	}
	if !domain.ValidSDP(sdp) {
		return View{}, domain.ErrInvalidSDP
	}
	var t target
	err = s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
		if t, err = s.target(ctx, conversation); err != nil {
			return err
		}
		if !t.settings.Enabled {
			return domain.ErrCallsOff
		}
		busy, err := s.d.Repo.Busy(ctx, []uuid.UUID{a.UserID})
		if err != nil {
			return err
		}
		if len(busy) > 0 {
			return domain.ErrAgentBusy
		}
		return nil
	})
	if err != nil {
		return View{}, err
	}
	callID, perr := s.d.Provider.Call(ctx, a.TenantID, t.connection, t.address, sdp)
	if errors.Is(perr, domain.ErrPermissionNeeded) {
		return View{}, perr
	}
	if perr != nil {
		s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "calls: the provider refused to call",
			slog.String("conversation_id", conversation.String()), slog.String("error", perr.Error()))
		return View{}, domain.ErrProviderFailed
	}
	var id uuid.UUID
	err = s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
		now := s.d.Clock.Now()
		c, inserted, err := s.d.Repo.InsertCall(ctx, domain.Call{
			ID: s.d.IDs.New(), InboxID: t.conversation.InboxID, ConversationID: conversation, Provider: domain.ProviderWhatsApp,
			ProviderCallID: callID, Direction: domain.Outbound, Status: domain.StatusRinging, StartedBy: &a.UserID, RingingAt: now,
		}, now)
		if err != nil {
			return err
		}
		if !inserted {
			return domain.ErrProviderFailed
		}
		id = c.ID
		if err := s.d.Conversations.CallEvent(ctx, CallLine{Conversation: conversation, Call: c.ID, Kind: EventCallStarted,
			Fields: []string{domain.Outbound}, Actor: &a.UserID, At: now}); err != nil {
			return err
		}
		return s.d.Publish.CallsChanged(ctx, a.TenantID, []uuid.UUID{a.UserID})
	})
	if errors.Is(err, domain.ErrAgentBusy) {
		// Another call of the person won the race: this one rings for nobody, so it ends.
		_ = s.d.Provider.Terminate(ctx, a.TenantID, t.connection, callID)
		return View{}, err
	}
	if err != nil {
		return View{}, err
	}
	return s.Get(ctx, id)
}

// outboundEvent applies the provider's news of a call the business started, in the
// transaction of the receipt (ctx).
func (s *Service) outboundEvent(ctx context.Context, e Event) error {
	tenant, err := s.tenant(ctx)
	if err != nil {
		return err
	}
	c, err := s.d.Repo.LockByProvider(ctx, e.Inbox, e.CallID)
	if errors.Is(err, domain.ErrNotFound) {
		if s.d.Clock.Now().Sub(e.At) < notYetFor {
			return domain.ErrNotYet
		}
		return nil
	}
	if err != nil || !c.Status.Live() {
		return err
	}
	switch e.Kind {
	case "connect":
		if c.Status != domain.StatusRinging || !domain.ValidSDP(e.SDP) {
			return nil
		}
		got, ok, err := s.d.Repo.SetAnswer(ctx, c.ID, e.SDP)
		if err != nil || !ok {
			return err
		}
		return s.tell(ctx, tenant, got)
	case "status":
		return s.outboundStatus(ctx, tenant, c, e)
	case "terminate":
		now := e.At
		var end domain.End
		switch {
		case c.Status == domain.StatusInProgress:
			end = domain.Ended(c, now, e.Duration)
		case e.Status == ProviderFailed:
			end = domain.End{Status: domain.StatusFailed, Reason: domain.ReasonProviderFailed, At: now, ErrorCode: e.ErrorCode}
		default:
			end = domain.End{Status: domain.StatusNoAnswer, At: now}
		}
		ended, ok, err := s.d.Repo.End(ctx, c.ID, end)
		if err != nil || !ok {
			return err
		}
		return s.ended(ctx, tenant, ended)
	}
	return nil
}

func (s *Service) outboundStatus(ctx context.Context, tenant uuid.UUID, c domain.Call, e Event) error {
	switch e.Status {
	case ProviderAccepted:
		if c.Status != domain.StatusRinging {
			return nil
		}
		got, ok, err := s.d.Repo.AcceptOutbound(ctx, c.ID, e.At)
		if err != nil || !ok {
			return err
		}
		if got, err = s.recordIfAsked(ctx, got); err != nil {
			return err
		}
		return s.tell(ctx, tenant, got)
	case ProviderRejected:
		ended, ok, err := s.d.Repo.End(ctx, c.ID, domain.End{Status: domain.StatusRejected, Reason: domain.ReasonCustomerRejected, At: e.At})
		if err != nil || !ok {
			return err
		}
		return s.ended(ctx, tenant, ended)
	}
	return nil // RINGING: the window already says it is calling
}

// unanswered ends a call the business started that rang too long and hangs it up at the
// provider.
func (s *Service) unanswered(ctx context.Context, tenant uuid.UUID, c domain.Call, at time.Time) error {
	ended, ok, err := s.d.Repo.End(ctx, c.ID, domain.End{Status: domain.StatusNoAnswer, At: at})
	if err != nil || !ok {
		return err
	}
	if err := s.ended(ctx, tenant, ended); err != nil {
		return err
	}
	return s.d.Jobs.ProviderAction(ctx, tenant, c.ID, ActionTerminate)
}
